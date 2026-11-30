package mcpserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type FileInfo struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
}
type File struct {
	Data          []byte
	Revision, URL string
}
type Revision struct {
	SHA     string `json:"sha"`
	Message string `json:"message"`
	Date    string `json:"date"`
	Author  string `json:"author"`
}
type Backend interface {
	List(context.Context, string) ([]FileInfo, error)
	Read(context.Context, string) (File, error)
	Write(context.Context, string, []byte, string, string, bool) (File, error)
	History(context.Context, string, int) ([]Revision, error)
	ReadRevision(context.Context, string, string) ([]byte, error)
}

func validPath(p string, folder bool) error {
	if p == "" && folder {
		return nil
	}
	if p == "" || strings.ContainsAny(p, "\\\x00") || strings.HasPrefix(p, "/") {
		return errors.New("invalid relative path")
	}
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." {
			return errors.New("invalid relative path")
		}
	}
	if !folder && !strings.HasSuffix(p, ".excalidraw") {
		return errors.New("path must end in .excalidraw")
	}
	return nil
}

type LocalBackend struct {
	root *os.Root
	mu   sync.Mutex
}

func NewLocalBackend(dir string) (*LocalBackend, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return &LocalBackend{root: r}, nil
}
func (b *LocalBackend) Close() error { return b.root.Close() }
func digest(data []byte) string      { h := sha256.Sum256(data); return hex.EncodeToString(h[:]) }
func (b *LocalBackend) List(ctx context.Context, folder string) ([]FileInfo, error) {
	if err := validPath(folder, true); err != nil {
		return nil, err
	}
	start := folder
	if start == "" {
		start = "."
	}
	rows := []FileInfo{}
	err := fs.WalkDir(b.root.FS(), start, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) && p == start {
				return nil
			}
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if !d.IsDir() && strings.HasSuffix(p, ".excalidraw") {
			info, err := d.Info()
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return nil
			}
			rows = append(rows, FileInfo{d.Name(), p, info.Size(), info.ModTime().UTC().Format(time.RFC3339)})
		}
		return nil
	})
	sort.Slice(rows, func(i, j int) bool { return rows[i].Path < rows[j].Path })
	return rows, err
}
func (b *LocalBackend) Read(_ context.Context, p string) (File, error) {
	if err := validPath(p, false); err != nil {
		return File{}, err
	}
	st, err := b.root.Lstat(p)
	if err != nil {
		return File{}, err
	}
	if !st.Mode().IsRegular() {
		return File{}, errors.New("not a regular drawing")
	}
	data, err := b.root.ReadFile(p)
	if err != nil {
		return File{}, err
	}
	return File{Data: data, Revision: digest(data)}, nil
}
func (b *LocalBackend) Write(ctx context.Context, p string, data []byte, base, verb string, overwrite bool) (File, error) {
	if err := validPath(p, false); err != nil {
		return File{}, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	old, err := b.Read(ctx, p)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return File{}, err
	}
	if err == nil && !overwrite {
		return File{}, os.ErrExist
	}
	if err == nil && old.Revision != base || errors.Is(err, os.ErrNotExist) && base != "" {
		return File{}, errors.New("conflict: drawing changed since it was read")
	}
	if err := b.root.MkdirAll(path.Dir(p), 0755); err != nil {
		return File{}, err
	}
	// Exclusive temporary file plus rename avoids partially-written drawings.
	var temp string
	var f *os.File
	for range 10 {
		temp = path.Join(path.Dir(p), fmt.Sprintf(".drawvault-%d-%d.tmp", os.Getpid(), time.Now().UnixNano()))
		f, err = b.root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if !errors.Is(err, os.ErrExist) {
			break
		}
	}
	if err != nil {
		return File{}, err
	}
	defer b.root.Remove(temp)
	if err = f.Chmod(0644); err == nil {
		_, err = f.Write(data)
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return File{}, err
	}
	if err = b.root.Rename(temp, p); err != nil {
		return File{}, err
	}
	return File{Data: data, Revision: digest(data)}, nil
}
func (b *LocalBackend) git(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = b.root.Name()
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git history unavailable: %w", err)
	}
	return out, nil
}
func (b *LocalBackend) History(ctx context.Context, p string, limit int) ([]Revision, error) {
	if err := validPath(p, false); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	// A literal pathspec prevents wildcard interpretation.
	out, err := b.git(ctx, "log", fmt.Sprintf("-%d", limit), "--format=%H%x00%aI%x00%an%x00%s%x00", "--", ":(literal)"+filepath.FromSlash(p))
	if err != nil {
		return nil, err
	}
	parts := strings.Split(string(out), "\x00")
	rows := []Revision{}
	for i := 0; i+3 < len(parts); i += 4 {
		rows = append(rows, Revision{strings.TrimSpace(parts[i]), parts[i+3], parts[i+1], parts[i+2]})
	}
	return rows, nil
}
func (b *LocalBackend) ReadRevision(ctx context.Context, p, rev string) ([]byte, error) {
	if err := validPath(p, false); err != nil {
		return nil, err
	}
	if len(rev) < 4 || len(rev) > 64 || strings.Trim(rev, "0123456789abcdefABCDEF") != "" {
		return nil, errors.New("revision must be a commit SHA")
	}
	root, err := b.git(ctx, "rev-parse", "--show-prefix")
	if err != nil {
		return nil, err
	}
	return b.git(ctx, "show", rev+":"+strings.TrimSpace(string(root))+p)
}
