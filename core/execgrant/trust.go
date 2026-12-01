package execgrant

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cordum/cordum/core/policysign"
	pb "github.com/cordum/cordum/core/protocol/pb/v1"
)

// ErrEmptyTrust means the operator file contains no grant keys. Startup must fail.
var ErrEmptyTrust = errors.New("execution grant: empty trust file")

const maxTrustFileBytes = 1 << 20

// TrustFile holds grant trust loaded from one operator-controlled file.
// It must not be copied after first use.
type TrustFile struct {
	path               string
	maxDelegationDepth int
	mu                 sync.Mutex
	current            atomic.Pointer[Verifier]
}

// OpenTrustFile reads only path. Lines contain key-id, issuer-id and public-key,
// separated by whitespace; blank lines and lines starting with # are ignored.
// Every configuration error returns nil and must be treated as fatal at startup.
func OpenTrustFile(path string, maxDelegationDepth int) (*TrustFile, error) {
	f := &TrustFile{path: path, maxDelegationDepth: maxDelegationDepth}
	if err := f.Reload(); err != nil {
		return nil, err
	}
	return f, nil
}

// Reload serializes loads and atomically publishes the entire new snapshot.
// Failure clears trust: grants are denied until a later reload succeeds.
func (f *TrustFile) Reload() error {
	if f == nil {
		return &Error{UnknownKey, "trust"}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	v, err := loadTrustFile(f.path, f.maxDelegationDepth)
	f.current.Store(v)
	return err
}

// Verify uses one immutable snapshot without blocking on a reload.
// A nil or zero TrustFile, or a failed reload, denies every grant.
func (f *TrustFile) Verify(envelope []byte, want Expected, now time.Time) (*pb.ExecutionGrant, error) {
	if f == nil {
		return nil, &Error{UnknownKey, "trust"}
	}
	v := f.current.Load()
	if v == nil {
		return nil, &Error{UnknownKey, "trust"}
	}
	return v.Verify(envelope, want, now)
}

func loadTrustFile(path string, depth int) (*Verifier, error) {
	data, err := readTrustFile(path)
	if err != nil {
		return nil, err
	}
	trust := Trust{Keys: policysign.NewTrustStore(), Issuers: make(map[string]string), MaxDelegationDepth: depth}
	seen := make(map[string]int)
	for i, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		if first, ok := seen[fields[0]]; ok {
			return nil, fmt.Errorf("%s: line %d: key_id: repeats line %d", path, i+1, first)
		}
		if err := addTrustLine(&trust, fields); err != nil {
			return nil, fmt.Errorf("%s: line %d: %w", path, i+1, err)
		}
		seen[fields[0]] = i + 1
	}
	if trust.Keys.Len() == 0 {
		return nil, fmt.Errorf("%s: line 0: trust: %w", path, ErrEmptyTrust)
	}
	v, err := NewVerifier(trust)
	if err != nil {
		return nil, fmt.Errorf("%s: line 0: trust: %w", path, err)
	}
	return v, nil
}

func readTrustFile(path string) ([]byte, error) {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("%s: line 0: file: %w", path, err)
	}
	data, readErr := io.ReadAll(io.LimitReader(f, maxTrustFileBytes+1))
	closeErr := f.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return nil, fmt.Errorf("%s: line 0: file: %w", path, err)
	}
	if len(data) > maxTrustFileBytes {
		return nil, fmt.Errorf("%s: line %d: file: exceeds 1 MiB", path, bytes.Count(data, []byte{'\n'})+1)
	}
	return data, nil
}

func addTrustLine(trust *Trust, fields []string) error {
	if len(fields) != 3 {
		return errors.New("fields: expected key_id issuer_id public_key")
	}
	id, issuer := fields[0], fields[1]
	if len(id) > MaxKeyIDBytes || !keyID.MatchString(id) {
		return errors.New("key_id: invalid grant key id")
	}
	if len(issuer) > MaxStringBytes || strings.ContainsFunc(issuer, func(r rune) bool { return r < '!' || r > '~' }) {
		return errors.New("issuer_id: expected printable ASCII within size limit")
	}
	pub, err := policysign.ParsePublicKey(fields[2])
	if err != nil {
		return fmt.Errorf("public_key: %w", err)
	}
	if err := trust.Keys.Add(id, pub); err != nil {
		return fmt.Errorf("public_key: %w", err)
	}
	trust.Issuers[id] = issuer
	return nil
}
