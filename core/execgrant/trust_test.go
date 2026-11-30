package execgrant

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cordum/cordum/core/policysign"
	pb "github.com/cordum/cordum/core/protocol/pb/v1"
)

type trustKey struct {
	id, issuer string
	seed       byte
}

func (k trustKey) privateKey() ed25519.PrivateKey {
	return ed25519.NewKeyFromSeed(bytes.Repeat([]byte{k.seed}, ed25519.SeedSize))
}

func (k trustKey) line() string {
	return k.id + " " + k.issuer + " " + base64.StdEncoding.EncodeToString(k.privateKey().Public().(ed25519.PublicKey)) + "\n"
}

func (k trustKey) envelope(t *testing.T) []byte {
	t.Helper()
	g := minimalGrant()
	g.IssuerKeyId, g.IssuerId = k.id, k.issuer
	b := marshal(t, g)
	sig, err := policysign.Sign(k.privateKey(), k.id, append([]byte("CORDUM-EXECUTION-GRANT-SIGNATURE-V1\x00"), b...))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(sig.Value)
	if err != nil {
		t.Fatal(err)
	}
	return marshal(t, &pb.SignedExecutionGrant{Grant: b, KeyId: k.id, Algorithm: sig.Algorithm, Signature: raw})
}

func trustPath(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "trust")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOpenTrustFileRejectsInvalidLines(t *testing.T) {
	pub := strings.Fields((trustKey{"grant-a", "issuer", 1}).line())[2]
	cases := []struct{ name, line, field string }{
		{"no-issuer", "grant-a " + pub, "fields"},
		{"no-key", "grant-a issuer", "fields"},
		{"extra-field", "grant-a issuer " + pub + " extra", "fields"},
		{"wrong-prefix", "key-a issuer " + pub, "key_id"},
		{"empty-label", "grant- issuer " + pub, "key_id"},
		{"uppercase", "grant-A issuer " + pub, "key_id"},
		{"long-id", "grant-" + strings.Repeat("a", 59) + " issuer " + pub, "key_id"},
		{"bad-key", "grant-a issuer invalid", "public_key"},
		{"control-issuer", "grant-a issu\x00er " + pub, "issuer_id"},
		{"unicode-issuer", "grant-a issuér " + pub, "issuer_id"},
		{"long-issuer", "grant-a " + strings.Repeat("a", MaxStringBytes+1) + " " + pub, "issuer_id"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := trustPath(t, "# comment\n"+tc.line)
			f, err := OpenTrustFile(path, 0)
			if f != nil || err == nil {
				t.Fatalf("trust=%v err=%v; want nil trust and error", f, err)
			}
			for _, part := range []string{path, "line 2", tc.field} {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("error %q missing %q", err, part)
				}
			}
		})
	}
}

func TestOpenTrustFileEmptyIgnoresPolicyEnvironment(t *testing.T) {
	pub := strings.Fields((trustKey{"grant-a", "issuer", 1}).line())[2]
	for _, name := range []string{"CORDUM_POLICY_PUBLIC_KEY_GRANT_A", "SAFETY_POLICY_PUBLIC_KEY", "CORDUM_POLICY_DEV_SIGNING_SEED"} {
		t.Setenv(name, pub)
	}
	for _, content := range []string{"", " \n\t# comment\n#another\n"} {
		f, err := OpenTrustFile(trustPath(t, content), 0)
		if f != nil || !errors.Is(err, ErrEmptyTrust) {
			t.Fatalf("trust=%v err=%v; want nil and ErrEmptyTrust", f, err)
		}
	}
}

func TestOpenTrustFileMissing(t *testing.T) {
	f, err := OpenTrustFile(filepath.Join(t.TempDir(), "missing"), 0)
	if f != nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("trust=%v err=%v; want nil and not-exist", f, err)
	}
}

