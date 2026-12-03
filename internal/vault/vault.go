// Package vault protects persisted tokens and portable drawing envelopes.
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sync"
	"unicode/utf8"

	"github.com/yuseferi/drawchi/internal/provider"
)

const Key = "goexcali_vault"
const Iterations = 600000

// The verifier plaintext and envelope type are persistent format identifiers;
// changing them would lock existing vaults or break shared encrypted files.
const checkText = "drawvault vault verifier v1"
const envelopeType = "drawvault-encrypted"

type KV interface {
	Get(string) (string, error)
	Set(string, string) error
	Delete(string) error
}
type Status struct {
	Enabled  bool `json:"enabled"`
	Unlocked bool `json:"unlocked"`
}
type kdf struct {
	Name       string `json:"name"`
	Iterations int    `json:"iterations"`
	Salt       []byte `json:"salt"`
}
type envelope struct {
	Type    string `json:"type"`
	Version int    `json:"version"`
	KDF     kdf    `json:"kdf"`
	Cipher  string `json:"cipher"`
	IV      []byte `json:"iv"`
	Data    []byte `json:"data"`
}
type verifier struct {
	Salt       []byte `json:"salt"`
	Iterations int    `json:"iterations"`
	Check      string `json:"check"`
}

// Manager keeps the passphrase in memory as well as the profile key: separate
// file salts require deriving new keys. Both and the key cache are discarded on lock.
type Manager struct {
	mu         sync.Mutex
	kv         KV
	passphrase string
	profile    []byte
	salt       []byte
	cache      map[string][]byte
}

func New(kv KV) *Manager { return &Manager{kv: kv} }
func Derive(passphrase string, salt []byte, iterations int) ([]byte, error) {
	return pbkdf2.Key(sha256.New, passphrase, salt, iterations, 32)
}
func (v *Manager) status() (Status, error) {
	raw, err := v.kv.Get(Key)
	return Status{Enabled: raw != "", Unlocked: raw != "" && v.profile != nil}, err
}
func (v *Manager) Status() (Status, error) { v.mu.Lock(); defer v.mu.Unlock(); return v.status() }
func (v *Manager) reset() {
	for _, k := range v.cache {
		clear(k)
	}
	clear(v.profile)
	v.profile = nil
	v.salt = nil
	v.passphrase = ""
	v.cache = nil
}
func (v *Manager) Lock() (Status, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.reset()
	return v.status()
}
func random(n int) ([]byte, error) { b := make([]byte, n); _, err := rand.Read(b); return b, err }
func seal(key, salt, data []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	iv, err := random(g.NonceSize())
	if err != nil {
		return nil, err
	}
	return json.Marshal(envelope{Type: envelopeType, Version: 1, KDF: kdf{Name: "PBKDF2-SHA256", Iterations: Iterations, Salt: salt}, Cipher: "AES-256-GCM", IV: iv, Data: g.Seal(nil, iv, data, nil)})
}
func parse(data []byte) (envelope, error) {
	var e envelope
	if json.Unmarshal(data, &e) != nil || e.Type != envelopeType || e.Version != 1 || e.KDF.Name != "PBKDF2-SHA256" || e.KDF.Iterations != Iterations || len(e.KDF.Salt) != 16 || e.Cipher != "AES-256-GCM" || len(e.IV) != 12 || len(e.Data) < 16 {
		return e, fmt.Errorf("invalid encrypted envelope: %w", provider.ErrInvalidInput)
	}
	return e, nil
}
func open(key []byte, e envelope) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	p, err := g.Open(nil, e.IV, e.Data, nil)
	if err != nil {
		return nil, fmt.Errorf("unable to decrypt: %w", provider.ErrBadPassphrase)
	}
	return p, nil
}
func (v *Manager) Enable(passphrase string) (Status, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	st, err := v.status()
	if err != nil {
		return st, err
	}
	if st.Enabled {
		return st, fmt.Errorf("vault already enabled: %w", provider.ErrInvalidInput)
	}
	if utf8.RuneCountInString(passphrase) < 10 {
		return st, fmt.Errorf("passphrase must have at least 10 characters: %w", provider.ErrInvalidInput)
	}
	salt, err := random(16)
	if err != nil {
		return st, err
	}
	key, err := Derive(passphrase, salt, Iterations)
	if err != nil {
		return st, err
	}
	check, err := seal(key, salt, []byte(checkText))
	if err != nil {
		return st, err
	}
	raw, err := json.Marshal(verifier{salt, Iterations, string(check)})
	if err != nil {
		return st, err
	}
	if err = v.kv.Set(Key, string(raw)); err != nil {
		return st, err
	}
	v.passphrase = passphrase
	v.profile = key
	v.salt = salt
	v.cache = map[string][]byte{}
	return v.status()
}
func (v *Manager) unlock(passphrase string) (Status, error) {
	st, err := v.status()
	if err != nil {
		return st, err
	}
	if !st.Enabled {
		return st, fmt.Errorf("vault not enabled: %w", provider.ErrInvalidInput)
	}
	raw, err := v.kv.Get(Key)
	if err != nil {
		return st, err
	}
	var ver verifier
	if json.Unmarshal([]byte(raw), &ver) != nil || len(ver.Salt) != 16 || ver.Iterations != Iterations {
		return st, fmt.Errorf("invalid vault verifier: %w", provider.ErrInvalidInput)
	}
	env, err := parse([]byte(ver.Check))
	if err != nil {
		return st, err
	}
	if string(env.KDF.Salt) != string(ver.Salt) {
		return st, fmt.Errorf("invalid vault verifier salt: %w", provider.ErrInvalidInput)
	}
	key, err := Derive(passphrase, ver.Salt, ver.Iterations)
	if err != nil {
		return st, err
	}
	p, err := open(key, env)
	if err != nil {
		return st, err
	}
	if string(p) != checkText {
		return st, fmt.Errorf("bad passphrase: %w", provider.ErrBadPassphrase)
	}
	v.reset()
	v.passphrase = passphrase
	v.profile = key
	v.salt = ver.Salt
	v.cache = map[string][]byte{}
	return v.status()
}
func (v *Manager) Unlock(passphrase string) (Status, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.unlock(passphrase)
}
func (v *Manager) Disable(passphrase string) (Status, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, err := v.unlock(passphrase); err != nil {
		return Status{}, err
	}
	return v.removeUnlocked()
}

