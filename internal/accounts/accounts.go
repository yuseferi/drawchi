// Package accounts manages persistent identities and ephemeral Drive credentials.
package accounts

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/yuseferi/drawvault/internal/provider"
	"github.com/yuseferi/drawvault/internal/session"
	"github.com/yuseferi/drawvault/internal/vault"
)

// Legacy prefix retained for compatibility with existing localStorage data.
const Key = "goexcali_accounts"

type Account struct {
	ID          string `json:"id"`
	Provider    string `json:"provider"`
	Login       string `json:"login"`
	DisplayName string `json:"displayName"`
	AvatarURL   string `json:"avatarUrl"`
	CreatedAt   string `json:"createdAt"`
	Status      string `json:"status"`
}
type record struct {
	Account
	Token           string `json:"token,omitempty"`
	NeedsResolution bool   `json:"needsResolution,omitempty"`
	TokenUpdatedAt  string `json:"tokenUpdatedAt,omitempty"`
}
type googleToken struct {
	token   string
	expires time.Time
}
type GithubUser interface {
	User(context.Context, string) (string, string, string, error)
}
type GoogleUser interface {
	About(context.Context, string) (string, string, string, error)
}
type Store struct {
	mu      sync.Mutex
	kv      session.KV
	github  GithubUser
	google  GoogleUser
	tokens  map[string]googleToken
	invalid map[string]bool
	aliases map[string]string
	repoint func(string, string) error
	Vault   *vault.Manager
}

func New(kv session.KV, gh GithubUser, google GoogleUser) *Store {
	return &Store{kv: kv, github: gh, google: google, tokens: map[string]googleToken{}, invalid: map[string]bool{}, aliases: map[string]string{}, Vault: vault.New(kv)}
}

func (s *Store) tokenPlain(token string) (string, error) {
	st, err := s.Vault.Status()
	if err != nil {
		return "", err
	}
	if !st.Enabled || token == "" {
		return token, nil
	}
	if !isSealed(token) {
		// Left in plain text by an interrupted enable/disable; resealed on the next unlock.
		return token, nil
	}
	return s.Vault.OpenToken(token)
}

// isSealed reports whether a stored token is a vault envelope rather than a raw token.
// GitHub tokens never start with "{".
func isSealed(token string) bool { return strings.HasPrefix(strings.TrimSpace(token), "{") }

