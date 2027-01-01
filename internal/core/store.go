package core

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo"
	"github.com/gofrs/flock"
)

const (
	storeVersion    byte = 2
	maxSessionBytes      = 1024 * 1024
)

// Keyring abstracts the OS credential store so unit tests can run isolated.
type Keyring interface {
	Get(service, key string) ([]byte, error)
	Set(service, key string, value []byte) error
	Delete(service, key string) error
}

// MyGoKeyring uses mygo.Secrets (Windows Credential Manager, macOS Keychain, Linux Secret Service).
type MyGoKeyring struct{}

func (MyGoKeyring) Get(service, key string) ([]byte, error) {
	val, err := mygo.Secrets.Service(service).Get(key)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return nil, ErrSecretMissing
	}
	return val, err
}

func (MyGoKeyring) Set(service, key string, value []byte) error {
	return mygo.Secrets.Service(service).Set(key, value)
}

func (MyGoKeyring) Delete(service, key string) error {
	return mygo.Secrets.Service(service).Delete(key)
}

// ErrSecretMissing is returned by Keyring.Get when no key exists yet.
var ErrSecretMissing = errors.New("secret not found")

// CookieRecord preserves exact browser cookie attributes across serialization.
type CookieRecord struct {
	Name     string    `json:"name"`
	Value    string    `json:"value"`
	Domain   string    `json:"domain"`
	HostOnly bool      `json:"hostOnly,omitempty"`
	Path     string    `json:"path"`
	Secure   bool      `json:"secure,omitempty"`
	HTTPOnly bool      `json:"httpOnly,omitempty"`
	SameSite string    `json:"sameSite,omitempty"`
	Expires  time.Time `json:"expires,omitzero"`
}

// CookieJar keeps the selected role with the one encrypted teaching session.
// Credentials saved before role selection used the student endpoints.
type CookieJar struct {
	Role    string         `json:"role,omitempty"`
	Cookies []CookieRecord `json:"cookies"`
}

// NewCookieJar constructs a jar from initial cookie records.
func NewCookieJar(records []CookieRecord) *CookieJar {
	return &CookieJar{Cookies: slices.Clone(records)}
}

// Clone returns a deep copy of the jar.
func (j *CookieJar) Clone() *CookieJar {
	if j == nil {
		return &CookieJar{}
	}
	return &CookieJar{Role: j.Role, Cookies: slices.Clone(j.Cookies)}
}

// Set upserts a cookie record by (Name, Domain, HostOnly, Path), removing expired cookies.
func (j *CookieJar) Set(rec CookieRecord, now time.Time) {
	rec.Domain = strings.ToLower(strings.TrimPrefix(rec.Domain, "."))
	if rec.Path == "" {
		rec.Path = "/"
	}
	j.Cookies = slices.DeleteFunc(j.Cookies, func(c CookieRecord) bool {
		return c.Name == rec.Name && c.Domain == rec.Domain && c.HostOnly == rec.HostOnly && c.Path == rec.Path
	})
	if !rec.Expires.IsZero() && !rec.Expires.After(now) {
		return
	}
	j.Cookies = append(j.Cookies, rec)
}

// ApplySetCookies stores HTTP response Set-Cookie headers scoped to reqURL.
func (j *CookieJar) ApplySetCookies(reqURL *url.URL, cookies []*http.Cookie, now time.Time) {
	reqHost := strings.ToLower(reqURL.Hostname())
	for _, c := range cookies {
		if c.Name == "" {
			continue
		}
		rec := CookieRecord{
			Name:     c.Name,
			Value:    c.Value,
			Path:     c.Path,
			Secure:   c.Secure,
			HTTPOnly: c.HttpOnly,
		}
		if rec.Path == "" || !strings.HasPrefix(rec.Path, "/") {
			rec.Path = defaultCookiePath(reqURL.Path)
		}
		if c.Domain == "" {
			rec.Domain = reqHost
			rec.HostOnly = true
		} else {
			dom := strings.ToLower(strings.TrimPrefix(c.Domain, "."))
			if dom != reqHost && !strings.HasSuffix(reqHost, "."+dom) {
				continue
			}
			// Reject public suffixes / overly broad domains outside sjtu.edu.cn.
			if dom != "i.sjtu.edu.cn" && dom != "jaccount.sjtu.edu.cn" && dom != "sjtu.edu.cn" && "https://"+dom != graduateOrigin {
				continue
			}
			rec.Domain = dom
			rec.HostOnly = false
		}
		switch {
		case c.MaxAge < 0:
			rec.Expires = now.Add(-time.Second)
		case c.MaxAge > 0:
			rec.Expires = now.Add(time.Duration(c.MaxAge) * time.Second).UTC()
		case !c.Expires.IsZero():
			rec.Expires = c.Expires.UTC()
		}
		j.Set(rec, now)
	}
}