func TestOpenTrustFileBounds(t *testing.T) {
	line := (trustKey{"grant-" + strings.Repeat("a", 58), strings.Repeat("!", MaxStringBytes), 1}).line()
	content := line + "#" + strings.Repeat("x", (1<<20)-len(line)-1)
	for _, extra := range []string{"", "x"} {
		f, err := OpenTrustFile(trustPath(t, content+extra), MaxDelegationLinks)
		if extra == "" && (f == nil || err != nil) || extra != "" && (f != nil || err == nil) {
			t.Fatalf("extra=%q trust=%v err=%v", extra, f, err)
		}
	}
	for _, depth := range []int{-1, MaxDelegationLinks + 1} {
		if f, err := OpenTrustFile(trustPath(t, line), depth); f != nil || err == nil {
			t.Fatalf("depth=%d trust=%v err=%v", depth, f, err)
		}
	}
}

func TestOpenTrustFileBindsIssuers(t *testing.T) {
	a, b := trustKey{"grant-a", "issuer-a", 1}, trustKey{"grant-b", "issuer-b", 2}
	f, err := OpenTrustFile(trustPath(t, "# trust\r\n\t"+a.line()+"\n"+b.line()), 0)
	if err != nil {
		t.Fatal(err)
	}
	want, now := expectedGrant(minimalGrant()), time.Unix(1700000000, 0)
	for _, key := range []trustKey{a, b} {
		if g, err := f.Verify(key.envelope(t), want, now); g == nil || err != nil {
			t.Fatalf("key=%s grant=%v err=%v", key.id, g, err)
		}
	}
	a.issuer, b.issuer = b.issuer, a.issuer
	for _, key := range []trustKey{a, b} {
		assertVerifyReason(t, f.current.Load(), key.envelope(t), want, now, UnknownKey)
	}
}

func assertNoTrust(t *testing.T, f *TrustFile, envelopes ...[]byte) {
	t.Helper()
	for _, envelope := range envelopes {
		g, err := f.Verify(envelope, expectedGrant(minimalGrant()), time.Unix(1700000000, 0))
		var denial *Error
		if g != nil || !errors.As(err, &denial) || *denial != (Error{UnknownKey, "trust"}) {
			t.Fatalf("grant=%v err=%v; want nil grant and unknown_key/trust", g, err)
		}
	}
}

func TestTrustFileAbsent(t *testing.T) {
	for _, f := range []*TrustFile{nil, {}} {
		assertNoTrust(t, f, nil, (trustKey{"grant-a", "issuer", 1}).envelope(t))
		if err := f.Reload(); err == nil {
			t.Fatal("absent trust reloaded successfully")
		}
	}
}

func TestTrustFileReload(t *testing.T) {
	a, b := trustKey{"grant-a", "issuer-a", 1}, trustKey{"grant-b", "issuer-b", 2}
	paths := []string{trustPath(t, a.line()), trustPath(t, b.line())}
	envelopes := [][]byte{a.envelope(t), b.envelope(t)}
	want, now := expectedGrant(minimalGrant()), time.Unix(1700000000, 0)
	collision := a.line() + (trustKey{a.id, b.issuer, b.seed}).line()
	for _, invalid := range []string{trustPath(t, collision), trustPath(t, ""), filepath.Join(t.TempDir(), "missing")} {
		f, err := OpenTrustFile(paths[0], 0)
		if err != nil {
			t.Fatal(err)
		}
		f.path = invalid
		if err := f.Reload(); err == nil {
			t.Fatal("invalid reload succeeded")
		}
		assertNoTrust(t, f, envelopes[0], envelopes[1], (trustKey{a.id, b.issuer, b.seed}).envelope(t))
		for _, index := range []int{0, 1} {
			f.path = paths[index]
			if err := f.Reload(); err != nil {
				t.Fatal(err)
			}
			if g, err := f.Verify(envelopes[index], want, now); g == nil || err != nil {
				t.Fatalf("restored grant=%v err=%v", g, err)
			}
			assertVerifyReason(t, f.current.Load(), envelopes[1-index], want, now, UnknownKey)
		}
	}
}

func snapshotState(t *testing.T, v *Verifier, grants [2][2][]byte) int {
	t.Helper()
	accepted := [2]int{}
	for state, group := range grants {
		for _, envelope := range group {
			g, err := v.Verify(envelope, expectedGrant(minimalGrant()), time.Unix(1700000000, 0))
			if err == nil && g != nil {
				accepted[state]++
			} else if err == nil || g != nil {
				t.Fatalf("inconsistent result: grant=%v err=%v", g, err)
			}
		}
	}
	if accepted == [2]int{2, 0} {
		return 0
	}
	if accepted == [2]int{0, 2} {
		return 1
	}
	t.Fatalf("partial or mixed trust snapshot: %v", accepted)
	return -1
}

