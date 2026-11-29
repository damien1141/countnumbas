package auth

import (
	"testing"
	"time"
)

func TestSetAndVerifyPassword(t *testing.T) {
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if m.Configured() {
		t.Fatal("a fresh manager must not claim to be configured")
	}
	if err := m.SetPassword("correct horse battery"); err != nil {
		t.Fatalf("SetPassword: %v", err)
	}
	if !m.Configured() {
		t.Error("Configured should be true after SetPassword")
	}
	if !m.Verify("correct horse battery") {
		t.Error("the correct password did not verify")
	}
	if m.Verify("wrong password") {
		t.Error("a wrong password verified")
	}
	if m.Verify("") {
		t.Error("an empty password verified")
	}
}

func TestPasswordMinimumLength(t *testing.T) {
	m, _ := Open(t.TempDir())
	if err := m.SetPassword("short"); err == nil {
		t.Error("a short password should be rejected")
	}
	if err := m.SetPassword("        "); err == nil {
		t.Error("a whitespace-only password should be rejected")
	}
}

func TestPasswordSurvivesReopen(t *testing.T) {
	dir := t.TempDir()
	m, _ := Open(dir)
	if err := m.SetPassword("persisted-password"); err != nil {
		t.Fatal(err)
	}

	// A restart (a new Manager over the same dir) must still accept it.
	m2, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if !m2.Verify("persisted-password") {
		t.Error("password did not survive a reopen")
	}
}

func TestChangePasswordRequiresCurrent(t *testing.T) {
	m, _ := Open(t.TempDir())
	_ = m.SetPassword("original-pass")

	if err := m.ChangePassword("wrong-pass", "brand-new-pass"); err != ErrBadPassword {
		t.Errorf("ChangePassword with a bad current password = %v, want ErrBadPassword", err)
	}
	if !m.Verify("original-pass") {
		t.Error("a failed change must not alter the stored password")
	}
	if err := m.ChangePassword("original-pass", "brand-new-pass"); err != nil {
		t.Errorf("ChangePassword: %v", err)
	}
	if !m.Verify("brand-new-pass") || m.Verify("original-pass") {
		t.Error("password was not replaced")
	}
}

func TestSessions(t *testing.T) {
	m, _ := Open(t.TempDir())
	tok := m.NewSession()
	if tok == "" {
		t.Fatal("NewSession returned an empty token")
	}
	if !m.ValidSession(tok) {
		t.Error("a fresh session should be valid")
	}
	if m.ValidSession("") {
		t.Error("an empty token must be rejected")
	}
	if m.ValidSession("garbage") {
		t.Error("a malformed token must be rejected")
	}
	if m.ValidSession(tok + "x") {
		t.Error("a tampered signature must be rejected")
	}
	// Forging an expiry must fail because the HMAC covers the payload.
	if m.ValidSession("v1.99999999999.AAAA") {
		t.Error("a forged payload must be rejected")
	}
}

func TestSessionExpiry(t *testing.T) {
	m, _ := Open(t.TempDir())
	now := time.Now()
	m.now = func() time.Time { return now }

	tok := m.NewSession()
	if !m.ValidSession(tok) {
		t.Error("session should be valid at issue time")
	}

	// Move past the TTL.
	m.now = func() time.Time { return now.Add(sessionTTL + time.Hour) }
	if m.ValidSession(tok) {
		t.Error("an expired session must be rejected")
	}
}

func TestLoginThrottle(t *testing.T) {
	m, _ := Open(t.TempDir())
	now := time.Now()
	m.now = func() time.Time { return now }

	ip := "127.0.0.1"
	if ok, _ := m.Allow(ip); !ok {
		t.Fatal("first attempt should be allowed")
	}
	// Five failures lock the ip out.
	for i := 0; i < 5; i++ {
		m.RecordFailure(ip)
	}
	ok, wait := m.Allow(ip)
	if ok {
		t.Error("the ip should be locked out after five failures")
	}
	if wait <= 0 {
		t.Error("a locked-out attempt should report a wait time")
	}

	// Once the window passes, attempts are allowed again.
	m.now = func() time.Time { return now.Add(6 * time.Minute) }
	if ok, _ := m.Allow(ip); !ok {
		t.Error("the ip should be unlocked after the window")
	}

	// A successful login clears the counter.
	m.ClearFailures(ip)
	if ok, _ := m.Allow(ip); !ok {
		t.Error("cleared failures should allow an attempt")
	}
}

