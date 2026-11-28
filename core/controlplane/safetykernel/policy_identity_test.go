package safetykernel

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/cordum/cordum/core/configsvc"
	"github.com/cordum/cordum/core/infra/config"
)

func TestPolicyIdentityCoversEffectiveSemantics(t *testing.T) {
	for _, tc := range []struct {
		name    string
		mutate  func(*testing.T, *pseStore, map[string]any)
		changed bool
	}{
		{"install order", func(_ *testing.T, _ *pseStore, b map[string]any) {
			b["install-order/allow"].(map[string]any)["installed_at"] = installedSecond
			b["install-order/deny"].(map[string]any)["installed_at"] = installedFirst
		}, true},
		{"winning default", func(_ *testing.T, _ *pseStore, b map[string]any) {
			b["install-order/allow"].(map[string]any)["content"] = strings.ReplaceAll(pseContent("allow"), "default_decision: deny", "default_decision: allow")
		}, true},
		{"nonsemantic edits", func(_ *testing.T, _ *pseStore, b map[string]any) {
			b["install-order/allow"].(map[string]any)["installed_at"] = "2026-02-01T00:00:00Z"
			b["install-order/deny"].(map[string]any)["installed_at"] = "2026-02-02T00:00:00Z"
			b["install-order/deny"].(map[string]any)["content"] = "# unchanged policy\n" + pseContent("deny")
		}, false},
		{"scanner configuration", func(t *testing.T, h *pseStore, _ map[string]any) {
			identityScanners(t, h.srv, "changed-pattern")
		}, true},
		{"tag deriver", func(t *testing.T, h *pseStore, _ map[string]any) {
			identityTopics(t, h, "changed-tag")
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkIdentityChange(t, tc.mutate, tc.changed)
		})
	}
}

func checkIdentityChange(t *testing.T, mutate func(*testing.T, *pseStore, map[string]any), wantChange bool) {
	t.Helper()
	pseEnv(t, false)
	h := newPSEStore(t)
	h.srv.tagDeriverRegistry = NewTagDeriverRegistry()
	identityScanners(t, h.srv, "initial-pattern")
	identityTopics(t, h, "initial-tag")
	bundles := installOrderBundles(pseContent("allow"), pseContent("deny"), installedFirst, installedSecond)
	h.publish(t, bundles)
	if err := h.reload(); err != nil {
		t.Fatal(err)
	}
	before := h.identity(t)
	mutate(t, h, bundles)
	h.publish(t, bundles)
	if err := h.reload(); err != nil {
		t.Fatal(err)
	}
	after := h.identity(t)
	if changed := before.snapshot != after.snapshot; changed != wantChange {
		t.Fatalf("identity changed = %t, want %t: %q -> %q", changed, wantChange, before.snapshot, after.snapshot)
	}
}

func identityScanners(t *testing.T, s *server, pattern string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "scanners.yaml")
	content := "scanners:\n  identity-probe:\n    patterns:\n      - regex: " + pattern + "\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envOutputScannersPath, path)
	s.scanners, s.scannerDigest = loadOutputScannersWithDigest()
}

func identityTopics(t *testing.T, h *pseStore, tag string) {
	t.Helper()
	doc, err := h.loader.configSvc.Get(context.Background(), configsvc.ScopeSystem, "topics")
	if err != nil && !isRedisNil(err) {
		t.Fatal(err)
	}
	if doc == nil {
		doc = &configsvc.Document{Scope: configsvc.ScopeSystem, ScopeID: "topics"}
	}
	// Duplicate topic names also pin the sorted-key winner, not just the hash.
	doc.Data = make(map[string]any)
	for _, key := range []string{"c", "a", "b"} {
		doc.Data[key] = map[string]any{
			"name": "job.identity", "risk_tag_deriver": "mcp-op",
			"mcp_op_rules": []any{map[string]any{"op_glob": "*", "tags": []string{key + tag}}},
		}
	}
	if err := h.loader.configSvc.Set(context.Background(), doc); err != nil {
		t.Fatal(err)
	}
}

func TestPolicyIdentityStableForIdenticalInputs(t *testing.T) {
	pseEnv(t, false)
	first, second := newPSEStore(t), newPSEStore(t)
	for _, h := range []*pseStore{first, second} {
		h.srv.tagDeriverRegistry = NewTagDeriverRegistry()
		identityScanners(t, h.srv, "initial-pattern")
		identityTopics(t, h, "initial-tag")
		h.publish(t, installOrderBundles(pseContent("allow"), pseContent("deny"), installedFirst, installedSecond))
		if err := h.reload(); err != nil {
			t.Fatal(err)
		}
		tags, ok := h.srv.tagDeriverRegistry.Derive("job.identity", map[string]string{"mcp.tool": "probe"}, nil)
		if !ok || !reflect.DeepEqual(tags, []string{"cinitial-tag"}) {
			t.Fatalf("deriver winner = %v, %t", tags, ok)
		}
	}
	before := first.identity(t)
	if other := second.identity(t); other.snapshot != before.snapshot {
		t.Fatalf("replica identities differ: %q != %q", before.snapshot, other.snapshot)
	}
	for i := 0; i < 2; i++ {
		if err := first.reload(); err != nil {
			t.Fatal(err)
		}
		after := first.identity(t)
		if after.snapshot != before.snapshot || after.history != before.history {
			t.Fatalf("identical reload changed snapshot/history: %+v -> %+v", before, after)
		}
	}
}