func defaultCookiePath(p string) string {
	if p == "" || !strings.HasPrefix(p, "/") {
		return "/"
	}
	idx := strings.LastIndex(p, "/")
	if idx <= 0 {
		return "/"
	}
	return p[:idx]
}

// Matching returns cookies eligible to send to targetURL at now.
func (j *CookieJar) Matching(targetURL *url.URL, now time.Time) []CookieRecord {
	if j == nil || targetURL == nil {
		return nil
	}
	host := strings.ToLower(targetURL.Hostname())
	path := targetURL.Path
	if path == "" {
		path = "/"
	}
	isHTTPS := strings.EqualFold(targetURL.Scheme, "https")
	var out []CookieRecord
	for _, c := range j.Cookies {
		if !c.Expires.IsZero() && !c.Expires.After(now) {
			continue
		}
		if c.Secure && !isHTTPS {
			continue
		}
		if c.HostOnly {
			if host != c.Domain {
				continue
			}
		} else {
			if host != c.Domain && !strings.HasSuffix(host, "."+c.Domain) {
				continue
			}
		}
		if !cookiePathMatches(path, c.Path) {
			continue
		}
		out = append(out, c)
	}
	slices.SortStableFunc(out, func(a, b CookieRecord) int {
		if len(b.Path) != len(a.Path) {
			return len(b.Path) - len(a.Path)
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out
}

// HeaderFor builds the HTTP Cookie header string for targetURL.
func (j *CookieJar) HeaderFor(targetURL *url.URL, now time.Time) string {
	matches := j.Matching(targetURL, now)
	if len(matches) == 0 {
		return ""
	}
	parts := make([]string, 0, len(matches))
	for _, c := range matches {
		parts = append(parts, c.Name+"="+c.Value)
	}
	return strings.Join(parts, "; ")
}

func cookiePathMatches(reqPath, cookiePath string) bool {
	if cookiePath == "" || cookiePath == "/" {
		return true
	}
	if reqPath == cookiePath {
		return true
	}
	if strings.HasPrefix(reqPath, cookiePath) {
		if strings.HasSuffix(cookiePath, "/") || reqPath[len(cookiePath)] == '/' {
			return true
		}
	}
	return false
}

// ShuiyuanCredential holds a Discourse User API Key and client ID.
type ShuiyuanCredential struct {
	Key      string `json:"key"`
	ClientID string `json:"clientId"`
}

// MailCredential holds a SJTU email address and password.
type MailCredential struct {
	Address  string `json:"address"`
	Password string `json:"password"`
}

// ValidateToken verifies a printable ASCII token (1..4096 bytes).
func ValidateToken(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if len(s) == 0 || len(s) > 4096 {
		return "", NewFailure(ErrInvalidCredential)
	}
	for i := range len(s) {
		if s[i] < 0x21 || s[i] > 0x7e {
			return "", NewFailure(ErrInvalidCredential)
		}
	}
	return s, nil
}

// ValidateShuiyuan validates a ShuiyuanCredential.
func ValidateShuiyuan(c ShuiyuanCredential) (ShuiyuanCredential, error) {
	key, err := ValidateToken(c.Key)
	if err != nil {
		return ShuiyuanCredential{}, err
	}
	cid, err := ValidateToken(c.ClientID)
	if err != nil {
		return ShuiyuanCredential{}, err
	}
	return ShuiyuanCredential{Key: key, ClientID: cid}, nil
}

// ValidateMail validates a SJTU email credential.
func ValidateMail(c MailCredential) (MailCredential, error) {
	addr := strings.TrimSpace(c.Address)
	if len(addr) == 0 || len(addr) > 254 {
		return MailCredential{}, NewFailure(ErrMailCredential)
	}
	parsed, err := mail.ParseAddress(addr)
	if err != nil || parsed.Address != addr || !strings.HasSuffix(strings.ToLower(addr), "@sjtu.edu.cn") {
		return MailCredential{}, NewFailure(ErrMailCredential)
	}
	if len(c.Password) == 0 || len(c.Password) > 4096 {
		return MailCredential{}, NewFailure(ErrMailCredential)
	}
	for _, r := range c.Password {
		if unicode.IsControl(r) {
			return MailCredential{}, NewFailure(ErrMailCredential)
		}
	}
	return MailCredential{Address: addr, Password: c.Password}, nil
}

// Store manages encrypted per-service credential files protected by the OS keyring.
type Store struct {
	HomeDir string
	Keyring Keyring
	Now     func() time.Time

	localExecutable string
	InstallWarning  string
	UpdateBlocked   bool // updating an existing installation did not complete
}

// DefaultStore returns a Store wired to SJTU_MCP_HOME / ~/.sjtu-mcp and mygo.Secrets.
func DefaultStore() *Store {
	return &Store{
		Keyring: MyGoKeyring{},
		Now:     time.Now,
	}
}

func (s *Store) keyring() Keyring {
	if s.Keyring != nil {
		return s.Keyring
	}
	return MyGoKeyring{}
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// DataHome returns the validated absolute data directory (~/.sjtu-mcp or SJTU_MCP_HOME).
func (s *Store) DataHome() (string, error) {
	home := s.HomeDir
	if home == "" {
		home = os.Getenv("SJTU_MCP_HOME")
	}
	if home == "" {
		userHome, err := os.UserHomeDir()
		if err != nil || userHome == "" {
			return "", NewFailure(ErrStorage)
		}
		home = filepath.Join(userHome, ".sjtu-mcp")
	}
	if !filepath.IsAbs(home) {
		return "", NewFailure(ErrStorage)
	}
	return home, nil
}

func (s *Store) credDir(create bool) (string, error) {
	home, err := s.DataHome()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "credentials")
	if create {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", NewFailure(ErrStorage)
		}
	}
	info, err := os.Lstat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", NewFailure(ErrSignedOut)
		}
		return "", NewFailure(ErrStorage)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", NewFailure(ErrStorage)
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", NewFailure(ErrStorage)
	}
	return realDir, nil
}