func TestThrottleIsPerIP(t *testing.T) {
	m, _ := Open(t.TempDir())
	for i := 0; i < 5; i++ {
		m.RecordFailure("10.0.0.1")
	}
	if ok, _ := m.Allow("10.0.0.1"); ok {
		t.Error("the offending ip should be blocked")
	}
	if ok, _ := m.Allow("10.0.0.2"); !ok {
		t.Error("an unrelated ip must not be affected")
	}
}

func TestSessionSecretPersists(t *testing.T) {
	dir := t.TempDir()
	m, _ := Open(dir)
	tok := m.NewSession()

	// A restart must still honour the old cookie, or every redeploy logs you out.
	m2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !m2.ValidSession(tok) {
		t.Error("sessions did not survive a restart")
	}
}

// TestPBKDF2KnownVector pins the KDF against RFC 6070-style expectations so a
// refactor of the loop cannot silently weaken the hash.
func TestPBKDF2KnownVector(t *testing.T) {
	// PBKDF2-HMAC-SHA256("password", "salt", 1, 32) is a published constant.
	got := pbkdf2SHA256([]byte("password"), []byte("salt"), 1, 32)
	want := []byte{
		0x12, 0x0f, 0xb6, 0xcf, 0xfc, 0xf8, 0xb3, 0x2c,
		0x43, 0xe7, 0x22, 0x52, 0x56, 0xc4, 0xf8, 0x37,
		0xa8, 0x65, 0x48, 0xc9, 0x2c, 0xcc, 0x35, 0x48,
		0x08, 0x05, 0x98, 0x7c, 0xb7, 0x0b, 0xe1, 0x7b,
	}
	if len(got) != len(want) {
		t.Fatalf("length = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("pbkdf2 byte %d = %02x, want %02x", i, got[i], want[i])
		}
	}
}

func TestPBKDF2KeyLength(t *testing.T) {
	for _, n := range []int{16, 32, 64, 100} {
		if got := len(pbkdf2SHA256([]byte("p"), []byte("s"), 2, n)); got != n {
			t.Errorf("key length = %d, want %d", got, n)
		}
	}
}

func TestIdleExpiry(t *testing.T) {
	m, _ := Open(t.TempDir())
	m.SetIdle(5 * time.Minute)
	now := time.Now()
	m.now = func() time.Time { return now }

	tok := m.NewSession()
	if !m.ValidSession(tok) {
		t.Fatal("fresh session should be valid")
	}

	// Four minutes of silence is still fine.
	now = now.Add(4 * time.Minute)
	if !m.ValidSession(tok) {
		t.Error("session expired before the idle timeout")
	}

	// Six minutes of silence ends it, well before the 30-day absolute expiry.
	now = now.Add(6 * time.Minute)
	if m.ValidSession(tok) {
		t.Error("session survived longer than the idle timeout")
	}
}

func TestActivityExtendsIdle(t *testing.T) {
	m, _ := Open(t.TempDir())
	m.SetIdle(5 * time.Minute)
	now := time.Now()
	m.now = func() time.Time { return now }

	tok := m.NewSession()
	// Use it every 4 minutes for 20 minutes; it must stay alive throughout.
	for i := 0; i < 5; i++ {
		now = now.Add(4 * time.Minute)
		if !m.ValidSession(tok) {
			t.Fatalf("session died during active use at step %d", i)
		}
		tok = m.RefreshSession(tok)
		if tok == "" {
			t.Fatalf("refresh failed at step %d", i)
		}
	}
}

func TestIdleDisabled(t *testing.T) {
	m, _ := Open(t.TempDir())
	m.SetIdle(0) // explicit opt-out
	now := time.Now()
	m.now = func() time.Time { return now }

	tok := m.NewSession()
	now = now.Add(72 * time.Hour)
	if !m.ValidSession(tok) {
		t.Error("with idle disabled, only the absolute expiry should apply")
	}
}

func TestRefreshRejectsDeadSession(t *testing.T) {
	m, _ := Open(t.TempDir())
	m.SetIdle(time.Minute)
	now := time.Now()
	m.now = func() time.Time { return now }

	tok := m.NewSession()
	now = now.Add(2 * time.Minute)
	// Refreshing a dead session must not resurrect it.
	if got := m.RefreshSession(tok); got != "" {
		t.Error("a stale session was refreshed instead of rejected")
	}
}
