package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"countnumbas/internal/crypto"
)

// Errors around the locked state.
var (
	ErrLocked       = errors.New("the ledger is locked; sign in to unlock it")
	ErrNoKey        = errors.New("no encryption key has been set")
	ErrWrongKey     = errors.New("that password does not unlock this ledger, or the file has been modified")
	ErrAlreadyKeyed = errors.New("this ledger is already encrypted with a different password")
)

// keyring holds the in-memory encryption key. It is never written to disk.
//
// The key lives only for the life of the process: on restart the app is locked
// until a password derives it again. That is the point of encrypting at rest.
type keyring struct {
	mu     sync.RWMutex
	key    []byte
	params crypto.Params
	// encrypted reports whether the file on disk is sealed. A legacy plaintext
	// ledger stays false until it is first sealed.
	encrypted bool
}

func (k *keyring) get() []byte {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return k.key
}

func (k *keyring) locked() bool { return len(k.get()) == 0 }

// SetKey installs a key derived from the user's password.
func (s *Store) SetKey(key []byte, params crypto.Params) {
	s.keys.mu.Lock()
	s.keys.key = append([]byte(nil), key...)
	s.keys.params = params
	s.keys.mu.Unlock()
}

// Locked reports whether the ledger needs a password before it can be written.
func (s *Store) Locked() bool {
	s.keys.mu.RLock()
	defer s.keys.mu.RUnlock()
	// A brand-new ledger with no file yet is not locked: the first password set
	// becomes its key, and there is nothing to protect before that.
	return s.keys.encrypted && len(s.keys.key) == 0
}

// Encrypted reports whether the file on disk is sealed.
func (s *Store) Encrypted() bool {
	s.keys.mu.RLock()
	defer s.keys.mu.RUnlock()
	return s.keys.encrypted
}

// EncryptionHeader returns the KDF parameters recorded in the file, so the
// caller can derive the right key before attempting decryption.
func (s *Store) EncryptionHeader() crypto.Params {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return crypto.Params{}
	}
	params, err := crypto.HeaderOf(raw)
	if err != nil {
		return crypto.Params{}
	}
	return params
}

// UnlockWith decrypts the ledger using a key derived from pw and, on success,
// keeps that key in memory so subsequent saves stay sealed.
func (s *Store) UnlockWith(key []byte) error {
	s.keys.mu.Lock()
	defer s.keys.mu.Unlock()

	raw, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}
	params, err := crypto.HeaderOf(raw)
	if err != nil {
		return err
	}
	plain, err := crypto.Decrypt(key, raw)
	if err != nil {
		return ErrWrongKey
	}
	var data Data
	if err := json.Unmarshal(plain, &data); err != nil {
		return fmt.Errorf("decrypted ledger did not parse: %w", err)
	}
	s.data = data
	s.applyDefaultsLocked()
	s.keys.key = append([]byte(nil), key...)
	s.keys.params = params
	s.keys.encrypted = true
	return nil
}

// EnableEncryption seals the current ledger with key. Used on first run and
// when migrating a legacy plaintext file.
func (s *Store) EnableEncryption(key []byte, params crypto.Params) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys.mu.Lock()
	s.keys.key = append([]byte(nil), key...)
	s.keys.params = params
	s.keys.encrypted = true
	s.keys.mu.Unlock()
	return s.save()
}

// Lock drops the encryption key and clears the in-memory ledger, returning the
// store to the state it boots in. This is what makes idle auto-lock meaningful:
// after locking, even a process that keeps running cannot read the books, and
// the next save would fail rather than write plaintext by accident.
func (s *Store) Lock() {
	s.mu.Lock()
	s.data = Data{Version: DataVersion, Settings: NewSettings()}
	s.mu.Unlock()

	s.keys.mu.Lock()
	// Zero the key bytes before dropping the reference so a copy left in memory
	// is not simply orphaned.
	for i := range s.keys.key {
		s.keys.key[i] = 0
	}
	s.keys.key = nil
	s.keys.mu.Unlock()
}

// ReplaceAll swaps the whole ledger for imported data, after writing a backup of
// what it is about to replace.
//
// Import is the most destructive operation the app has, so it is guarded three
// ways: the payload is validated first, the existing ledger is copied to disk
// before anything changes, and a locked store refuses outright rather than
// silently writing unsealed data.
func (s *Store) ReplaceAll(next Data) (backupPath string, err error) {
	if err := validateData(&next); err != nil {
		return "", err
	}
	if s.Locked() {
		return "", ErrLocked
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// Back up the current ledger before touching it. If this fails, nothing is
	// replaced: an import with no way back is not worth performing.
	current, jerr := json.MarshalIndent(s.data, "", "  ")
	if jerr != nil {
		return "", jerr
	}
	backupPath = fmt.Sprintf("%s.before-import-%s", s.path, time.Now().Format("20060102-150405"))
	if werr := os.WriteFile(backupPath, current, 0o600); werr != nil {
		return "", fmt.Errorf("write backup: %w", werr)
	}

	next.Version = DataVersion
	prev := s.data
	s.data = next
	s.applyDefaults()
	if serr := s.save(); serr != nil {
		s.data = prev
		return "", serr
	}
	return backupPath, nil
}

// validateData checks the shape of an imported ledger before it can replace
// anything. It looks for the mistakes a wrong file produces: no clients and no
// invoices at all, ids that collide, or invoices pointing at projects that do
// not exist.
func validateData(d *Data) error {
	if len(d.Clients) == 0 && len(d.Invoices) == 0 && len(d.Expenses) == 0 {
		return fmt.Errorf("this file has no clients, invoices or expenses")
	}
	seen := map[string]bool{}
	for _, c := range d.Clients {
		if c.ID == "" {
			return fmt.Errorf("a client is missing an id")
		}
		key := "c:" + c.ID
		if seen[key] {
			return fmt.Errorf("duplicate client id %q", c.ID)
		}
		seen[key] = true
	}
	projects := map[string]bool{}
	for _, p := range d.Projects {
		if p.ID == "" {
			return fmt.Errorf("a project is missing an id")
		}
		if seen["p:"+p.ID] {
			return fmt.Errorf("duplicate project id %q", p.ID)
		}
		seen["p:"+p.ID] = true
		projects[p.ID] = true
	}
	clients := map[string]bool{}
	for _, c := range d.Clients {
		clients[c.ID] = true
	}
	for _, inv := range d.Invoices {
		if inv.ID == "" {
			return fmt.Errorf("an invoice is missing an id")
		}
		if inv.ProjectID != "" && !projects[inv.ProjectID] {
			return fmt.Errorf("invoice %s points at a project that is not in this file", inv.Number)
		}
		if inv.ClientID != "" && !clients[inv.ClientID] {
			return fmt.Errorf("invoice %s points at a client that is not in this file", inv.Number)
		}
		if inv.AmountCents < 0 {
			return fmt.Errorf("invoice %s has a negative amount", inv.Number)
		}
	}
	return nil
}
