package accounts

import (
	"github.com/yuseferi/drawvault/internal/provider"
	"github.com/yuseferi/drawvault/internal/vault"
)

// EnableVault converts all existing GitHub tokens before returning success.
func (s *Store) EnableVault(passphrase string) (vault.Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil {
		return vault.Status{}, err
	}
	st, err := s.Vault.Enable(passphrase)
	if err != nil {
		return st, err
	}
	for i := range r {
		if r[i].Provider == "github" && r[i].Token != "" {
			r[i].Token, err = s.Vault.SealToken(r[i].Token)
			if err != nil {
				_, _ = s.Vault.RemoveUnlocked()
				return vault.Status{}, err
			}
		}
	}
	if err = s.write(r); err != nil {
		_, _ = s.Vault.RemoveUnlocked()
		return vault.Status{}, err
	}
	return st, nil
}

// DisableVault verifies the passphrase and restores plaintext tokens.
func (s *Store) DisableVault(passphrase string) (vault.Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.Vault.Unlock(passphrase); err != nil {
		return vault.Status{}, err
	}
	r, err := s.read()
	if err != nil {
		return vault.Status{}, err
	}
	old := append([]record(nil), r...)
	for i := range r {
		if r[i].Provider == "github" && r[i].Token != "" {
			r[i].Token, err = s.Vault.OpenToken(r[i].Token)
			if err != nil {
				return vault.Status{}, err
			}
		}
	}
	if err = s.write(r); err != nil {
		return vault.Status{}, err
	}
	st, err := s.Vault.RemoveUnlocked()
	if err != nil {
		if rollback := s.write(old); rollback != nil {
			return st, rollback
		}
		return st, err
	}
	return st, nil
}

func (s *Store) LockVault() (vault.Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Vault.Lock()
}
func (s *Store) UnlockVault(passphrase string) (vault.Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.Vault.Unlock(passphrase)
	if err != nil {
		return st, err
	}
	// Finish an enable or disable that was interrupted (tab closed, storage error) after the
	// verifier and the account records got out of step.
	return st, s.resealPlainTokens()
}
func (s *Store) requireBackupUnlocked() error {
	st, err := s.Vault.Status()
	if err != nil {
		return err
	}
	if st.Enabled && !st.Unlocked {
		return provider.ErrLocked
	}
	return nil
}