// DownloadDir ensures and returns the validated real downloads directory.
func (s *Store) DownloadDir() (string, error) {
	home, err := s.DataHome()
	if err != nil {
		return "", NewFailure(ErrDownload)
	}
	dir := filepath.Join(home, "downloads")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", NewFailure(ErrDownload)
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", NewFailure(ErrDownload)
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", NewFailure(ErrDownload)
	}
	return realDir, nil
}

func credFile(dir string, svc Service) string {
	return filepath.Join(dir, string(svc)+".bin")
}

func keyringServiceName(dir string, svc Service) string {
	sum := sha256.Sum256([]byte(dir))
	return fmt.Sprintf("sjtu-mcp.v2.%s.%s", hex.EncodeToString(sum[:]), svc)
}

func purposeAAD(svc Service) []byte {
	return []byte("sjtu-mcp/" + string(svc) + "/v2")
}

func randomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (s *Store) keyFor(dir string, svc Service, create bool) (key []byte, fresh bool, err error) {
	ring := s.keyring()
	ksvc := keyringServiceName(dir, svc)
	secret, err := ring.Get(ksvc, string(svc))
	if err == nil {
		if len(secret) == 32 {
			return secret, false, nil
		}
		return nil, false, NewFailure(ErrUnreadable)
	}
	if !errors.Is(err, ErrSecretMissing) {
		return nil, false, NewFailure(ErrKeychain)
	}
	if !create {
		return nil, false, NewFailure(ErrUnreadable)
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, false, NewFailure(ErrKeychain)
	}
	if err := ring.Set(ksvc, string(svc), raw); err != nil {
		return nil, false, NewFailure(ErrKeychain)
	}
	saved, err := ring.Get(ksvc, string(svc))
	if err != nil || !bytes.Equal(saved, raw) {
		_ = ring.Delete(ksvc, string(svc))
		return nil, false, NewFailure(ErrKeychain)
	}
	return raw, true, nil
}

