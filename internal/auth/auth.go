// Package auth implements the app's single-password login: a PBKDF2-SHA256
// credential file, HMAC-signed session cookies, and a small login throttle.
//
// Deliberately stdlib-only. PBKDF2 is short enough to spell out, and keeping
// the dependency list at zero means `go build` never needs the network.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	pbkdf2Iterations = 210_000
	saltLen          = 16
	keyLen           = 32
	sessionTTL       = 30 * 24 * time.Hour
	cookieName       = "cn_session"
	// DefaultIdle is how long a session survives without a request. The whole
	// point of a locking ledger is that walking away closes it.
	DefaultIdle = 5 * time.Minute
)

// ErrBadPassword is returned when the presented password does not match.
var ErrBadPassword = errors.New("incorrect password")

// Credentials is the on-disk password record. Salt and hash are base64.
type Credentials struct {
	Salt       string    `json:"salt"`
	Hash       string    `json:"hash"`
	Iterations int       `json:"iterations"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// Manager owns credentials plus the session signing secret.
type Manager struct {
	mu       sync.RWMutex
	dir      string
	creds    Credentials
	secret   []byte
	attempts map[string]*attempt

	// now is swappable in tests.
	now func() time.Time
	// idle is how long a session may go unused. Zero disables the check.
	idle time.Duration
}

// SetIdle configures the inactivity timeout. Zero keeps the legacy behaviour
// where only the absolute 30-day expiry applies.
func (m *Manager) SetIdle(d time.Duration) {
	m.mu.Lock()
	m.idle = d
	m.mu.Unlock()
}

// Idle reports the configured inactivity timeout.
func (m *Manager) Idle() time.Duration {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.idle
}

type attempt struct {
	count int
	until time.Time
}

func (m *Manager) clock() time.Time {
	if m.now != nil {
		return m.now()
	}
	return time.Now()
}

// Open loads (or creates) the credentials and secret files under dir.
// When no password exists yet, the returned Manager reports Configured() ==
// false and the server refuses all logins until SetPassword is called.
func Open(dir string) (*Manager, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	m := &Manager{dir: dir, attempts: map[string]*attempt{}}

	if raw, err := os.ReadFile(filepath.Join(dir, "credentials.json")); err == nil {
		if err := json.Unmarshal(raw, &m.creds); err != nil {
			return nil, fmt.Errorf("parse credentials: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	secretPath := filepath.Join(dir, "session.key")
	if raw, err := os.ReadFile(secretPath); err == nil && len(raw) >= 32 {
		m.secret = raw
	} else {
		secret := make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			return nil, err
		}
		if err := os.WriteFile(secretPath, secret, 0o600); err != nil {
			return nil, err
		}
		m.secret = secret
	}
	return m, nil
}

// Configured reports whether a password has been set.
func (m *Manager) Configured() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.creds.Hash != ""
}

// SetPassword hashes and persists a new password.
func (m *Manager) SetPassword(pw string) error {
	if len(strings.TrimSpace(pw)) < 8 {
		return errors.New("password must be at least 8 characters")
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	key := pbkdf2SHA256([]byte(pw), salt, pbkdf2Iterations, keyLen)

	m.mu.Lock()
	defer m.mu.Unlock()
	m.creds = Credentials{
		Salt:       base64.StdEncoding.EncodeToString(salt),
		Hash:       base64.StdEncoding.EncodeToString(key),
		Iterations: pbkdf2Iterations,
		UpdatedAt:  m.clock(),
	}
	raw, err := json.MarshalIndent(m.creds, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(m.dir, "credentials.json"), raw, 0o600)
}

// ChangePassword verifies the old password before setting the new one.
func (m *Manager) ChangePassword(oldPw, newPw string) error {
	if !m.Configured() {
		return m.SetPassword(newPw)
	}
	if !m.Verify(oldPw) {
		return ErrBadPassword
	}
	return m.SetPassword(newPw)
}

// Verify checks a password in constant time.
func (m *Manager) Verify(pw string) bool {
	m.mu.RLock()
	creds := m.creds
	m.mu.RUnlock()
	if creds.Hash == "" {
		return false
	}
	salt, err := base64.StdEncoding.DecodeString(creds.Salt)
	if err != nil {
		return false
	}
	want, err := base64.StdEncoding.DecodeString(creds.Hash)
	if err != nil {
		return false
	}
	got := pbkdf2SHA256([]byte(pw), salt, creds.Iterations, len(want))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// ---------------------------------------------------------------------------
// Login throttle
// ---------------------------------------------------------------------------

// Allow reports whether a login attempt from ip may proceed right now, and
// records the attempt. Five failures lock the ip out for five minutes. This is
// a local-only app, so the goal is simply to make offline guessing dull.
func (m *Manager) Allow(ip string) (bool, time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.attempts[ip]
	if !ok {
		return true, 0
	}
	if !a.until.IsZero() && m.clock().Before(a.until) {
		return false, a.until.Sub(m.clock())
	}
	return true, 0
}

// RecordFailure bumps the failure counter for ip.
func (m *Manager) RecordFailure(ip string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.attempts[ip]
	if !ok {
		a = &attempt{}
		m.attempts[ip] = a
	}
	if !a.until.IsZero() && !m.clock().Before(a.until) {
		a.count = 0
		a.until = time.Time{}
	}
	a.count++
	if a.count >= 5 {
		a.until = m.clock().Add(5 * time.Minute)
		a.count = 0
	}
}

// ClearFailures forgets an ip's failures after a successful login.
func (m *Manager) ClearFailures(ip string) {
	m.mu.Lock()
	delete(m.attempts, ip)
	m.mu.Unlock()
}

// ---------------------------------------------------------------------------
// Sessions
// ---------------------------------------------------------------------------

// NewSession mints a signed token valid for sessionTTL, with an idle deadline
// of now+idle. The deadline is inside the signed payload, so a client cannot
// extend its own life by editing the cookie.
func (m *Manager) NewSession() string {
	now := m.clock()
	exp := now.Add(sessionTTL).Unix()
	var idleExp int64
	if d := m.Idle(); d > 0 {
		idleExp = now.Add(d).Unix()
	}
	payload := fmt.Sprintf("v2.%d.%d", exp, idleExp)
	return payload + "." + m.sign(payload)
}

// RefreshSession re-mints a token from an existing valid one, pushing the idle
// deadline forward. It returns "" when the token is no longer usable, which
// tells the caller to stop renewing.
func (m *Manager) RefreshSession(token string) string {
	if !m.ValidSession(token) {
		return ""
	}
	return m.NewSession()
}

// ValidSession reports whether token is well-formed, unexpired and signed by
// this Manager.
func (m *Manager) ValidSession(token string) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 4 || parts[0] != "v2" {
		return false
	}
	payload := parts[0] + "." + parts[1] + "." + parts[2]
	if !hmac.Equal([]byte(parts[3]), []byte(m.sign(payload))) {
		return false
	}
	var exp, idleExp int64
	if _, err := fmt.Sscanf(parts[1], "%d", &exp); err != nil {
		return false
	}
	if _, err := fmt.Sscanf(parts[2], "%d", &idleExp); err != nil {
		return false
	}
	now := m.clock().Unix()
	if now >= exp {
		return false
	}
	// An idle deadline of 0 means the check was disabled when the token was
	// minted; otherwise inactivity alone ends the session.
	if idleExp > 0 && now >= idleExp {
		return false
	}
	return true
}

// CookieName is the session cookie's name.
func CookieName() string { return cookieName }

func (m *Manager) sign(payload string) string {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// ---------------------------------------------------------------------------
// PBKDF2 (RFC 2898) over HMAC-SHA256
// ---------------------------------------------------------------------------

func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	prf := hmac.New(sha256.New, password)
	hashLen := prf.Size()
	numBlocks := (keyLen + hashLen - 1) / hashLen
	out := make([]byte, 0, numBlocks*hashLen)
	var buf [4]byte
	for block := 1; block <= numBlocks; block++ {
		prf.Reset()
		prf.Write(salt)
		binary.BigEndian.PutUint32(buf[:], uint32(block))
		prf.Write(buf[:])
		u := prf.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)
		for n := 2; n <= iter; n++ {
			prf.Reset()
			prf.Write(u)
			u = prf.Sum(u[:0])
			for i := range t {
				t[i] ^= u[i]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLen]
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, perm); err != nil {
		return err
	}
	return os.Rename(name, path)
}
