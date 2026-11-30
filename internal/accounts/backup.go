package accounts

import (
	"strings"
	"time"
)

type BackupAccount struct {
	ID          string `json:"id"`
	Provider    string `json:"provider"`
	Login       string `json:"login"`
	DisplayName string `json:"displayName"`
	Token       string `json:"token"`
}

// ExportBackup never exports Drive's in-memory credentials or the verifier.
// When enabled, the vault must be unlocked; GitHub tokens are exported in plaintext.
func (s *Store) ExportBackup() ([]BackupAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireBackupUnlocked(); err != nil {
		return nil, err
	}
	r, err := s.read()
	if err != nil {
		return nil, err
	}
	out := make([]BackupAccount, 0, len(r))
	for _, v := range r {
		token := ""
		if v.Provider == "github" {
			token, err = s.tokenPlain(v.Token)
			if err != nil {
				return nil, err
			}
		}
		out = append(out, BackupAccount{v.ID, v.Provider, v.Login, v.DisplayName, token})
	}
	return out, nil
}

// The backup timestamp is the best available token age: the wire format has no
// per-account token timestamp. Existing newer credentials are preserved.
func (s *Store) ImportBackup(input []BackupAccount, createdAt string) (int, map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil {
		return 0, nil, err
	}
	backupTime, _ := time.Parse(time.RFC3339Nano, createdAt)
	aliases := map[string]string{}
	count := 0
	for _, v := range input {
		if v.Provider != "github" || strings.TrimSpace(v.Login) == "" || v.ID == "" {
			continue
		}
		v.Token, err = s.tokenStored(v.Token)
		if err != nil {
			return 0, nil, err
		}
		i := -1
		collision := false
		for j := range r {
			if r[j].Provider == "github" && strings.EqualFold(r[j].Login, v.Login) {
				i = j
			}
			if r[j].ID == v.ID && (r[j].Provider != "github" || !strings.EqualFold(r[j].Login, v.Login)) {
				collision = true
			}
		}
		if i < 0 {
			if collision {
				continue
			}
			r = append(r, record{Account: Account{ID: v.ID, Provider: "github", Login: v.Login, DisplayName: v.DisplayName, CreatedAt: createdAt}, Token: v.Token, TokenUpdatedAt: createdAt})
		} else {
			aliases[v.ID] = r[i].ID
			stamp := r[i].TokenUpdatedAt
			if stamp == "" {
				stamp = r[i].CreatedAt
			}
			localTime, _ := time.Parse(time.RFC3339Nano, stamp)
			if v.Token != "" && (r[i].Token == "" || (!backupTime.IsZero() && backupTime.After(localTime))) {
				r[i].Token = v.Token
				r[i].TokenUpdatedAt = createdAt
				delete(s.invalid, r[i].ID)
			}
		}
		count++
	}
	if err = s.write(r); err != nil {
		return 0, nil, err
	}
	return count, aliases, nil
}

// IDs returns persisted accounts without resolving identities over the network.
func (s *Store) IDs() (map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(r))
	for _, v := range r {
		out[v.ID] = v.Provider
	}
	return out, nil
}