// CheckKeychain verifies read/write/delete access against the OS credential store.
func (s *Store) CheckKeychain() error {
	probe, err := randomHex(16)
	if err != nil {
		return NewFailure(ErrKeychain)
	}
	dir := "probe-" + probe
	_, fresh, err := s.keyFor(dir, ServiceTeaching, true)
	if err != nil {
		return NewFailure(ErrKeychain)
	}
	if !fresh {
		return NewFailure(ErrKeychain)
	}
	if err := s.keyring().Delete(keyringServiceName(dir, ServiceTeaching), string(ServiceTeaching)); err != nil {
		return NewFailure(ErrKeychain)
	}
	return nil
}

// CheckDirectory verifies atomic create/rename/delete in the credentials directory.
func (s *Store) CheckDirectory() error {
	dir, err := s.credDir(true)
	if err != nil {
		return err
	}
	id, err := randomHex(8)
	if err != nil {
		return NewFailure(ErrStorage)
	}
	target := filepath.Join(dir, ".check-"+id)
	defer os.Remove(target)
	if err := atomicWriteFile(target, nil); err != nil {
		return NewFailure(ErrStorage)
	}
	return nil
}

func atomicWriteFile(target string, data []byte) error {
	id, err := randomHex(8)
	if err != nil {
		return err
	}
	tmp := target + "." + id + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(tmp)
		if writeErr != nil {
			return writeErr
		}
		return closeErr
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (s *Store) exclusive(ctx context.Context, dir string, fn func() error) error {
	lockPath := filepath.Join(dir, ".lock")
	fl := flock.New(lockPath)
	lockCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	locked, err := fl.TryLockContext(lockCtx, 30*time.Millisecond)
	if err != nil || !locked {
		if ctx.Err() != nil {
			return NewFailure(ErrCancelled)
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return NewFailure(ErrBusy)
		}
		return NewFailure(ErrStorage)
	}
	defer func() { _ = fl.Unlock() }()
	return fn()
}

func seal(svc Service, payload []byte, key []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, NewFailure(ErrUnreadable)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, NewFailure(ErrUnreadable)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, NewFailure(ErrStorage)
	}
	ciphertext := gcm.Seal(nil, nonce, payload, purposeAAD(svc))
	out := make([]byte, 0, 1+len(nonce)+len(ciphertext))
	out = append(out, storeVersion)
	out = append(out, nonce...)
	out = append(out, ciphertext...)
	return out, nil
}

func openSealed(svc Service, raw []byte, key []byte) ([]byte, error) {
	if len(raw) <= 29 || raw[0] != storeVersion {
		return nil, NewFailure(ErrUnreadable)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, NewFailure(ErrUnreadable)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, NewFailure(ErrUnreadable)
	}
	ns := gcm.NonceSize()
	plain, err := gcm.Open(nil, raw[1:1+ns], raw[1+ns:], purposeAAD(svc))
	if err != nil {
		return nil, NewFailure(ErrUnreadable)
	}
	return plain, nil
}

type storedEnvelope struct {
	ID         string          `json:"id"`
	Jar        *CookieJar      `json:"jar,omitempty"`
	Credential json.RawMessage `json:"credential,omitempty"`
}

type loadedSnapshot struct {
	env     storedEnvelope
	raw     []byte
	key     []byte
	payload []byte
}

func (s *Store) loadLocked(dir string, svc Service) (*loadedSnapshot, error) {
	path := credFile(dir, svc)
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, NewFailure(ErrSignedOut, svc)
		}
		return nil, NewFailure(ErrUnreadable)
	}
	if !info.Mode().IsRegular() || info.Size() > maxSessionBytes {
		return nil, NewFailure(ErrUnreadable)
	}
	key, _, err := s.keyFor(dir, svc, false)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, NewFailure(ErrUnreadable)
	}
	payload, err := openSealed(svc, raw, key)
	if err != nil {
		return nil, err
	}
	var env storedEnvelope
	if err := json.Unmarshal(payload, &env); err != nil || env.ID == "" {
		return nil, NewFailure(ErrUnreadable)
	}
	return &loadedSnapshot{env: env, raw: raw, key: key, payload: payload}, nil
}

