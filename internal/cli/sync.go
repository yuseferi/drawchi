package cli

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/yuseferi/drawchi/internal/provider"
	"github.com/yuseferi/drawchi/internal/vault"
)

type state struct {
	Provider string            `json:"provider,omitempty"`
	Owner    string            `json:"owner"`
	Repo     string            `json:"repo"`
	Branch   string            `json:"branch"`
	Dir      string            `json:"dir"`
	FolderID string            `json:"folderId,omitempty"`
	Files    map[string]string `json:"files"`
	Local    map[string]string `json:"local,omitempty"`
	Names    map[string]string `json:"names,omitempty"`
}

// State is the CLI's on-disk sync state, shared with the MCP backend.
type State = state

func LoadState(root string, loc provider.Location) (State, error) { return loadState(root, loc) }
func SaveState(root string, s State) error                        { return saveState(root, s) }

func loadState(root string, loc provider.Location) (state, error) {
	providerName := loc.Provider
	if providerName == "" {
		providerName = "github"
	}
	s := state{Provider: providerName, Owner: loc.Owner, Repo: loc.Repo, Branch: loc.Branch, Dir: loc.Path, FolderID: loc.FolderID, Files: map[string]string{}, Local: map[string]string{}, Names: map[string]string{}}
	dir := filepath.Join(root, ".drawchi")
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		// Read the old state only when the new state directory doesn't exist.
		dir = filepath.Join(root, ".drawvault")
	} else if err != nil {
		return s, err
	}
	b, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	var loaded state
	if err = json.Unmarshal(b, &loaded); err != nil {
		return s, fmt.Errorf("read state: %w", err)
	}
	if loaded.Provider == "" {
		loaded.Provider = "github" // state written before providers existed
	}
	if loaded.Provider != s.Provider {
		return s, errors.New("local state belongs to a different storage provider")
	}
	if s.Provider == "github" {
		if !strings.EqualFold(loaded.Owner, s.Owner) || !strings.EqualFold(loaded.Repo, s.Repo) || loaded.Branch != s.Branch || loaded.Dir != s.Dir {
			return s, errors.New("local state belongs to a different repository, branch or folder")
		}
	} else if loaded.FolderID != s.FolderID {
		return s, errors.New("local state belongs to a different Drive folder")
	}
	if loaded.Files == nil {
		return s, errors.New("invalid state: missing files map")
	}
	if loaded.Local == nil {
		loaded.Local = map[string]string{}
	}
	if loaded.Names == nil {
		loaded.Names = map[string]string{}
	}
	for name, sha := range loaded.Files {
		if !validStatePath(name) || sha == "" {
			return s, errors.New("invalid state file entry")
		}
	}
	for name, hash := range loaded.Local {
		if !validStatePath(name) || hash == "" {
			return s, errors.New("invalid state file entry")
		}
	}
	for local, remote := range loaded.Names {
		if !validStatePath(local) || !validRemoteStatePath(remote) {
			return s, errors.New("invalid state file entry")
		}
	}
	return loaded, nil
}

func validRemoteStatePath(name string) bool {
	if name == "" || strings.ContainsAny(name, "\\\x00") || strings.HasPrefix(name, "/") {
		return false
	}
	for _, p := range strings.Split(name, "/") {
		if p == "" || p == "." || p == ".." {
			return false
		}
	}
	return strings.HasSuffix(name, ".excalidraw") || strings.HasSuffix(name, ".excalidraw.enc")
}

// localNameForRemote maps a remote drawing name to the plaintext local name.
func localNameForRemote(name string) (string, bool) {
	if strings.HasSuffix(name, ".excalidraw.enc") {
		return strings.TrimSuffix(name, ".enc"), true
	}
	return name, false
}

func validStatePath(name string) bool {
	if name == "" || strings.ContainsAny(name, "\\\x00") || strings.HasPrefix(name, "/") || !strings.HasSuffix(name, ".excalidraw") {
		return false
	}
	for _, p := range strings.Split(name, "/") {
		if p == "" || p == "." || p == ".." {
			return false
		}
	}
	return true
}

func saveState(root string, s state) error {
	dir := filepath.Join(root, ".drawchi")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(dir, "state.json", append(b, '\n'), 0600)
}

