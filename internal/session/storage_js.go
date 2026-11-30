//go:build js && wasm

package session

import (
	"fmt"
	"syscall/js"
)

type LocalStorage struct{}

// jsCall runs a localStorage call and turns a thrown JavaScript exception (for example
// QuotaExceededError when storage is full) into a Go error, so callers' rollback paths run
// instead of the panic unwinding past them.
func jsCall(fn func() js.Value) (v js.Value, err error) {
	defer func() {
		if r := recover(); r != nil {
			if jsErr, ok := r.(js.Error); ok {
				err = fmt.Errorf("browser storage: %s", jsErr.Get("message").String())
				return
			}
			err = fmt.Errorf("browser storage: %v", r)
		}
	}()
	return fn(), nil
}

func (LocalStorage) Get(key string) (string, error) {
	v, err := jsCall(func() js.Value { return js.Global().Get("localStorage").Call("getItem", key) })
	if err != nil {
		return "", err
	}
	if v.IsNull() || v.IsUndefined() {
		return "", nil
	}
	return v.String(), nil
}
func (LocalStorage) Set(key, value string) error {
	_, err := jsCall(func() js.Value { return js.Global().Get("localStorage").Call("setItem", key, value) })
	return err
}
func (LocalStorage) Delete(key string) error {
	_, err := jsCall(func() js.Value { return js.Global().Get("localStorage").Call("removeItem", key) })
	return err
}

type IndexedDB struct{}

type dbResult struct {
	value js.Value
	err   error
}

func eventError(target js.Value) error {
	err := target.Get("error")
	if err.IsNull() || err.IsUndefined() {
		return fmt.Errorf("IndexedDB operation failed")
	}
	return fmt.Errorf("IndexedDB: %s", err.Get("message").String())
}

func openDB() (js.Value, error) {
	idb := js.Global().Get("indexedDB")
	if idb.IsUndefined() || idb.IsNull() {
		return js.Undefined(), fmt.Errorf("IndexedDB unavailable")
	}
	// legacy prefix kept for data compatibility
	req := idb.Call("open", "goexcali", 1)
	ch := make(chan dbResult, 1)
	upgrade := js.FuncOf(func(this js.Value, args []js.Value) any {
		db := req.Get("result")
		if !db.Get("objectStoreNames").Call("contains", "scenes").Bool() {
			db.Call("createObjectStore", "scenes")
		}
		return nil
	})
	success := js.FuncOf(func(this js.Value, args []js.Value) any { ch <- dbResult{value: req.Get("result")}; return nil })
	failure := js.FuncOf(func(this js.Value, args []js.Value) any { ch <- dbResult{err: eventError(req)}; return nil })
	req.Set("onupgradeneeded", upgrade)
	req.Set("onsuccess", success)
	req.Set("onerror", failure)
	res := <-ch
	req.Set("onupgradeneeded", js.Null())
	req.Set("onsuccess", js.Null())
	req.Set("onerror", js.Null())
	upgrade.Release()
	success.Release()
	failure.Release()
	return res.value, res.err
}

func (IndexedDB) Get(key string) (string, error) {
	db, err := openDB()
	if err != nil {
		return "", err
	}
	defer db.Call("close")
	tx := db.Call("transaction", "scenes", "readonly")
	req := tx.Call("objectStore", "scenes").Call("get", key)
	ch := make(chan dbResult, 1)
	success := js.FuncOf(func(this js.Value, args []js.Value) any { ch <- dbResult{value: req.Get("result")}; return nil })
	failure := js.FuncOf(func(this js.Value, args []js.Value) any { ch <- dbResult{err: eventError(req)}; return nil })
	req.Set("onsuccess", success)
	req.Set("onerror", failure)
	res := <-ch
	req.Set("onsuccess", js.Null())
	req.Set("onerror", js.Null())
	success.Release()
	failure.Release()
	if res.err != nil {
		return "", res.err
	}
	if res.value.IsUndefined() || res.value.IsNull() {
		return "", nil
	}
	return res.value.String(), nil
}

func (IndexedDB) Set(key, value string) error { return writeDB(key, value, false) }
func (IndexedDB) Delete(key string) error     { return writeDB(key, "", true) }

func writeDB(key, value string, remove bool) error {
	db, err := openDB()
	if err != nil {
		return err
	}
	defer db.Call("close")
	tx := db.Call("transaction", "scenes", "readwrite")
	ch := make(chan error, 1)
	complete := js.FuncOf(func(this js.Value, args []js.Value) any {
		select {
		case ch <- nil:
		default:
		}
		return nil
	})
	failure := js.FuncOf(func(this js.Value, args []js.Value) any {
		select {
		case ch <- eventError(tx):
		default:
		}
		return nil
	})
	tx.Set("oncomplete", complete)
	tx.Set("onabort", failure)
	store := tx.Call("objectStore", "scenes")
	if remove {
		store.Call("delete", key)
	} else {
		store.Call("put", value, key)
	}
	err = <-ch
	tx.Set("oncomplete", js.Null())
	tx.Set("onabort", js.Null())
	complete.Release()
	failure.Release()
	return err
}
