package workspace

import "github.com/yuseferi/drawvault/internal/vault"

func (w *Workspace) VaultStatus() (vault.Status, error) { return w.Accounts.Vault.Status() }
func (w *Workspace) EnableVault(passphrase string) (vault.Status, error) {
	w.vaultMu.Lock()
	defer w.vaultMu.Unlock()
	return w.Accounts.EnableVault(passphrase)
}
func (w *Workspace) UnlockVault(passphrase string) (vault.Status, error) {
	w.vaultMu.Lock()
	defer w.vaultMu.Unlock()
	return w.Accounts.UnlockVault(passphrase)
}
func (w *Workspace) LockVault() (vault.Status, error) {
	w.vaultMu.Lock()
	defer w.vaultMu.Unlock()
	return w.Accounts.LockVault()
}
func (w *Workspace) DisableVault(passphrase string) (vault.Status, error) {
	w.vaultMu.Lock()
	defer w.vaultMu.Unlock()
	items, err := w.Sessions.List()
	if err != nil {
		return vault.Status{}, err
	}
	for _, s := range items {
		if s.Location.Encrypted {
			return vault.Status{}, invalid("move encrypted sessions before disabling the vault")
		}
	}
	return w.Accounts.DisableVault(passphrase)
}