func (s *Store) savePayload(ctx context.Context, svc Service, payload []byte) error {
	if len(payload)+29 > maxSessionBytes {
		return NewFailure(ErrInvalidData)
	}
	dir, err := s.credDir(true)
	if err != nil {
		return err
	}
	return s.exclusive(ctx, dir, func() error {
		if ctx.Err() != nil {
			return NewFailure(ErrCancelled)
		}
		key, fresh, err := s.keyFor(dir, svc, true)
		if err != nil {
			return err
		}
		rollback := func() {
			if fresh {
				_ = s.keyring().Delete(keyringServiceName(dir, svc), string(svc))
			}
		}
		if ctx.Err() != nil {
			rollback()
			return NewFailure(ErrCancelled)
		}
		sealed, err := seal(svc, payload, key)
		if err != nil {
			rollback()
			return err
		}
		if err := atomicWriteFile(credFile(dir, svc), sealed); err != nil {
			rollback()
			return NewFailure(ErrStorage)
		}
		return nil
	})
}

// SaveTeachingSession encrypts and saves the teaching cookie jar.
func (s *Store) SaveTeachingSession(ctx context.Context, jar *CookieJar) error {
	if jar == nil || jar.Role != "" && !ValidTeachingRole(jar.Role) {
		return NewFailure(ErrInvalidData)
	}
	id, err := randomHex(16)
	if err != nil {
		return NewFailure(ErrStorage)
	}
	payload, err := json.Marshal(storedEnvelope{ID: id, Jar: jar})
	if err != nil {
		return NewFailure(ErrInvalidData)
	}
	return s.savePayload(ctx, ServiceTeaching, payload)
}

// SaveToken saves a validated Canvas or JCourse token.
func (s *Store) SaveToken(ctx context.Context, svc Service, token string) error {
	if svc != ServiceCanvas && svc != ServiceJCourse {
		return NewFailure(ErrUsage)
	}
	clean, err := ValidateToken(token)
	if err != nil {
		return err
	}
	return s.saveCredential(ctx, svc, clean)
}

// SaveShuiyuan saves a validated Shuiyuan credential.
func (s *Store) SaveShuiyuan(ctx context.Context, cred ShuiyuanCredential) error {
	clean, err := ValidateShuiyuan(cred)
	if err != nil {
		return err
	}
	return s.saveCredential(ctx, ServiceShuiyuan, clean)
}

// SaveMail saves a validated SJTU mail credential.
func (s *Store) SaveMail(ctx context.Context, cred MailCredential) error {
	clean, err := ValidateMail(cred)
	if err != nil {
		return err
	}
	return s.saveCredential(ctx, ServiceMail, clean)
}

func (s *Store) saveCredential(ctx context.Context, svc Service, value any) error {
	id, err := randomHex(16)
	if err != nil {
		return NewFailure(ErrStorage)
	}
	rawCred, err := json.Marshal(value)
	if err != nil {
		return NewFailure(ErrInvalidCredential)
	}
	payload, err := json.Marshal(storedEnvelope{ID: id, Credential: rawCred})
	if err != nil {
		return NewFailure(ErrStorage)
	}
	return s.savePayload(ctx, svc, payload)
}

