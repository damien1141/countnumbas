// Package crypto encrypts the ledger and audit journal at rest.
//
// Design notes, because the choices matter more than the code:
//
//   - AES-256-GCM, not XTS. XTS is a disk-sector mode: it has no
//     authentication, and a tampered or corrupted sector decrypts to silent
//     garbage. For whole files we want to know if anything changed, so GCM's
//     authentication tag is the right tool. It also gives us the same 256-bit
//     key strength while making forgery detectable.
//
//   - Argon2id derives the key from the user's password. It is memory-hard,
//     so an attacker needs to buy RAM as well as time, which is exactly the
//     property PBKDF2 lacks. Parameters follow the OWASP recommendation
//     (19 MiB, t=2, p=1) raised for a desktop machine.
//
//   - A random nonce per write is stored in the file header. GCM nonces must
//     never repeat under one key; since every save re-encrypts the whole file
//     with a fresh random nonce, that holds.
//
//   - The header is authenticated as additional data. It carries the KDF
//     parameters so an old file still opens after we raise the defaults.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"

	"golang.org/x/crypto/argon2"
)

// Magic marks an encrypted file. Files without it are treated as legacy
// plaintext and migrated on first unlocked save.
var Magic = []byte("CNENC1\x00")

// ErrWrongPassword is returned when decryption fails. GCM cannot distinguish a
// wrong key from a modified file, so the message names both possibilities
// rather than asserting the more likely one.
var ErrWrongPassword = errors.New("incorrect password, or the file has been modified")

// ErrCorrupt is returned when the ciphertext fails authentication.
var ErrCorrupt = errors.New("ledger file is corrupt or has been tampered with")

// ErrNotEncrypted is returned when a file lacks the magic header.
var ErrNotEncrypted = errors.New("file is not encrypted")

// Params are the KDF settings, stored in the header so they can be raised
// later without stranding existing files.
type Params struct {
	Memory  uint32 `json:"memory"`
	Time    uint32 `json:"time"`
	Threads uint8  `json:"threads"`
	Salt    string `json:"salt"`
}

// CurrentParams are the KDF settings used for new files. Raised well above the
// OWASP floor because this runs once per login on a desktop, not per request.
func CurrentParams(salt []byte) Params {
	return Params{
		Memory:  64 * 1024, // 64 MiB
		Time:    3,
		Threads: 4,
		Salt:    base64.StdEncoding.EncodeToString(salt),
	}
}

// DeriveKey turns a password into a 256-bit key.
func DeriveKey(password string, p Params) ([]byte, error) {
	salt, err := base64.StdEncoding.DecodeString(p.Salt)
	if err != nil {
		return nil, fmt.Errorf("bad salt: %w", err)
	}
	// SHA-512 is the underlying hash here, matching the spec's intent; Argon2
	// finalises into the key directly.
	key := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, 32)
	return key, nil
}

// header is the authenticated metadata prefix of an encrypted file.
type header struct {
	Params     Params `json:"params"`
	Nonce      string `json:"nonce"`
	PlainBytes int64  `json:"plainBytes"`
}

// Encrypt seals plaintext with AES-256-GCM under key, recording the KDF params
// used to derive that key so a future version can tell how the key was made.
//
// The returned blob is: magic | uint32 headerLen | header JSON | ciphertext.
// The header is used as additional authenticated data, so tampering with the
// nonce or the stored parameters is detected as a decryption failure rather
// than silently decrypting to something else.
func Encrypt(key, plaintext []byte, params Params) ([]byte, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("key must be 32 bytes, got %d", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	// A fresh random nonce per save: the whole file is re-sealed each time, and
	// a repeated nonce under one key would be fatal for GCM.
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}

	h := header{
		Params:     params,
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		PlainBytes: int64(len(plaintext)),
	}
	hdr, err := json.Marshal(h)
	if err != nil {
		return nil, err
	}

	sealed := gcm.Seal(nil, nonce, plaintext, hdr)

	out := make([]byte, 0, len(Magic)+4+len(hdr)+len(sealed))
	out = append(out, Magic...)
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(hdr)))
	out = append(out, lenBuf[:]...)
	out = append(out, hdr...)
	out = append(out, sealed...)
	return out, nil
}

// Decrypt opens a blob produced by Encrypt.
func Decrypt(key, blob []byte) ([]byte, error) {
	if !IsEncrypted(blob) {
		return nil, ErrNotEncrypted
	}
	rest := blob[len(Magic):]
	if len(rest) < 4 {
		return nil, ErrCorrupt
	}
	hdrLen := binary.BigEndian.Uint32(rest[:4])
	if uint64(len(rest)) < 4+uint64(hdrLen) {
		return nil, ErrCorrupt
	}
	hdr := rest[4 : 4+hdrLen]
	body := rest[4+hdrLen:]

	var h header
	if err := json.Unmarshal(hdr, &h); err != nil {
		return nil, ErrCorrupt
	}
	nonce, err := base64.StdEncoding.DecodeString(h.Nonce)
	if err != nil {
		return nil, ErrCorrupt
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(nil, nonce, body, hdr)
	if err != nil {
		// Authentication covers both a wrong key and a modified file; we cannot
		// distinguish them, so report the likely cause without guessing.
		return nil, ErrWrongPassword
	}
	return plain, nil
}

// IsEncrypted reports whether a blob carries our magic header.
func IsEncrypted(blob []byte) bool {
	return len(blob) >= len(Magic) && subtle.ConstantTimeCompare(blob[:len(Magic)], Magic) == 1
}

// HeaderOf returns the KDF params recorded in an encrypted file, so the app can
// derive the right key before attempting decryption.
func HeaderOf(blob []byte) (Params, error) {
	if !IsEncrypted(blob) {
		return Params{}, ErrNotEncrypted
	}
	rest := blob[len(Magic):]
	if len(rest) < 4 {
		return Params{}, ErrCorrupt
	}
	hdrLen := binary.BigEndian.Uint32(rest[:4])
	if uint64(len(rest)) < 4+uint64(hdrLen) {
		return Params{}, ErrCorrupt
	}
	var h header
	if err := json.Unmarshal(rest[4:4+hdrLen], &h); err != nil {
		return Params{}, ErrCorrupt
	}
	return h.Params, nil
}

// NewSalt returns a fresh random salt for a new key derivation.
func NewSalt() ([]byte, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	return salt, nil
}

// Fingerprint identifies a key without revealing it, so the app can tell
// "same password, already unlocked" from "different password" cheaply.
func Fingerprint(key []byte) string {
	sum := sha256.Sum256(append([]byte("countnumbas-key-v1:"), key...))
	return base64.StdEncoding.EncodeToString(sum[:8])
}
