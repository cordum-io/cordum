package schema

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/cordum/cordum/core/internal/testredis"
	"github.com/redis/go-redis/v9"
)

type schemaClusterGuard struct{}

func (schemaClusterGuard) DialHook(next redis.DialHook) redis.DialHook          { return next }
func (schemaClusterGuard) ProcessHook(next redis.ProcessHook) redis.ProcessHook { return next }
func (schemaClusterGuard) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []redis.Cmder) error {
		if len(cmds) > 0 && cmds[0].Name() == "multi" {
			for _, cmd := range cmds[1 : len(cmds)-1] {
				keys := cmd.Args()[1:2]
				if cmd.Name() == "del" {
					keys = cmd.Args()[1:]
				}
				for _, key := range keys {
					if key != schemaKey("ordinary") && key != ownerKey("ordinary") {
						return fmt.Errorf("MULTI contains a key outside the document slot: %v", key)
					}
				}
			}
		}
		return next(ctx, cmds)
	}
}

func TestRegistryClusterOwnedLifecycle(t *testing.T) {
	mr := miniredis.RunT(t)
	client := testredis.NewMiniClusterClient(t, mr.Addr())
	client.OnNewNode(func(node *redis.Client) { node.AddHook(schemaClusterGuard{}) })
	reg := NewRegistryFromClient(client)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	id := "ordinary"
	for _, step := range []struct {
		name    string
		run     func() error
		want    error
		indexed bool
	}{
		{"register-owned", func() error { return reg.RegisterOwned(ctx, id, "a", []byte("first")) }, nil, true},
		{"update-owned", func() error { return reg.RegisterOwned(ctx, id, "a", []byte("updated")) }, nil, true},
		{"read-owner", func() error { return schemaClusterRead(reg, ctx, id, "a", "updated") }, nil, true},
		{"read-other", func() error { return schemaClusterRead(reg, ctx, id, "b", "") }, redis.Nil, true},
		{"refused-update", func() error { return reg.RegisterOwned(ctx, id, "b", []byte("other")) }, ErrIDNotAvailable, true},
		{"refused-delete", func() error { return reg.DeleteOwned(ctx, id, "b") }, redis.Nil, true},
		{"register", func() error { return reg.Register(ctx, id, []byte("platform-update")) }, nil, true},
		{"delete-owned", func() error { return reg.DeleteOwned(ctx, id, "a") }, nil, false},
		{"register-again", func() error { return reg.Register(ctx, id, []byte("platform")) }, nil, true},
		{"delete", func() error { return reg.Delete(ctx, id) }, nil, false},
	} {
		t.Run(step.name, func(t *testing.T) {
			before := mr.Dump()
			if err := step.run(); !errors.Is(err, step.want) {
				t.Fatalf("error = %v, want %v", err, step.want)
			}
			if step.want != nil && mr.Dump() != before {
				t.Fatal("refusal changed stored state")
			}
			ids, err := reg.List(ctx, 100)
			if err != nil || len(ids) > 1 || slices.Contains(ids, id) != step.indexed {
				t.Fatalf("index = %v, error = %v", ids, err)
			}
			if !step.indexed && (mr.Exists(schemaKey(id)) || mr.Exists(ownerKey(id))) {
				t.Fatal("delete left document or owner")
			}
		})
	}
}

func schemaClusterRead(reg *Registry, ctx context.Context, id, tenant, want string) error {
	data, err := reg.GetOwned(ctx, id, tenant)
	if string(data) != want {
		return fmt.Errorf("document = %q, want %q", data, want)
	}
	return err
}

func TestRegistryIndexErrors(t *testing.T) {
	for _, method := range []string{"register", "register-owned", "delete", "delete-owned"} {
		t.Run(method, func(t *testing.T) {
			reg, mr := ownedRegistry(t, "a", true)
			mr.Del(schemaIndexKey())
			if err := mr.Set(schemaIndexKey(), "wrong-type"); err != nil {
				t.Fatal(err)
			}
			var err error
			switch method {
			case "register":
				err = reg.Register(t.Context(), "id", []byte("new-document"))
			case "register-owned":
				err = reg.RegisterOwned(t.Context(), "id", "a", []byte("new-document"))
			case "delete":
				err = reg.Delete(t.Context(), "id")
			case "delete-owned":
				err = reg.DeleteOwned(t.Context(), "id", "a")
			}
			if err == nil || errors.Unwrap(err) == nil {
				t.Fatalf("index error not wrapped: %v", err)
			}
			if method == "delete" || method == "delete-owned" {
				if mr.Exists(schemaKey("id")) || mr.Exists(ownerKey("id")) {
					t.Fatal("document step did not finish before index error")
				}
				return
			}
			if doc, getErr := mr.Get(schemaKey("id")); getErr != nil || doc != "new-document" {
				t.Fatalf("document = %q, error = %v", doc, getErr)
			}
			mr.Del(schemaIndexKey())
			if method == "register" {
				err = reg.Register(t.Context(), "id", []byte("new-document"))
			} else {
				err = reg.RegisterOwned(t.Context(), "id", "a", []byte("new-document"))
			}
			if err != nil {
				t.Fatal(err)
			}
			ownedResult(t, reg, mr, "register", "a")
		})
	}
}