// WithTeachingSession runs fn with a cloned teaching CookieJar, committing renewed cookies
// only when the session file and login ID remained unchanged during the request.
func WithTeachingSession[T any](ctx context.Context, s *Store, fn func(jar *CookieJar) (T, error)) (T, error) {
	var zero T
	dir, err := s.credDir(false)
	if err != nil {
		if IsFailureCode(err, ErrSignedOut) {
			return zero, NewFailure(ErrSignedOut, ServiceTeaching)
		}
		return zero, err
	}
	var snap *loadedSnapshot
	if err := s.exclusive(ctx, dir, func() error {
		var loadErr error
		snap, loadErr = s.loadLocked(dir, ServiceTeaching)
		return loadErr
	}); err != nil {
		return zero, err
	}
	if snap.env.Jar == nil {
		return zero, NewFailure(ErrUnreadable)
	}
	jar := snap.env.Jar.Clone()
	if jar.Role == "" {
		jar.Role = RoleStudent
	}
	if !ValidTeachingRole(jar.Role) {
		return zero, NewFailure(ErrUnreadable)
	}
	result, err := fn(jar)
	if err != nil {
		return zero, err
	}
	if err := s.exclusive(ctx, dir, func() error {
		current, loadErr := s.loadLocked(dir, ServiceTeaching)
		if loadErr != nil {
			return loadErr
		}
		if current.env.ID != snap.env.ID {
			return NewFailure(ErrChanged)
		}
		// Renew cookies only. A query may neither switch roles nor migrate an old login.
		jar.Role = snap.env.Jar.Role
		nextPayload, marshalErr := json.Marshal(storedEnvelope{ID: snap.env.ID, Jar: jar})
		if marshalErr != nil || len(nextPayload)+29 > maxSessionBytes {
			return NewFailure(ErrInvalidData)
		}
		if bytes.Equal(current.raw, snap.raw) && !bytes.Equal(nextPayload, snap.payload) {
			sealed, sealErr := seal(ServiceTeaching, nextPayload, current.key)
			if sealErr != nil {
				return sealErr
			}
			if writeErr := atomicWriteFile(credFile(dir, ServiceTeaching), sealed); writeErr != nil {
				return NewFailure(ErrStorage)
			}
		}
		return nil
	}); err != nil {
		return zero, err
	}
	return result, nil
}

// WithCredential runs fn with a decrypted credential for an extra service and verifies
// login ID consistency before returning results.
func WithCredential[C any, T any](
	ctx context.Context,
	s *Store,
	svc Service,
	validate func(C) (C, error),
	fn func(cred C, loginID string) (T, error),
) (T, error) {
	var zero T
	dir, err := s.credDir(false)
	if err != nil {
		if IsFailureCode(err, ErrSignedOut) {
			return zero, NewFailure(ErrSignedOut, svc)
		}
		return zero, err
	}
	var snap *loadedSnapshot
	if err := s.exclusive(ctx, dir, func() error {
		var loadErr error
		snap, loadErr = s.loadLocked(dir, svc)
		return loadErr
	}); err != nil {
		return zero, err
	}
	var parsed C
	if err := json.Unmarshal(snap.env.Credential, &parsed); err != nil {
		return zero, NewFailure(ErrUnreadable)
	}
	if validate != nil {
		if parsed, err = validate(parsed); err != nil {
			return zero, NewFailure(ErrUnreadable)
		}
	}
	result, err := fn(parsed, snap.env.ID)
	if err != nil {
		if IsFailureCode(err, ErrSignedOut) || IsFailureCode(err, ErrExpired) {
			return zero, NewFailure(SafeFailure(err).Code, svc)
		}
		return zero, err
	}
	if err := s.exclusive(ctx, dir, func() error {
		current, loadErr := s.loadLocked(dir, svc)
		if loadErr != nil {
			return loadErr
		}
		if current.env.ID != snap.env.ID {
			return NewFailure(ErrChanged)
		}
		return nil
	}); err != nil {
		return zero, err
	}
	return result, nil
}

// Logout deletes local credential file(s) and OS keyring entry(ies).
// Pass empty service to sign out of all services.
func (s *Store) Logout(ctx context.Context, svc Service, expectedLoginID string) error {
	dir, err := s.credDir(false)
	if err != nil {
		if IsFailureCode(err, ErrSignedOut) {
			return nil
		}
		return err
	}
	return s.exclusive(ctx, dir, func() error {
		if expectedLoginID != "" && svc != "" {
			snap, loadErr := s.loadLocked(dir, svc)
			if loadErr != nil {
				return loadErr
			}
			if snap.env.ID != expectedLoginID {
				return NewFailure(ErrChanged)
			}
		}
		targets := ServiceIDs
		if svc != "" {
			targets = []Service{svc}
		}
		cleanupFailed := false
		for _, id := range targets {
			_ = os.Remove(credFile(dir, id))
			if delErr := s.keyring().Delete(keyringServiceName(dir, id), string(id)); delErr != nil && !errors.Is(delErr, ErrSecretMissing) {
				cleanupFailed = true
			}
		}
		if cleanupFailed {
			return NewFailure(ErrCleanup)
		}
		return nil
	})
}
