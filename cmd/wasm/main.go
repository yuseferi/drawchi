//go:build js && wasm

package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"syscall/js"

	"github.com/yuseferi/drawvault/internal/github"
	"github.com/yuseferi/drawvault/internal/session"
)

var version = "dev"

type result struct {
	OK    bool   `json:"ok"`
	Data  any    `json:"data"`
	Error string `json:"error"`
}

type operation func([]js.Value) (any, error)

// Keep exported callbacks alive for the lifetime of the bridge.
var callbacks []js.Func

func promise(fn operation, args []js.Value) js.Value {
	executor := js.FuncOf(func(this js.Value, promiseArgs []js.Value) any {
		resolve := promiseArgs[0]
		go func() {
			res := result{}
			defer func() {
				if r := recover(); r != nil {
					res = result{Error: fmt.Sprint(r)}
				}
				b, err := json.Marshal(res)
				if err != nil {
					b, _ = json.Marshal(result{Error: err.Error()})
				}
				resolve.Invoke(js.Global().Get("JSON").Call("parse", string(b)))
			}()
			data, err := fn(args)
			if err != nil {
				res.Error = err.Error()
				return
			}
			res.OK, res.Data = true, data
		}()
		return nil
	})
	p := js.Global().Get("Promise").New(executor)
	executor.Release()
	return p
}

func arg(args []js.Value, i int) (string, error) {
	if i >= len(args) || args[i].Type() != js.TypeString {
		return "", fmt.Errorf("argument %d must be a string", i+1)
	}
	return args[i].String(), nil
}

func config(args []js.Value) (session.Config, error) {
	s, err := arg(args, 0)
	if err != nil {
		return session.Config{}, err
	}
	var c session.Config
	if err := json.Unmarshal([]byte(s), &c); err != nil {
		return c, fmt.Errorf("invalid GitHub config: %w", err)
	}
	return c, nil
}

func main() {
	m := session.NewManager(session.LocalStorage{}, session.IndexedDB{})
	gh := github.NewClient("", nil, m)
	api := js.Global().Get("Object").New()
	add := func(name string, fn operation) {
		callback := js.FuncOf(func(this js.Value, args []js.Value) any { return promise(fn, args) })
		callbacks = append(callbacks, callback)
		api.Set(name, callback)
	}
	add("version", func(_ []js.Value) (any, error) { return version, nil })
	add("listSessions", func(_ []js.Value) (any, error) { return m.List() })
	add("createSession", func(a []js.Value) (any, error) {
		s, e := arg(a, 0)
		if e != nil {
			return nil, e
		}
		return m.Create(s)
	})
	add("loadSession", func(a []js.Value) (any, error) {
		s, e := arg(a, 0)
		if e != nil {
			return nil, e
		}
		return m.Load(s)
	})
	add("saveSession", func(a []js.Value) (any, error) {
		id, e := arg(a, 0)
		if e != nil {
			return nil, e
		}
		scene, e := arg(a, 1)
		if e != nil {
			return nil, e
		}
		return m.Save(id, scene)
	})
	add("renameSession", func(a []js.Value) (any, error) {
		id, e := arg(a, 0)
		if e != nil {
			return nil, e
		}
		title, e := arg(a, 1)
		if e != nil {
			return nil, e
		}
		return m.Rename(id, title)
	})
	add("deleteSession", func(a []js.Value) (any, error) {
		id, e := arg(a, 0)
		if e != nil {
			return nil, e
		}
		return nil, m.Delete(id)
	})
	add("setSessionTags", func(a []js.Value) (any, error) {
		id, err := arg(a, 0)
		if err != nil {
			return nil, err
		}
		raw, err := arg(a, 1)
		if err != nil {
			return nil, err
		}
		var tags []string
		if !strings.HasPrefix(strings.TrimSpace(raw), "[") {
			return nil, fmt.Errorf("invalid tags JSON: expected an array of strings")
		}
		if err := json.Unmarshal([]byte(raw), &tags); err != nil {
			return nil, fmt.Errorf("invalid tags JSON: %w", err)
		}
		return m.SetTags(id, tags)
	})
	add("listTags", func(_ []js.Value) (any, error) { return m.ListTags() })
	add("getGithubConfig", func(_ []js.Value) (any, error) { return m.GetConfig() })
	add("setGithubConfig", func(a []js.Value) (any, error) {
		c, e := config(a)
		if e != nil {
			return nil, e
		}
		return nil, m.SetConfig(c)
	})
	add("testConnection", func(a []js.Value) (any, error) {
		c, e := config(a)
		if e != nil {
			return nil, e
		}
		return gh.TestConnection(c)
	})
	add("listRemoteFiles", func(a []js.Value) (any, error) {
		c, e := config(a)
		if e != nil {
			return nil, e
		}
		return gh.ListRemoteFiles(c)
	})
	add("listRepos", func(a []js.Value) (any, error) {
		token, e := arg(a, 0)
		if e != nil {
			return nil, e
		}
		return gh.ListRepos(token)
	})
	add("listBranches", func(a []js.Value) (any, error) {
		c, e := config(a)
		if e != nil {
			return nil, e
		}
		return gh.ListBranches(c)
	})
	add("listFolders", func(a []js.Value) (any, error) {
		c, e := config(a)
		if e != nil {
			return nil, e
		}
		return gh.ListFolders(c)
	})
	add("pullFromGitHub", func(a []js.Value) (any, error) {
		c, e := config(a)
		if e != nil {
			return nil, e
		}
		p, e := arg(a, 1)
		if e != nil {
			return nil, e
		}
		return gh.Pull(c, p)
	})
	add("pushToGitHub", func(a []js.Value) (any, error) {
		c, e := config(a)
		if e != nil {
			return nil, e
		}
		id, e := arg(a, 1)
		if e != nil {
			return nil, e
		}
		return gh.Push(c, id)
	})
	js.Global().Set("drawvault", api)
	// Deprecated alias for one release, for existing console snippets.
	js.Global().Set("goexcali", api)
	select {}
}