func atomicWrite(dir, name string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	// Don't replace symlinks or non-regular files, even with --force.
	if st, err := os.Lstat(filepath.Join(dir, name)); err == nil {
		if !st.Mode().IsRegular() {
			return fmt.Errorf("refusing to replace non-regular file %s", name)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	f, err := os.CreateTemp(dir, ".drawchi-tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err = f.Chmod(mode); err == nil {
		_, err = f.Write(data)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, name))
}

func writeLocal(root, name string, data []byte) error { return atomicWrite(root, name, data, 0644) }

func blobSHA(data []byte) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(data))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

// localHash identifies local content for change detection. GitHub revisions are
// Git blob SHAs, so the same function works on both sides. Drive revisions are
// opaque version numbers, so Drive uses a plain content hash.
func localHash(providerName string, data []byte) string {
	if providerName == "gdrive" {
		sum := sha256.Sum256(data)
		return hex.EncodeToString(sum[:])
	}
	return blobSHA(data)
}

func localData(root, name string) ([]byte, bool, error) {
	r, err := os.OpenRoot(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer r.Close()
	st, err := r.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !st.Mode().IsRegular() {
		return nil, false, fmt.Errorf("refusing non-regular file %s", name)
	}
	b, err := r.ReadFile(name)
	return b, err == nil, err
}

func remoteEntries(ctx context.Context, a *app, cred provider.Credentials, loc provider.Location) (map[string]provider.Entry, error) {
	entries, err := a.client.List(ctx, cred, loc)
	if err != nil {
		return nil, err
	}
	out := make(map[string]provider.Entry, len(entries))
	for _, e := range entries {
		if _, err := remoteFileName(e.Name); err != nil {
			return nil, err
		}
		if e.Location.Rev == "" {
			return nil, fmt.Errorf("remote file %s has no sha", e.Name)
		}
		if _, ok := out[e.Name]; ok {
			return nil, fmt.Errorf("duplicate remote file %s", e.Name)
		}
		out[e.Name] = e
	}
	return out, nil
}

func localNames(root string) ([]string, error) {
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".excalidraw") {
			if _, err := fileName(e.Name()); err != nil {
				return nil, err
			}
			names = append(names, e.Name())
		}
	}
	return names, nil
}

type statusRow struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	LocalSHA  string `json:"localSha,omitempty"`
	RemoteSHA string `json:"remoteSha,omitempty"`
	SyncedSHA string `json:"syncedSha,omitempty"`
}

func (a *app) status(ctx context.Context, cred provider.Credentials, loc provider.Location, root string, asJSON bool) (int, error) {
	s, err := loadState(root, loc)
	if err != nil {
		return 1, err
	}
	remote, err := remoteEntries(ctx, a, cred, loc)
	if err != nil {
		return 1, err
	}
	names, err := localNames(root)
	if err != nil {
		return 1, err
	}
	remoteByLocal := map[string]string{}
	for remoteName := range remote {
		localName, _ := localNameForRemote(remoteName)
		if other, exists := remoteByLocal[localName]; exists {
			return 1, fmt.Errorf("remote files %s and %s both map to %s", other, remoteName, localName)
		}
		remoteByLocal[localName] = remoteName
	}
	all := map[string]bool{}
	for _, n := range names {
		all[n] = true
	}
	for n := range remoteByLocal {
		all[n] = true
	}
	for n := range s.Files {
		// CLI sync is flat; nested entries belong to the MCP backend.
		if _, err := fileName(n); err == nil {
			all[n] = true
		}
	}
	names = names[:0]
	for n := range all {
		names = append(names, n)
	}
	sort.Strings(names)
	rows := make([]statusRow, 0, len(names))
	for _, n := range names {
		data, exists, err := localData(root, n)
		if err != nil {
			return 1, err
		}
		local := ""
		if exists {
			local = localHash(s.Provider, data)
		}
		remoteName := n
		if mapped := remoteByLocal[n]; mapped != "" {
			remoteName = mapped
		}
		if mapped := s.Names[n]; mapped != "" {
			remoteName = mapped
		}
		base, rem := s.Files[n], remote[remoteName].Location.Rev
		baseLocal := s.Local[n]
		if baseLocal == "" && s.Provider != "gdrive" {
			baseLocal = base // state written before local hashes were tracked
		}
		stateName := "in sync"
		localChanged, remoteChanged := local != baseLocal, rem != base
		switch {
		case s.Provider != "gdrive" && remoteName == n && local == rem && local != "":
			stateName = "in sync"
		case !localChanged && !remoteChanged:
			stateName = "in sync"
		case localChanged && remoteChanged:
			stateName = "conflict"
		case localChanged:
			stateName = "local modified"
		case remoteChanged:
			stateName = "remote changed"
		}
		rows = append(rows, statusRow{n, stateName, local, rem, base})
	}
	if asJSON {
		return 0, outputJSON(a.out, rows)
	}
	for _, r := range rows {
		fmt.Fprintf(a.out, "%s\t%s\n", r.Status, r.Name)
	}
	return 0, nil
}

