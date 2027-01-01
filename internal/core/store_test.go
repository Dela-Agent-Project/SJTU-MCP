package core

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

type memKeyring struct {
	mu      sync.Mutex
	secrets map[string][]byte
	getErr  error
	setHook func(service, key string, value []byte) error
	delErr  error
}

func newMemKeyring() *memKeyring {
	return &memKeyring{secrets: map[string][]byte{}}
}

func (m *memKeyring) k(service, key string) string { return service + "\x00" + key }

func (m *memKeyring) Get(service, key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.getErr != nil {
		return nil, m.getErr
	}
	v, ok := m.secrets[m.k(service, key)]
	if !ok {
		return nil, ErrSecretMissing
	}
	return slices.Clone(v), nil
}

func (m *memKeyring) Set(service, key string, value []byte) error {
	m.mu.Lock()
	if m.setHook != nil {
		hook := m.setHook
		m.mu.Unlock()
		if err := hook(service, key, value); err != nil {
			return err
		}
		m.mu.Lock()
	}
	m.secrets[m.k(service, key)] = slices.Clone(value)
	m.mu.Unlock()
	return nil
}

func (m *memKeyring) Delete(service, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.delErr != nil {
		return m.delErr
	}
	delete(m.secrets, m.k(service, key))
	return nil
}

func testStore(t *testing.T) (*Store, *memKeyring, string) {
	t.Helper()
	home := t.TempDir()
	ring := newMemKeyring()
	return &Store{HomeDir: home, Keyring: ring, Now: time.Now}, ring, filepath.Join(home, "credentials", "teaching.bin")
}

func teachingCookies(account string) *CookieJar {
	return NewCookieJar([]CookieRecord{{
		Name:     "sid",
		Value:    account,
		Domain:   "i.sjtu.edu.cn",
		HostOnly: true,
		Path:     "/",
		Secure:   true,
		HTTPOnly: true,
	}})
}

func readTeachingHeader(ctx context.Context, s *Store) (string, error) {
	u, _ := url.Parse(TeachingOrigin + "/")
	return WithTeachingSession(ctx, s, func(jar *CookieJar) (string, error) {
		return jar.HeaderFor(u, time.Now()), nil
	})
}