// resealPlainTokens encrypts any GitHub token still stored in plain text while the vault is
// enabled (after an interrupted enable or disable). Call with s.mu held and the vault unlocked.
func (s *Store) resealPlainTokens() error {
	r, err := s.read()
	if err != nil {
		return err
	}
	changed := false
	for i := range r {
		if r[i].Provider == "github" && r[i].Token != "" && !isSealed(r[i].Token) {
			if r[i].Token, err = s.Vault.SealToken(r[i].Token); err != nil {
				return err
			}
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return s.write(r)
}
func (s *Store) tokenStored(token string) (string, error) {
	st, err := s.Vault.Status()
	if err != nil {
		return "", err
	}
	if !st.Enabled || token == "" {
		return token, nil
	}
	return s.Vault.SealToken(token)
}

// SetRepoint installs the workspace callback used to persist reference changes before a merge.
func (s *Store) SetRepoint(fn func(string, string) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.repoint = fn
}
func (s *Store) read() ([]record, error) {
	raw, e := s.kv.Get(Key)
	if e != nil {
		return nil, e
	}
	r := []record{}
	if raw != "" {
		if e = json.Unmarshal([]byte(raw), &r); e != nil {
			return nil, e
		}
	}
	if r == nil {
		r = []record{}
	}
	return r, nil
}
func (s *Store) write(r []record) error { // status is derived, never persisted
	type stored struct {
		ID              string `json:"id"`
		Provider        string `json:"provider"`
		Login           string `json:"login"`
		DisplayName     string `json:"displayName"`
		AvatarURL       string `json:"avatarUrl"`
		CreatedAt       string `json:"createdAt"`
		Token           string `json:"token,omitempty"`
		NeedsResolution bool   `json:"needsResolution,omitempty"`
		TokenUpdatedAt  string `json:"tokenUpdatedAt,omitempty"`
	}
	values := make([]stored, 0, len(r))
	for _, v := range r {
		token := ""
		if v.Provider == "github" {
			token = v.Token
		}
		values = append(values, stored{v.ID, v.Provider, v.Login, v.DisplayName, v.AvatarURL, v.CreatedAt, token, v.NeedsResolution, v.TokenUpdatedAt})
	}
	b, e := json.Marshal(values)
	if e != nil {
		return e
	}
	return s.kv.Set(Key, string(b))
}
func (s *Store) status(r record) Account {
	a := r.Account
	if a.Provider == "github" && r.NeedsResolution && strings.TrimSpace(a.Login) == "" {
		a.DisplayName = "GitHub (from previous settings)"
	}
	if a.Provider == "gdrive" {
		t, ok := s.tokens[a.ID]
		if !ok || t.token == "" || !time.Now().Before(t.expires) {
			a.Status = "needs_auth"
		} else {
			a.Status = "ok"
		}
	} else if st, _ := s.Vault.Status(); st.Enabled && !st.Unlocked {
		a.Status = "locked"
	} else if s.invalid[a.ID] || r.Token == "" {
		a.Status = "invalid"
	} else {
		a.Status = "ok"
	}
	return a
}

// authError presents an actionable message while retaining the provider error code.
type authError string

func (e authError) Error() string { return string(e) }
func (e authError) Unwrap() error { return provider.ErrAuthRequired }

func accountAuthError(r record) error {
	switch r.Provider {
	case "github":
		login := r.Login
		if strings.TrimSpace(login) == "" {
			login = "from your old settings"
		}
		return authError(fmt.Sprintf("GitHub account %s needs a new token. Reconnect it in Storage settings.", login))
	case "gdrive":
		if strings.TrimSpace(r.Login) == "" {
			return authError("Sign in to Google Drive again to continue.")
		}
		return authError(fmt.Sprintf("Sign in to Google Drive (%s) again to continue.", r.Login))
	default:
		return missingAccountError()
	}
}

func missingAccountError() error {
	return authError("This drawing's storage account is no longer connected. Choose a new location or reconnect the account.")
}
func (s *Store) List(ctx context.Context) ([]Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.resolveAll(ctx); e != nil {
		return nil, e
	}
	r, e := s.read()
	if e != nil {
		return nil, e
	}
	a := make([]Account, 0, len(r))
	for _, v := range r {
		a = append(a, s.status(v))
	}
	return a, nil
}
func id() (string, error) {
	b := make([]byte, 16)
	if _, e := rand.Read(b); e != nil {
		return "", e
	}
	return hex.EncodeToString(b), nil
}
func (s *Store) upsert(kind, login, name, avatar, token string, expiry time.Time) (Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.upsertLocked(kind, login, name, avatar, token, expiry)
}

func (s *Store) upsertLocked(kind, login, name, avatar, token string, expiry time.Time) (Account, error) {
	r, e := s.read()
	if e != nil {
		return Account{}, e
	}
	i := -1
	for j := range r {
		if r[j].Provider == kind && strings.EqualFold(r[j].Login, login) {
			i = j
			break
		}
	}
	if i < 0 {
		v, e := id()
		if e != nil {
			return Account{}, e
		}
		r = append(r, record{Account: Account{ID: v, Provider: kind, Login: login, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano)}})
		i = len(r) - 1
	}
	r[i].DisplayName, r[i].AvatarURL = name, avatar
	if kind == "github" {
		r[i].Token, e = s.tokenStored(token)
		if e != nil {
			return Account{}, e
		}
		r[i].TokenUpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if e = s.write(r); e != nil {
		return Account{}, e
	}
	delete(s.invalid, r[i].ID)
	if kind == "gdrive" {
		s.tokens[r[i].ID] = googleToken{token, expiry}
	}
	return s.status(r[i]), nil
}
func (s *Store) ConnectGithub(ctx context.Context, token string) (Account, error) {
	if strings.TrimSpace(token) == "" {
		return Account{}, fmt.Errorf("token required: %w", provider.ErrInvalidInput)
	}
	st, err := s.Vault.Status()
	if err != nil {
		return Account{}, err
	}
	if st.Enabled && !st.Unlocked {
		return Account{}, provider.ErrLocked
	}
	if s.github == nil {
		return Account{}, fmt.Errorf("github unavailable: %w", provider.ErrAuthRequired)
	}
	login, name, avatar, e := s.github.User(ctx, token)
	if e != nil {
		return Account{}, e
	}
	if strings.TrimSpace(login) == "" {
		return Account{}, fmt.Errorf("github returned an empty login")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	a, err := s.upsertLocked("github", login, name, avatar, token, time.Time{})
	if err != nil {
		return Account{}, err
	}
	if err = s.mergeUnusableGithub(ctx, a.ID, token); err != nil {
		return Account{}, err
	}
	return a, nil
}

// mergeUnusableGithub is called with s.mu held. It adopts references from migrated credentials that cannot
// identify their original account. Resolvable migrations retain the normal
// identity-based merge path.
func (s *Store) mergeUnusableGithub(ctx context.Context, target, connectedToken string) error {
	r, err := s.read()
	if err != nil {
		return err
	}
	for i := 0; i < len(r); {
		v := r[i]
		if v.ID == target || v.Provider != "github" || !v.NeedsResolution {
			i++
			continue
		}
		unusable := s.invalid[v.ID] || v.Token == ""
		plain, err := s.tokenPlain(v.Token)
		if err != nil {
			return err
		}
		if !unusable && plain != connectedToken {
			// A transient lookup error does not prove that the old token is bad.
			_, _, _, lookupErr := s.github.User(ctx, plain)
			if errors.Is(lookupErr, provider.ErrAuthRequired) {
				s.invalid[v.ID] = true
				unusable = true
			}
		}
		if !unusable {
			i++
			continue
		}
		if s.repoint == nil {
			return fmt.Errorf("cannot merge accounts without reference migration")
		}
		if err = s.repoint(v.ID, target); err != nil {
			return err
		}
		r = append(r[:i], r[i+1:]...)
		if err = s.write(r); err != nil {
			return err
		}
		s.aliases[v.ID] = target
		delete(s.invalid, v.ID)
	}
	return nil
}

// SetGoogleToken connects or refreshes a Google account. If expectedEmail is given (reconnecting
// a known account), a token for a different Google account is rejected before anything is
// stored, so picking the wrong account in Google's popup can't create a second account.
func (s *Store) SetGoogleToken(ctx context.Context, token string, seconds int, expectedEmail ...string) (Account, error) {
	if strings.TrimSpace(token) == "" || seconds <= 0 {
		return Account{}, fmt.Errorf("token and positive expiry required: %w", provider.ErrInvalidInput)
	}
	if s.google == nil {
		return Account{}, fmt.Errorf("google unavailable: %w", provider.ErrAuthRequired)
	}
	email, name, avatar, e := s.google.About(ctx, token)
	if e != nil {
		return Account{}, e
	}
	if len(expectedEmail) > 0 && expectedEmail[0] != "" && !strings.EqualFold(expectedEmail[0], email) {
		return Account{}, fmt.Errorf("you signed in as %s, but this drawing uses %s. Sign in with %s: %w", email, expectedEmail[0], expectedEmail[0], provider.ErrInvalidInput)
	}
	return s.upsert("gdrive", email, name, avatar, token, time.Now().Add(time.Duration(seconds)*time.Second))
}

// ImportGithub preserves old credentials without requiring network access at startup.
func (s *Store) ImportGithub(token string) (Account, error) {
	// A previous migration attempt may already have persisted this credential.
	s.mu.Lock()
	r, err := s.read()
	if err != nil {
		s.mu.Unlock()
		return Account{}, err
	}
	for _, v := range r {
		plain, e := s.tokenPlain(v.Token)
		if e != nil && v.Provider == "github" {
			s.mu.Unlock()
			return Account{}, e
		}
		if v.Provider == "github" && plain == token && v.NeedsResolution {
			a := s.status(v)
			s.mu.Unlock()
			return a, nil
		}
	}
	newID, err := id()
	if err != nil {
		s.mu.Unlock()
		return Account{}, err
	}
	stored, err := s.tokenStored(token)
	if err != nil {
		s.mu.Unlock()
		return Account{}, err
	}
	v := record{Account: Account{ID: newID, Provider: "github", CreatedAt: time.Now().UTC().Format(time.RFC3339Nano)}, Token: stored, NeedsResolution: true}
	r = append(r, v)
	err = s.write(r)
	a := s.status(v)
	s.mu.Unlock()
	if err != nil {
		return Account{}, err
	}
	return a, nil
}
func (s *Store) canonical(id string) string {
	for s.aliases[id] != "" {
		id = s.aliases[id]
	}
	return id
}

// resolveAll keeps rejected accounts visible so users can reconnect them.
func (s *Store) resolveAll(ctx context.Context) error {
	st, err := s.Vault.Status()
	if err != nil {
		return err
	}
	if st.Enabled && !st.Unlocked {
		return nil
	}
	r, err := s.read()
	if err != nil {
		return err
	}
	for _, v := range r {
		if v.NeedsResolution && !s.invalid[v.ID] {
			if err = s.resolve(ctx, v.ID); err != nil && !errors.Is(err, provider.ErrAuthRequired) {
				return err
			}
		}
	}
	return nil
}

// resolve is called with s.mu held to serialize profile lookups and account merges.
func (s *Store) resolve(ctx context.Context, id string) error {
	r, err := s.read()
	if err != nil {
		return err
	}
	i := -1
	for j := range r {
		if r[j].ID == id {
			i = j
			break
		}
	}
	if i < 0 || !r[i].NeedsResolution {
		return nil
	}
	if s.invalid[id] || r[i].Token == "" {
		return accountAuthError(r[i])
	}
	if s.github == nil {
		return accountAuthError(r[i])
	}
	plain, err := s.tokenPlain(r[i].Token)
	if err != nil {
		return err
	}
	login, name, avatar, err := s.github.User(ctx, plain)
	if err != nil {
		if errors.Is(err, provider.ErrAuthRequired) {
			s.invalid[id] = true
			return accountAuthError(r[i])
		}
		return err
	}
	if strings.TrimSpace(login) == "" {
		return fmt.Errorf("github returned an empty login")
	}
	r[i].Login, r[i].DisplayName, r[i].AvatarURL, r[i].NeedsResolution = login, name, avatar, false
	for j := range r {
		if j == i || r[j].Provider != "github" || r[j].NeedsResolution || !strings.EqualFold(r[j].Login, login) {
			continue
		}
		// The migrated token predates any tokens already in the v0.5 store.
		// Explicit token update times override creation time for other records.
		legacyTime := r[i].TokenUpdatedAt
		otherTime := r[j].TokenUpdatedAt
		if otherTime == "" {
			otherTime = r[j].CreatedAt
		}
		if legacyTime != "" && (otherTime == "" || legacyTime > otherTime) {
			r[j].Token, r[j].TokenUpdatedAt = r[i].Token, r[i].TokenUpdatedAt
			delete(s.invalid, r[j].ID)
		}
		r[j].Login, r[j].DisplayName, r[j].AvatarURL = login, name, avatar
		if s.repoint == nil {
			return fmt.Errorf("cannot merge accounts without reference migration")
		}
		if err = s.repoint(r[i].ID, r[j].ID); err != nil {
			return err
		}
		from, to := r[i].ID, r[j].ID
		r = append(r[:i], r[i+1:]...)
		if err = s.write(r); err != nil {
			return err
		}
		s.aliases[from] = to
		delete(s.invalid, from)
		return nil
	}
	return s.write(r)
}

// Credentials resolves migrated GitHub identities before returning a usable token and canonical ID.
func (s *Store) Credentials(ctx context.Context, id, kind string) (provider.Credentials, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id = s.canonical(id)
	r, e := s.read()
	if e != nil {
		return provider.Credentials{}, id, e
	}
	found := false
	for _, v := range r {
		if v.ID == id && v.Provider == kind {
			found = true
			break
		}
	}
	if !found {
		return provider.Credentials{}, id, missingAccountError()
	}
	if kind == "github" {
		st, err := s.Vault.Status()
		if err != nil {
			return provider.Credentials{}, id, err
		}
		if st.Enabled && !st.Unlocked {
			return provider.Credentials{}, id, provider.ErrLocked
		}
		// An already-connected ID can still refer to an identity duplicated by an
		// unresolved migrated account. Resolve those before using its token too.
		if e := s.resolve(ctx, id); e != nil {
			return provider.Credentials{}, id, e
		}
		if e := s.resolveAll(ctx); e != nil {
			return provider.Credentials{}, id, e
		}
		id = s.canonical(id)
	}
	r, e = s.read()
	if e != nil {
		return provider.Credentials{}, id, e
	}
	for _, v := range r {
		if v.ID == id && v.Provider == kind {
			if s.status(v).Status != "ok" {
				return provider.Credentials{}, id, accountAuthError(v)
			}
			if kind == "github" {
				token, err := s.tokenPlain(v.Token)
				return provider.Credentials{Token: token}, id, err
			}
			return provider.Credentials{Token: s.tokens[id].token}, id, nil
		}
	}
	return provider.Credentials{}, id, missingAccountError()
}
func (s *Store) Observe(id, kind string, err error) {
	s.ObserveToken(id, kind, "", err)
}

// ObserveToken records an authorization failure seen while using token. GitHub accounts are
// marked invalid; a Google token is dropped so the account reports needs_auth and the UI can
// offer to reconnect. When token is non-empty, nothing happens if the account has been given
// a different token since the request started.
func (s *Store) ObserveToken(id, kind, token string, err error) {
	if !errors.Is(err, provider.ErrAuthRequired) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id = s.canonical(id)
	switch kind {
	case "github":
		if token != "" {
			r, e := s.read()
			if e != nil {
				return
			}
			for _, v := range r {
				if v.ID == id && v.Provider == "github" {
					if current, e := s.tokenPlain(v.Token); e == nil && current != token {
						return
					}
				}
			}
		}
		s.invalid[id] = true
	case "gdrive":
		if t, ok := s.tokens[id]; ok && (token == "" || t.token == token) {
			delete(s.tokens, id)
		}
	}
}
func (s *Store) Disconnect(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	id = s.canonical(id)
	r, e := s.read()
	if e != nil {
		return e
	}
	for i := range r {
		if r[i].ID == id {
			r = append(r[:i], r[i+1:]...)
			if e = s.write(r); e != nil {
				return e
			}
			delete(s.tokens, id)
			delete(s.invalid, id)
			return nil
		}
	}
	return fmt.Errorf("account not found: %w", provider.ErrNotFound)
}
