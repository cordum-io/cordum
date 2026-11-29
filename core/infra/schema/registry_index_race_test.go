package schema

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/cordum/cordum/core/internal/testredis"
	"github.com/redis/go-redis/v9"
)

type schemaReRegisterHook struct {
	schemaClusterGuard
	register func(context.Context) error
	fired    atomic.Bool
	err      error
}

func (h *schemaReRegisterHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		args := cmd.Args()
		if cmd.Name() == "zrem" && len(args) > 1 && args[1] == schemaIndexKey() && h.fired.CompareAndSwap(false, true) {
			h.err = h.register(ctx)
		}
		return next(ctx, cmd)
	}
}

func TestRegistryDeleteKeepsConcurrentReRegisterIndexed(t *testing.T) {
	for _, method := range []string{"delete-owned", "delete"} {
		t.Run(method, func(t *testing.T) {
			mr := miniredis.RunT(t)
			client := testredis.NewMiniClusterClient(t, mr.Addr())
			other := testredis.NewMiniClusterClient(t, mr.Addr())
			other.OnNewNode(func(node *redis.Client) { node.AddHook(schemaClusterGuard{}) })
			reg, writer := NewRegistryFromClient(client), NewRegistryFromClient(other)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			if err := writer.RegisterOwned(ctx, "ordinary", "a", []byte("original")); err != nil {
				t.Fatal(err)
			}
			hook := &schemaReRegisterHook{register: func(ctx context.Context) error {
				if mr.Exists(schemaKey("ordinary")) || mr.Exists(ownerKey("ordinary")) {
					return errors.New("delete checked step has not completed")
				}
				if method == "delete-owned" {
					return writer.RegisterOwned(ctx, "ordinary", "b", []byte("re-registered"))
				}
				return writer.Register(ctx, "ordinary", []byte("re-registered"))
			}}
			client.OnNewNode(func(node *redis.Client) { node.AddHook(hook) })
			var err error
			if method == "delete-owned" {
				err = reg.DeleteOwned(ctx, "ordinary", "a")
			} else {
				err = reg.Delete(ctx, "ordinary")
			}
			if !hook.fired.Load() || hook.err != nil || err != nil {
				t.Fatalf("hook fired = %v, register error = %v, delete error = %v", hook.fired.Load(), hook.err, err)
			}
			if doc, err := reg.Get(ctx, "ordinary"); err != nil || string(doc) != "re-registered" {
				t.Fatalf("document = %q, error = %v", doc, err)
			}
			ids, err := reg.List(ctx, 100)
			if err != nil || !slices.Contains(ids, "ordinary") {
				t.Fatalf("re-registered schema missing from List: ids = %v, error = %v", ids, err)
			}
		})
	}
}

type schemaExistsErrorClient struct {
	redis.UniversalClient
	err error
}

func (c schemaExistsErrorClient) Exists(ctx context.Context, keys ...string) *redis.IntCmd {
	return redis.NewIntResult(0, c.err)
}

func TestRegistryDeleteReturnsExistenceError(t *testing.T) {
	for _, method := range []string{"delete-owned", "delete"} {
		t.Run(method, func(t *testing.T) {
			reg, mr := ownedRegistry(t, "a", true)
			want := errors.New("exists unavailable")
			reg.client = schemaExistsErrorClient{UniversalClient: reg.client, err: want}
			var err error
			if method == "delete-owned" {
				err = reg.DeleteOwned(t.Context(), "id", "a")
			} else {
				err = reg.Delete(t.Context(), "id")
			}
			if !errors.Is(err, want) || !strings.Contains(err.Error(), "check schema after delete id") {
				t.Fatalf("existence error not wrapped: %v", err)
			}
			if mr.Exists(schemaKey("id")) || mr.Exists(ownerKey("id")) {
				t.Fatal("document step did not finish before existence error")
			}
		})
	}
}
