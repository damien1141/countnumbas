package crypto

import (
	"bytes"
	"errors"
	"testing"
)

func testKey(t *testing.T, pw string, p Params) []byte {
	t.Helper()
	k, err := DeriveKey(pw, p)
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	return k
}

func TestRoundTrip(t *testing.T) {
	salt, _ := NewSalt()
	p := CurrentParams(salt)
	key := testKey(t, "correct horse battery staple", p)

	plain := []byte(`{"clients":[{"id":"c1","name":"Osei"}]}`)
	blob, err := Encrypt(key, plain, p)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if !IsEncrypted(blob) {
		t.Fatal("blob lacks the magic header")
	}
	// No plaintext may survive in the ciphertext.
	if bytes.Contains(blob, []byte("Osei")) {
		t.Fatal("plaintext leaked into the encrypted blob")
	}
	got, err := Decrypt(key, blob)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Error("round trip changed the data")
	}
}

func TestWrongPasswordRejected(t *testing.T) {
	salt, _ := NewSalt()
	p := CurrentParams(salt)
	key := testKey(t, "right-password", p)
	blob, _ := Encrypt(key, []byte("secret"), p)

	wrongKey := testKey(t, "wrong-password", p)
	if _, err := Decrypt(wrongKey, blob); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("wrong password = %v, want ErrWrongPassword", err)
	}
}

func TestTamperDetected(t *testing.T) {
	salt, _ := NewSalt()
	p := CurrentParams(salt)
	key := testKey(t, "pw", p)
	blob, _ := Encrypt(key, []byte(`{"amountCents":100}`), p)

	// Flip one bit in the ciphertext body.
	bad := append([]byte(nil), blob...)
	bad[len(bad)-20] ^= 0x01
	if _, err := Decrypt(key, bad); err == nil {
		t.Fatal("a modified ciphertext decrypted successfully")
	}

	// Flip a bit in the header: the header is authenticated, so this must fail
	// too. This is the property XTS would not have given us.
	badHeader := append([]byte(nil), blob...)
	badHeader[len(Magic)+4+2] ^= 0x01
	if _, err := Decrypt(key, badHeader); err == nil {
		t.Fatal("a modified header decrypted successfully")
	}
}

func TestNonceIsFreshPerWrite(t *testing.T) {
	salt, _ := NewSalt()
	p := CurrentParams(salt)
	key := testKey(t, "pw", p)

	a, _ := Encrypt(key, []byte("same"), p)
	b, _ := Encrypt(key, []byte("same"), p)
	if bytes.Equal(a, b) {
		t.Fatal("two encryptions of identical plaintext produced identical output")
	}
}

func TestHeaderRoundTrip(t *testing.T) {
	salt, _ := NewSalt()
	p := CurrentParams(salt)
	key := testKey(t, "pw", p)
	blob, _ := Encrypt(key, []byte("x"), p)

	got, err := HeaderOf(blob)
	if err != nil {
		t.Fatalf("header: %v", err)
	}
	if got.Salt != p.Salt || got.Memory != p.Memory || got.Time != p.Time || got.Threads != p.Threads {
		t.Errorf("header = %+v, want %+v", got, p)
	}
}

func TestNotEncrypted(t *testing.T) {
	if _, err := Decrypt([]byte("x"), []byte(`{"plain":true}`)); !errors.Is(err, ErrNotEncrypted) {
		t.Errorf("plaintext = %v, want ErrNotEncrypted", err)
	}
}

func TestKeyLengthEnforced(t *testing.T) {
	salt, _ := NewSalt()
	p := CurrentParams(salt)
	if _, err := Encrypt(make([]byte, 16), []byte("x"), p); err == nil {
		t.Error("a 16-byte key was accepted")
	}
}