// RemoveUnlocked is used after the caller has verified the passphrase and
// migrated credentials under its own transition lock.
func (v *Manager) RemoveUnlocked() (Status, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.removeUnlocked()
}
func (v *Manager) removeUnlocked() (Status, error) {
	if v.profile == nil {
		return Status{}, provider.ErrLocked
	}
	if err := v.kv.Delete(Key); err != nil {
		return Status{}, err
	}
	v.reset()
	return v.status()
}
func (v *Manager) RequireUnlocked() error {
	st, err := v.Status()
	if err != nil {
		return err
	}
	if !st.Unlocked {
		return fmt.Errorf("vault is locked: %w", provider.ErrLocked)
	}
	return nil
}
func (v *Manager) key(salt []byte) ([]byte, error) {
	if v.profile == nil {
		return nil, provider.ErrLocked
	}
	k := string(salt)
	if key, ok := v.cache[k]; ok {
		return key, nil
	}
	key, err := Derive(v.passphrase, salt, Iterations)
	if err == nil {
		v.cache[k] = key
	}
	return key, err
}
func (v *Manager) Seal(data []byte) ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.profile == nil {
		return nil, provider.ErrLocked
	}
	salt, err := random(16)
	if err != nil {
		return nil, err
	}
	key, err := v.key(salt)
	if err != nil {
		return nil, err
	}
	return seal(key, salt, data)
}
func (v *Manager) Open(data []byte) ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.profile == nil {
		return nil, provider.ErrLocked
	}
	e, err := parse(data)
	if err != nil {
		return nil, err
	}
	key, err := v.key(e.KDF.Salt)
	if err != nil {
		return nil, err
	}
	return open(key, e)
}

// SealWithPassphrase encrypts data with a fresh random salt derived from
// passphrase, using the same portable envelope as Manager.Seal. It is intended
// for callers such as the CLI that don't keep an unlocked profile.
func SealWithPassphrase(passphrase string, data []byte) ([]byte, error) {
	salt, err := random(16)
	if err != nil {
		return nil, err
	}
	key, err := Derive(passphrase, salt, Iterations)
	if err != nil {
		return nil, err
	}
	return seal(key, salt, data)
}

// OpenWithPassphrase decrypts an envelope produced by SealWithPassphrase or
// Manager.Seal using passphrase.
func OpenWithPassphrase(passphrase string, data []byte) ([]byte, error) {
	e, err := parse(data)
	if err != nil {
		return nil, err
	}
	key, err := Derive(passphrase, e.KDF.Salt, e.KDF.Iterations)
	if err != nil {
		return nil, err
	}
	return open(key, e)
}
func (v *Manager) SealToken(token string) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.profile == nil {
		return "", provider.ErrLocked
	}
	b, err := seal(v.profile, v.salt, []byte(token))
	return string(b), err
}
func (v *Manager) OpenToken(token string) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.profile == nil {
		return "", provider.ErrLocked
	}
	e, err := parse([]byte(token))
	if err != nil {
		return "", err
	}
	if string(e.KDF.Salt) != string(v.salt) {
		return "", fmt.Errorf("invalid token salt: %w", provider.ErrInvalidInput)
	}
	b, err := open(v.profile, e)
	return string(b), err
}