func (a *app) pull(ctx context.Context, cred provider.Credentials, loc provider.Location, root string, force bool) (int, error) {
	s, err := loadState(root, loc)
	if err != nil {
		return 1, err
	}
	remote, err := remoteEntries(ctx, a, cred, loc)
	if err != nil {
		return 1, err
	}
	type target struct {
		remoteName string
		localName  string
		encrypted  bool
	}
	targets := make([]target, 0, len(remote))
	seen := map[string]string{}
	for remoteName := range remote {
		localName, encrypted := localNameForRemote(remoteName)
		if other, exists := seen[localName]; exists {
			return 1, fmt.Errorf("remote files %s and %s both map to %s", other, remoteName, localName)
		}
		seen[localName] = remoteName
		targets = append(targets, target{remoteName, localName, encrypted})
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].localName < targets[j].localName })
	baseLocal := func(name string) string {
		if v := s.Local[name]; v != "" {
			return v
		}
		if s.Provider != "gdrive" {
			return s.Files[name] // state written before local hashes were tracked
		}
		return ""
	}
	conflicts := false
	for _, t := range targets {
		data, exists, err := localData(root, t.localName)
		if err != nil {
			return 1, err
		}
		if !exists || force {
			continue
		}
		local := localHash(s.Provider, data)
		if t.encrypted || s.Provider == "gdrive" {
			if local != baseLocal(t.localName) {
				fmt.Fprintf(a.err, "conflict: locally modified %s\n", t.localName)
				conflicts = true
			}
		} else if local != baseLocal(t.localName) && local != remote[t.remoteName].Location.Rev {
			fmt.Fprintf(a.err, "conflict: locally modified %s\n", t.localName)
			conflicts = true
		}
	}
	if conflicts {
		return 3, nil
	}
	type pulledFile struct {
		localName  string
		remoteName string
		data       []byte
		rev        string
		local      string
	}
	batch := make([]pulledFile, 0, len(targets))
	for _, t := range targets {
		entry := remote[t.remoteName]
		if t.encrypted && a.passphrase == "" {
			return 1, fmt.Errorf("%s is encrypted; use --passphrase or DRAWCHI_PASSPHRASE", t.remoteName)
		}
		f, err := a.client.Read(ctx, cred, entry.Location)
		if err != nil {
			return 1, err
		}
		plain := f.Data
		if t.encrypted {
			plain, err = vault.OpenWithPassphrase(a.passphrase, f.Data)
			if err != nil {
				return 1, fmt.Errorf("%s: %w", t.remoteName, err)
			}
		}
		// If the remote changed after preflight, re-check before replacing local data.
		data, exists, err := localData(root, t.localName)
		if err != nil {
			return 1, err
		}
		local := ""
		if exists {
			local = localHash(s.Provider, data)
		}
		remoteHash := localHash(s.Provider, plain)
		if exists && !force && local != baseLocal(t.localName) && local != remoteHash {
			fmt.Fprintf(a.err, "conflict: locally modified %s\n", t.localName)
			return 3, nil
		}
		if f.Location.Rev == "" {
			return 1, fmt.Errorf("remote file %s has no revision", t.remoteName)
		}
		if !t.encrypted && s.Provider != "gdrive" && blobSHA(f.Data) != f.Location.Rev {
			return 1, fmt.Errorf("remote content sha mismatch for %s", t.remoteName)
		}
		batch = append(batch, pulledFile{t.localName, t.remoteName, plain, f.Location.Rev, remoteHash})
	}
	// Every read succeeded before anything is written, so a network failure can't
	// leave the directory half-updated.
	for _, item := range batch {
		if err := writeLocal(root, item.localName, item.data); err != nil {
			return 1, err
		}
		s.Files[item.localName] = item.rev
		s.Local[item.localName] = item.local
		if item.remoteName != item.localName {
			s.Names[item.localName] = item.remoteName
		} else {
			delete(s.Names, item.localName)
		}
		if err := saveState(root, s); err != nil {
			return 1, err
		}
		fmt.Fprintf(a.out, "pulled %s\n", item.localName)
	}
	return 0, nil
}