func TestPolicyIdentityPreservesFileSnapshotBase(t *testing.T) {
	pseEnv(t, false)
	h := newPSEStore(t)
	h.loader.source = filepath.Join(t.TempDir(), "policy.yaml")
	if err := os.WriteFile(h.loader.source, []byte("version: base\ndefault_decision: deny\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, base, err := loadPolicyBundle(h.loader.source)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.reload(); err != nil {
		t.Fatal(err)
	}
	before := h.identity(t).snapshot
	h.publish(t, installOrderBundles(pseContent("allow"), pseContent("deny"), installedFirst, installedSecond))
	if err := h.reload(); err != nil {
		t.Fatal(err)
	}
	after := h.identity(t).snapshot
	if before == after || !strings.HasPrefix(before, base+"|cfg:") || !strings.HasPrefix(after, base+"|cfg:") {
		t.Fatalf("bundle edit must preserve base %q and change full identity: %q -> %q", base, before, after)
	}
}

func TestPolicyIdentityIncludesScopedDefaultsAndInvariants(t *testing.T) {
	s := &server{}
	for _, tc := range []struct {
		name   string
		mutate func(*config.SafetyPolicy, *config.SafetyPolicy)
		change bool
	}{
		{"version metadata", func(p, i *config.SafetyPolicy) { p.Version, i.Version = "v2", "v2" }, false},
		{"policy tier default", func(p, _ *config.SafetyPolicy) { p.TierDefaults[0].Decision = "allow" }, true},
		{"invariant tier default", func(_, i *config.SafetyPolicy) { i.TierDefaults[0].Decision = "allow" }, true},
		{"invariant rule", func(_, i *config.SafetyPolicy) { i.Rules = []config.PolicyRule{{ID: "floor", Decision: "deny"}} }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &config.SafetyPolicy{Version: "v1", TierDefaults: []config.PolicyTierDefault{{Decision: "deny"}}}
			i := clonePolicy(p)
			before, err := s.policyIdentity("", p, i)
			if err != nil || p.Version != "v1" || i.Version != "v1" {
				t.Fatalf("identity mutated inputs or failed: %v", err)
			}
			tc.mutate(p, i)
			after, err := s.policyIdentity("", p, i)
			if err != nil || (after != before) != tc.change {
				t.Fatalf("identity change = %t, want %t; err = %v", after != before, tc.change, err)
			}
		})
	}
	if identity, err := s.policyIdentity("base", nil, nil); err != nil || identity != "" {
		t.Fatalf("empty policy identity = %q, %v", identity, err)
	}
}

func TestPolicyIdentityKeepsDeriversOnReadError(t *testing.T) {
	pseEnv(t, false)
	h := newPSEStore(t)
	h.srv.tagDeriverRegistry = NewTagDeriverRegistry()
	identityTopics(t, h, "initial-tag")
	h.publish(t, map[string]any{"policy": pseContent("deny")})
	if err := h.reload(); err != nil {
		t.Fatal(err)
	}
	before, digest := h.identity(t), h.srv.tagDeriverDigest
	if err := h.srv.resultClient.Set(context.Background(), "cfg:system:topics", "{", 0).Err(); err != nil {
		t.Fatal(err)
	}
	if err := h.reload(); err != nil {
		t.Fatal(err)
	}
	tags, ok := h.srv.tagDeriverRegistry.Derive("job.identity", map[string]string{"mcp.tool": "probe"}, nil)
	if after := h.identity(t); after != before || digest != h.srv.tagDeriverDigest || !ok || !reflect.DeepEqual(tags, []string{"cinitial-tag"}) {
		t.Fatalf("read error changed active identity, digest or deriver: %+v -> %+v; tags %v", before, after, tags)
	}
}

func TestPolicyIdentityRejectsUnencodablePolicy(t *testing.T) {
	s := &server{}
	policy := &config.SafetyPolicy{
		RequireHuman: config.RequireHumanThreshold{MinConfidenceForDeny: float32(math.NaN())},
	}
	identity, err := s.policyIdentity("base", policy, nil)
	if identity != "" || err == nil || !strings.Contains(err.Error(), "marshal effective policy") {
		t.Fatalf("unencodable policy identity = %q, error = %v", identity, err)
	}
}

func TestPolicyIdentityScannerDigest(t *testing.T) {
	s := &server{}
	identityScanners(t, s, "initial-pattern")
	before := s.scannerDigest
	if before == "" {
		t.Fatal("scanner config was not hashed")
	}
	path := os.Getenv(envOutputScannersPath)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append([]byte("# comment only\n"), data...), 0600); err != nil {
		t.Fatal(err)
	}
	if _, digest := loadOutputScannersWithDigest(); digest != before {
		t.Fatalf("comment changed digest: %q -> %q", before, digest)
	}
	for _, content := range []string{"scanners: {}", "scanners: [", "scanners:\n  probe:\n    patterns:\n      - regex: x\n        confidence: .nan\n"} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		scanners, digest := loadOutputScannersWithDigest()
		if digest != "" || scanners["secret"] == nil || scanners["probe"] != nil {
			t.Fatalf("unloaded scanner config must retain defaults and no digest: %q", digest)
		}
	}
}