func TestTrustFileConcurrentReload(t *testing.T) {
	var grants [2][2][]byte
	var cross [][]byte
	var paths [2]string
	for state, issuer := range []string{"issuer-a", "issuer-b"} {
		content := ""
		for i, id := range []string{"grant-a", "grant-b"} {
			key := trustKey{id, issuer, byte(1 + 2*state + i)}
			content += key.line()
			grants[state][i] = key.envelope(t)
			key.issuer = []string{"issuer-b", "issuer-a"}[state]
			cross = append(cross, key.envelope(t))
		}
		paths[state] = trustPath(t, content)
	}
	f, err := OpenTrustFile(paths[0], 0)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	observed := [2]chan struct{}{make(chan struct{}, 1), make(chan struct{}, 1)}
	var seen atomic.Uint32
	var readers sync.WaitGroup
	for i := 0; i < 4; i++ {
		readers.Add(1)
		go func() {
			defer readers.Done()
			observeTrustSnapshots(t, f, grants, cross, done, observed, &seen)
		}()
	}
	go func() {
		defer close(done)
		rotateTrustPaths(t, f, paths, observed)
	}()
	readers.Wait()
	<-done
	if seen.Load() != 3 {
		t.Fatalf("observed snapshot mask=%d, want both", seen.Load())
	}
}

func rotateTrustPaths(t *testing.T, f *TrustFile, paths [2]string, observed [2]chan struct{}) {
	t.Helper()
	for i := 0; i < 64; i++ {
		f.path = paths[i%2] // Only this goroutine reads/writes path; files never change.
		if err := f.Reload(); err != nil {
			t.Error(err)
			return
		}
		if i < 2 {
			select {
			case <-observed[i]:
			case <-time.After(5 * time.Second):
				t.Error("snapshot was not observed")
				return
			}
		}
	}
}

func observeTrustSnapshots(t *testing.T, f *TrustFile, grants [2][2][]byte, cross [][]byte,
	done <-chan struct{}, observed [2]chan struct{}, seen *atomic.Uint32) {
	t.Helper()
	want, now := expectedGrant(minimalGrant()), time.Unix(1700000000, 0)
	for {
		select {
		case <-done:
			return
		default:
		}
		v := f.current.Load()
		state := snapshotState(t, v, grants)
		seen.Or(1 << state)
		select {
		case observed[state] <- struct{}{}:
		default:
		}
		for _, envelope := range cross {
			g, err := f.Verify(envelope, want, now)
			if g != nil || err == nil {
				t.Fatalf("cross grant accepted: grant=%v err=%v", g, err)
			}
			g, err = v.Verify(envelope, want, now)
			if g != nil || err == nil {
				t.Fatalf("snapshot cross grant accepted: grant=%v err=%v", g, err)
			}
		}
	}
}

func TestOpenTrustFileRejectsCollisions(t *testing.T) {
	a := trustKey{"grant-a", "issuer-a", 1}
	cases := []struct{ name, first, second string }{
		{"same-key", a.line(), a.line()},
		{"different-key", a.line(), (trustKey{"grant-a", "issuer-b", 2}).line()},
		{"indent", a.line(), "\t" + a.line()},
		{"case-alias", a.line(), (trustKey{"GRANT-A", "issuer-b", 2}).line()},
		{"unicode-alias", (trustKey{"grant-k", "issuer-a", 1}).line(), (trustKey{"grant-K", "issuer-b", 2}).line()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := trustPath(t, tc.first+"# gap\n"+tc.second)
			f, err := OpenTrustFile(path, 0)
			if f != nil || err == nil {
				t.Fatalf("trust=%v err=%v; want nil trust and collision error", f, err)
			}
			parts := []string{path, "line 3", "key_id"}
			if tc.name != "case-alias" && tc.name != "unicode-alias" {
				parts = append(parts, "line 1")
			}
			for _, part := range parts {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("error %q missing %q", err, part)
				}
			}
		})
	}
}
