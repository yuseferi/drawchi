//go:build js && wasm

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"syscall/js"
	"time"

	"github.com/yuseferi/drawchi/internal/accounts"
	"github.com/yuseferi/drawchi/internal/gdrive"
	"github.com/yuseferi/drawchi/internal/github"
	"github.com/yuseferi/drawchi/internal/httpclient"
	"github.com/yuseferi/drawchi/internal/provider"
	"github.com/yuseferi/drawchi/internal/session"
	"github.com/yuseferi/drawchi/internal/workspace"
)

var version = "dev"

type operation func(context.Context, []js.Value) (any, error)

var callbacks []js.Func

func promise(fn operation, args []js.Value) js.Value {
	executor := js.FuncOf(func(_ js.Value, p []js.Value) any {
		resolve := p[0]
		go func() {
			r := workspace.Result{}
			defer func() {
				if v := recover(); v != nil {
					r = workspace.Result{Error: fmt.Sprint(v)}
				}
				b, e := json.Marshal(r)
				if e != nil {
					// The fallback only contains a string, so it cannot fail; keep a
					// literal last resort so the promise always resolves.
					b, e = json.Marshal(workspace.Result{Error: "could not encode result: " + e.Error()})
					if e != nil {
						b = []byte(`{"ok":false,"data":null,"error":"could not encode result","code":""}`)
					}
				}
				resolve.Invoke(js.Global().Get("JSON").Call("parse", string(b)))
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			data, e := fn(ctx, args)
			r = workspace.ResultFrom(data, e)
		}()
		return nil
	})
	p := js.Global().Get("Promise").New(executor)
	executor.Release()
	return p
}
func arg(a []js.Value, i int) (string, error) {
	if i >= len(a) || a[i].Type() != js.TypeString {
		return "", fmt.Errorf("argument %d must be a string: %w", i+1, provider.ErrInvalidInput)
	}
	return a[i].String(), nil
}
func args(a []js.Value, n int) ([]string, error) {
	s := make([]string, n)
	for i := range s {
		v, e := arg(a, i)
		if e != nil {
			return nil, e
		}
		s[i] = v
	}
	return s, nil
}
func decode(s string, v any) error {
	if e := json.Unmarshal([]byte(s), v); e != nil {
		return fmt.Errorf("invalid JSON: %v: %w", e, provider.ErrInvalidInput)
	}
	return nil
}
func main() {
	kv := session.LocalStorage{}
	m := session.NewManager(kv, session.IndexedDB{})
	gh := github.New("", httpclient.New())
	gd := gdrive.New("", "", httpclient.New())
	a := accounts.New(kv, gh, gd)
	w := workspace.New(kv, m, a, gh, gd)
	migrationErr := w.Migrate()
	api := js.Global().Get("Object").New()
	add := func(name string, fn operation) {
		cb := js.FuncOf(func(_ js.Value, a []js.Value) any {
			return promise(func(ctx context.Context, values []js.Value) (any, error) {
				if migrationErr != nil {
					return nil, migrationErr
				}
				return fn(ctx, values)
			}, a)
		})
		callbacks = append(callbacks, cb)
		api.Set(name, cb)
	}
	add("version", func(context.Context, []js.Value) (any, error) { return version, nil })
	add("listSessions", func(context.Context, []js.Value) (any, error) { return m.List() })
	add("createSession", func(_ context.Context, v []js.Value) (any, error) {
		s, e := arg(v, 0)
		if e != nil {
			return nil, e
		}
		return m.Create(s)
	})
	add("loadSession", func(_ context.Context, v []js.Value) (any, error) {
		s, e := arg(v, 0)
		if e != nil {
			return nil, e
		}
		return m.Load(s)
	})
	add("saveSession", func(_ context.Context, v []js.Value) (any, error) {
		s, e := args(v, 2)
		if e != nil {
			return nil, e
		}
		if !json.Valid([]byte(s[1])) {
			return nil, fmt.Errorf("invalid scene JSON: %w", provider.ErrInvalidInput)
		}
		var scene struct {
			Type string `json:"type"`
		}
		if json.Unmarshal([]byte(s[1]), &scene) != nil || scene.Type != "excalidraw" {
			return nil, fmt.Errorf("invalid scene: %w", provider.ErrInvalidInput)
		}
		return m.Save(s[0], s[1])
	})
	add("renameSession", func(_ context.Context, v []js.Value) (any, error) {
		s, e := args(v, 2)
		if e != nil {
			return nil, e
		}
		return m.Rename(s[0], s[1])
	})
	add("deleteSession", func(_ context.Context, v []js.Value) (any, error) {
		s, e := arg(v, 0)
		if e != nil {
			return nil, e
		}
		return nil, m.Delete(s)
	})
	add("setSessionTags", func(_ context.Context, v []js.Value) (any, error) {
		s, e := args(v, 2)
		if e != nil {
			return nil, e
		}
		var tags []string
		if !strings.HasPrefix(strings.TrimSpace(s[1]), "[") {
			return nil, fmt.Errorf("tags must be an array: %w", provider.ErrInvalidInput)
		}
		if e = decode(s[1], &tags); e != nil {
			return nil, e
		}
		if _, e = session.NormalizeTags(tags); e != nil {
			return nil, fmt.Errorf("%v: %w", e, provider.ErrInvalidInput)
		}
		return m.SetTags(s[0], tags)
	})
	add("listTags", func(context.Context, []js.Value) (any, error) { return m.ListTags() })
	add("listAccounts", func(ctx context.Context, _ []js.Value) (any, error) { return a.List(ctx) })
	add("connectGithub", func(ctx context.Context, v []js.Value) (any, error) {
		s, e := arg(v, 0)
		if e != nil {
			return nil, e
		}
		return a.ConnectGithub(ctx, s)
	})
	add("setGoogleToken", func(ctx context.Context, v []js.Value) (any, error) {
		s, e := arg(v, 0)
		if e != nil {
			return nil, e
		}
		if len(v) < 2 || v[1].Type() != js.TypeNumber || v[1].Float() <= 0 || v[1].Float() != float64(v[1].Int()) {
			return nil, fmt.Errorf("invalid expiry: %w", provider.ErrInvalidInput)
		}
		expected := ""
		if len(v) > 2 && v[2].Type() == js.TypeString {
			expected = v[2].String()
		}
		return a.SetGoogleToken(ctx, s, v[1].Int(), expected)
	})
	add("disconnectAccount", func(_ context.Context, v []js.Value) (any, error) {
		s, e := arg(v, 0)
		if e != nil {
			return nil, e
		}
		return nil, a.Disconnect(s)
	})
	add("listRepos", func(ctx context.Context, v []js.Value) (any, error) {
		s, e := arg(v, 0)
		if e != nil {
			return nil, e
		}
		c, id, e := a.Credentials(ctx, s, "github")
		if e != nil {
			return nil, e
		}
		r, e := gh.ListRepos(ctx, c.Token)
		a.Observe(id, "github", e)
		return r, e
	})
	add("listBranches", func(ctx context.Context, v []js.Value) (any, error) {
		s, e := args(v, 3)
		if e != nil {
			return nil, e
		}
		c, id, e := a.Credentials(ctx, s[0], "github")
		if e != nil {
			return nil, e
		}
		r, e := gh.ListBranches(ctx, c.Token, s[1], s[2])
		a.Observe(id, "github", e)
		return r, e
	})
	add("listFolders", func(ctx context.Context, v []js.Value) (any, error) {
		s, e := args(v, 4)
		if e != nil {
			return nil, e
		}
		c, id, e := a.Credentials(ctx, s[0], "github")
		if e != nil {
			return nil, e
		}
		r, e := gh.ListFolders(ctx, c.Token, s[1], s[2], s[3])
		a.Observe(id, "github", e)
		return r, e
	})
	add("checkGithubLocation", func(ctx context.Context, v []js.Value) (any, error) {
		s, e := args(v, 4)
		if e != nil {
			return nil, e
		}
		return w.CheckGithubLocation(ctx, gh, s[0], s[1], s[2], s[3])
	})
	add("setLocation", func(_ context.Context, v []js.Value) (any, error) {
		s, e := args(v, 2)
		if e != nil {
			return nil, e
		}
		var l provider.Location
		if e = decode(s[1], &l); e != nil {
			return nil, e
		}
		return w.SetLocation(s[0], l)
	})
	add("syncSession", func(ctx context.Context, v []js.Value) (any, error) {
		s, e := args(v, 2)
		if e != nil {
			return nil, e
		}
		return w.Sync(ctx, s[0], s[1])
	})
	add("resolveConflict", func(ctx context.Context, v []js.Value) (any, error) {
		s, e := args(v, 2)
		if e != nil {
			return nil, e
		}
		return w.ResolveConflict(ctx, s[0], s[1])
	})
	add("listRemote", func(ctx context.Context, v []js.Value) (any, error) {
		s, e := arg(v, 0)
		if e != nil {
			return nil, e
		}
		var l provider.Location
		if e = decode(s, &l); e != nil {
			return nil, e
		}
		return w.ListRemote(ctx, l)
	})
	add("importRemote", func(ctx context.Context, v []js.Value) (any, error) {
		s, e := arg(v, 0)
		if e != nil {
			return nil, e
		}
		var l provider.Location
		if e = decode(s, &l); e != nil {
			return nil, e
		}
		replace := len(v) > 1 && v[1].Type() == js.TypeBoolean && v[1].Bool()
		return w.ImportRemote(ctx, l, replace)
	})
	add("listHistory", func(ctx context.Context, v []js.Value) (any, error) {
		s, e := arg(v, 0)
		if e != nil {
			return nil, e
		}
		return w.ListHistory(ctx, s)
	})
	add("loadRevision", func(ctx context.Context, v []js.Value) (any, error) {
		s, e := args(v, 2)
		if e != nil {
			return nil, e
		}
		return w.LoadRevision(ctx, s[0], s[1])
	})
	add("restoreRevision", func(ctx context.Context, v []js.Value) (any, error) {
		s, e := args(v, 2)
		if e != nil {
			return nil, e
		}
		return w.RestoreRevision(ctx, s[0], s[1])
	})
	add("writePreview", func(ctx context.Context, v []js.Value) (any, error) {
		s, e := args(v, 3)
		if e != nil {
			return nil, e
		}
		return w.WritePreview(ctx, s[0], s[1], s[2])
	})
	add("exportBackup", func(_ context.Context, v []js.Value) (any, error) {
		if len(v) < 1 || v[0].Type() != js.TypeBoolean {
			return nil, fmt.Errorf("includeAccounts must be a boolean: %w", provider.ErrInvalidInput)
		}
		return w.ExportBackup(v[0].Bool(), version)
	})
	add("previewBackup", func(_ context.Context, v []js.Value) (any, error) {
		s, e := args(v, 2)
		if e != nil {
			return nil, e
		}
		return w.PreviewBackup(s[0], s[1])
	})
	add("importBackupReviewed", func(_ context.Context, v []js.Value) (any, error) {
		s, e := args(v, 3)
		if e != nil {
			return nil, e
		}
		return w.ImportBackupReviewed(s[0], s[1], s[2])
	})
	add("importBackup", func(_ context.Context, v []js.Value) (any, error) {
		s, e := args(v, 2)
		if e != nil {
			return nil, e
		}
		return w.ImportBackup(s[0], s[1])
	})
	add("searchSessions", func(_ context.Context, v []js.Value) (any, error) {
		s, e := arg(v, 0)
		if e != nil {
			return nil, e
		}
		return m.Search(s)
	})
	add("setThumbnail", func(_ context.Context, v []js.Value) (any, error) {
		s, e := args(v, 2)
		if e != nil {
			return nil, e
		}
		return nil, m.SetThumbnail(s[0], s[1])
	})
	add("getThumbnails", func(_ context.Context, v []js.Value) (any, error) {
		s, e := arg(v, 0)
		if e != nil {
			return nil, e
		}
		var ids []string
		if !strings.HasPrefix(strings.TrimSpace(s), "[") {
			return nil, fmt.Errorf("ids must be an array: %w", provider.ErrInvalidInput)
		}
		if e = decode(s, &ids); e != nil {
			return nil, e
		}
		return m.GetThumbnails(ids)
	})
	add("getLibrary", func(context.Context, []js.Value) (any, error) { return m.GetLibrary() })
	add("getVaultStatus", func(context.Context, []js.Value) (any, error) { return w.VaultStatus() })
	add("enableVault", func(_ context.Context, v []js.Value) (any, error) {
		s, e := arg(v, 0)
		if e != nil {
			return nil, e
		}
		return w.EnableVault(s)
	})
	add("unlockVault", func(_ context.Context, v []js.Value) (any, error) {
		s, e := arg(v, 0)
		if e != nil {
			return nil, e
		}
		return w.UnlockVault(s)
	})
	add("lockVault", func(context.Context, []js.Value) (any, error) { return w.LockVault() })
	add("disableVault", func(_ context.Context, v []js.Value) (any, error) {
		s, e := arg(v, 0)
		if e != nil {
			return nil, e
		}
		return w.DisableVault(s)
	})
	add("saveLibrary", func(_ context.Context, v []js.Value) (any, error) {
		s, e := arg(v, 0)
		if e != nil {
			return nil, e
		}
		return nil, m.SaveLibrary(s)
	})
	add("getSettings", func(context.Context, []js.Value) (any, error) { return w.GetSettings() })
	add("setSettings", func(_ context.Context, v []js.Value) (any, error) {
		s, e := arg(v, 0)
		if e != nil {
			return nil, e
		}
		return w.PatchSettings(s)
	})
	add("createDriveFolder", func(ctx context.Context, v []js.Value) (any, error) {
		accountID, e := arg(v, 0)
		if e != nil {
			return nil, e
		}
		name, e := arg(v, 1)
		if e != nil {
			return nil, e
		}
		parent := ""
		if len(v) > 2 && v[2].Type() == js.TypeString {
			parent = v[2].String()
		}
		return w.CreateDriveFolder(ctx, accountID, name, parent)
	})
	js.Global().Set("drawchi", api)
	// Deprecated bridge alias retained for one release.
	js.Global().Set("drawvault", api)
	select {}
}