func (a *app) push(ctx context.Context, cred provider.Credentials, loc provider.Location, root string, args []string, force bool) (int, error) {
	s, err := loadState(root, loc)
	if err != nil {
		return 1, err
	}
	names := []string{}
	if len(args) == 0 {
		names, err = localNames(root)
		if err != nil {
			return 1, err
		}
	} else {
		for _, arg := range args {
			n, err := localArg(arg)
			if err != nil {
				return 2, err
			}
			names = append(names, n)
		}
	}
	sort.Strings(names)
	dataByName := map[string][]byte{}
	for _, n := range names {
		data, exists, err := localData(root, n)
		if err != nil {
			return 1, err
		}
		if !exists {
			return 1, fmt.Errorf("local file not found: %s", n)
		}
		var scene struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(data, &scene); err != nil {
			return 1, fmt.Errorf("%s: invalid scene JSON: %w", n, err)
		}
		if scene.Type != "excalidraw" {
			return 1, fmt.Errorf("%s: scene type must be excalidraw", n)
		}
		dataByName[n] = data
	}
	remote, err := remoteEntries(ctx, a, cred, loc)
	if err != nil {
		return 1, err
	}
	baseLocal := func(name string) string {
		if v := s.Local[name]; v != "" {
			return v
		}
		if s.Provider != "gdrive" {
			return s.Files[name] // state written before local hashes were tracked
		}
		return ""
	}
	remoteName := func(local string) string {
		if a.encrypt {
			return local + ".enc"
		}
		if name := s.Names[local]; name != "" {
			return name
		}
		return local
	}
	conflicts := false
	for n, data := range dataByName {
		rn := remoteName(n)
		base, rem := s.Files[n], remote[rn].Location.Rev
		local := localHash(s.Provider, data)
		encrypted := strings.HasSuffix(rn, ".excalidraw.enc")
		if !encrypted && s.Provider != "gdrive" && local == rem && rem != "" {
			continue
		}
		if local == baseLocal(n) {
			continue
		}
		if !force && rem != base {
			fmt.Fprintf(a.err, "conflict: remote changed %s\n", n)
			conflicts = true
		}
	}
	if conflicts {
		return 3, nil
	}
	for _, n := range names {
		data := dataByName[n]
		if data == nil {
			continue
		}
		delete(dataByName, n)
		rn := remoteName(n)
		encrypted := strings.HasSuffix(rn, ".excalidraw.enc")
		base, rem := s.Files[n], remote[rn].Location.Rev
		local := localHash(s.Provider, data)
		if !encrypted && s.Provider != "gdrive" && local == rem && rem != "" {
			if base != rem {
				s.Files[n] = rem
				if err := saveState(root, s); err != nil {
					return 1, err
				}
			}
			continue
		}
		if local == baseLocal(n) && (!force || rem == base) {
			continue
		}
		payload := data
		if encrypted {
			if a.passphrase == "" {
				return 1, fmt.Errorf("%s is encrypted; use --passphrase or DRAWCHI_PASSPHRASE", rn)
			}
			if utf8.RuneCountInString(a.passphrase) < 10 {
				return 1, fmt.Errorf("passphrase must have at least 10 characters")
			}
			payload, err = vault.SealWithPassphrase(a.passphrase, data)
			if err != nil {
				return 1, err
			}
		}
		target := newRemoteLocation(loc, rn)
		if entry, ok := remote[rn]; ok {
			target = entry.Location
		}
		result, err := a.client.Write(ctx, cred, target, payload, base, force, "chore(diagram): update "+rn+" via drawchi CLI")
		if err != nil {
			var conflict *provider.ConflictError
			if errors.As(err, &conflict) {
				return 3, fmt.Errorf("conflict: %s: %w", n, err)
			}
			return 1, err
		}
		s.Files[n] = result.Location.Rev
		s.Local[n] = local
		if rn != n {
			s.Names[n] = rn
		} else {
			delete(s.Names, n)
		}
		if err := saveState(root, s); err != nil {
			return 1, err
		}
		fmt.Fprintf(a.out, "pushed %s\n", n)
	}
	return 0, nil
}