func TestStoreEncryptionKeyIsolationAndTamperDetection(t *testing.T) {
	ctx := context.Background()
	s, ring, file := testStore(t)

	if _, err := readTeachingHeader(ctx, s); !IsFailureCode(err, ErrSignedOut) {
		t.Fatalf("expected signed_out, got %v", err)
	}
	if err := s.SaveTeachingSession(ctx, teachingCookies("sensitive-marker")); err != nil {
		t.Fatalf("SaveTeachingSession: %v", err)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	if bytes.Contains(raw, []byte("sensitive-marker")) {
		t.Fatal("plaintext cookie marker leaked into encrypted file")
	}

	// Removing system key makes file unreadable without corrupting bytes.
	savedSecrets := map[string][]byte{}
	for k, v := range ring.secrets {
		savedSecrets[k] = slices.Clone(v)
	}
	ring.secrets = map[string][]byte{}
	if _, err := readTeachingHeader(ctx, s); !IsFailureCode(err, ErrUnreadable) {
		t.Fatalf("expected unreadable without key, got %v", err)
	}
	// Restore key -> readable again.
	ring.secrets = savedSecrets
	got, err := readTeachingHeader(ctx, s)
	if err != nil || got != "sid=sensitive-marker" {
		t.Fatalf("expected sid=sensitive-marker, got %q err=%v", got, err)
	}

	// Tampered ciphertext is rejected.
	damaged := slices.Clone(raw)
	damaged[len(damaged)-1] ^= 1
	if err := os.WriteFile(file, damaged, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readTeachingHeader(ctx, s); !IsFailureCode(err, ErrUnreadable) {
		t.Fatalf("expected unreadable for tampered bytes, got %v", err)
	}

	// Logout clears file and key.
	if err := s.Logout(ctx, "", ""); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if len(ring.secrets) != 0 {
		t.Fatalf("expected keyring empty after logout, got %d", len(ring.secrets))
	}
}

func TestStoreConcurrentLogoutAccountSwitchAndOverlappingRenewal(t *testing.T) {
	ctx := context.Background()
	s, _, _ := testStore(t)
	u, _ := url.Parse(TeachingOrigin + "/")

	if err := s.SaveTeachingSession(ctx, teachingCookies("a")); err != nil {
		t.Fatal(err)
	}
	// Concurrent logout invalidates in-flight read.
	_, err := WithTeachingSession(ctx, s, func(jar *CookieJar) (string, error) {
		jar.Set(CookieRecord{Name: "sid", Value: "stale", Domain: "i.sjtu.edu.cn", HostOnly: true, Path: "/", Secure: true}, time.Now())
		if err := s.Logout(ctx, "", ""); err != nil {
			return "", err
		}
		return "private", nil
	})
	if !IsFailureCode(err, ErrSignedOut) {
		t.Fatalf("expected signed_out after concurrent logout, got %v", err)
	}

	// Replacing the student login with a teacher login rejects the old response.
	if err := s.SaveTeachingSession(ctx, teachingCookies("a")); err != nil {
		t.Fatal(err)
	}
	stale, err := WithTeachingSession(ctx, s, func(_ *CookieJar) (string, error) {
		teacher := teachingCookies("b")
		teacher.Role = RoleTeacher
		if err := s.SaveTeachingSession(ctx, teacher); err != nil {
			return "", err
		}
		return "old-data", nil
	})
	if stale != "" || !IsFailureCode(err, ErrChanged) {
		t.Fatalf("expected changed after account switch, got %v", err)
	}
	if got, err := readTeachingHeader(ctx, s); err != nil || got != "sid=b" {
		t.Fatalf("expected sid=b, got %q err=%v", got, err)
	}

	// Overlapping renewal: a late response must not overwrite a newer cookie commit.
	_, err = WithTeachingSession(ctx, s, func(jar *CookieJar) (string, error) {
		jar.Set(CookieRecord{Name: "sid", Value: "late", Domain: "i.sjtu.edu.cn", HostOnly: true, Path: "/", Secure: true}, time.Now())
		_, innerErr := WithTeachingSession(ctx, s, func(other *CookieJar) (string, error) {
			other.Set(CookieRecord{Name: "sid", Value: "fresh", Domain: "i.sjtu.edu.cn", HostOnly: true, Path: "/", Secure: true}, time.Now())
			return "", nil
		})
		return jar.HeaderFor(u, time.Now()), innerErr
	})
	if err != nil {
		t.Fatalf("overlapping renewal error: %v", err)
	}
	if got, err := readTeachingHeader(ctx, s); err != nil || got != "sid=fresh" {
		t.Fatalf("expected sid=fresh, got %q err=%v", got, err)
	}
}

func TestStoreRollbackCleanupAndServiceIsolation(t *testing.T) {
	ctx := context.Background()
	s, ring, file := testStore(t)

	// Cancel while saving rolls back newly created key.
	cctx, cancel := context.WithCancel(ctx)
	ring.setHook = func(_, _ string, _ []byte) error {
		cancel()
		return nil
	}
	if err := s.SaveTeachingSession(cctx, teachingCookies("discard")); !IsFailureCode(err, ErrCancelled) {
		t.Fatalf("expected cancelled, got %v", err)
	}
	if len(ring.secrets) != 0 {
		t.Fatalf("expected key rollback on cancel, got %d keys", len(ring.secrets))
	}
	ring.setHook = nil

	// Swapping encrypted files between services fails AAD/key verification.
	if err := s.SaveToken(ctx, ServiceCanvas, "fixture-canvas-token"); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveToken(ctx, ServiceJCourse, "fixture-jcourse-key"); err != nil {
		t.Fatal(err)
	}
	canvasPath := filepath.Join(s.HomeDir, "credentials", "canvas.bin")
	jcoursePath := filepath.Join(s.HomeDir, "credentials", "jcourse.bin")
	jBytes, _ := os.ReadFile(jcoursePath)
	if err := os.WriteFile(canvasPath, jBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := WithCredential(ctx, s, ServiceCanvas, ValidateToken, func(tok, _ string) (string, error) {
		return tok, nil
	})
	if !IsFailureCode(err, ErrUnreadable) {
		t.Fatalf("expected unreadable when swapping service files, got %v", err)
	}

	// Logout still removes file even if keyring delete fails.
	if err := s.SaveTeachingSession(ctx, teachingCookies("x")); err != nil {
		t.Fatal(err)
	}
	ring.delErr = errors.New("locked")
	if err := s.Logout(ctx, ServiceTeaching, ""); !IsFailureCode(err, ErrCleanup) {
		t.Fatalf("expected cleanup failure, got %v", err)
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected local session file deleted, stat err=%v", err)
	}
	ring.delErr = nil
	if err := s.CheckDirectory(); err != nil {
		t.Fatalf("CheckDirectory failed: %v", err)
	}
	if err := s.CheckKeychain(); err != nil {
		t.Fatalf("CheckKeychain failed: %v", err)
	}
}
