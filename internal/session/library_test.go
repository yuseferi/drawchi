package session

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/yuseferi/drawvault/internal/provider"
)

func TestLibraryValidationAndStorage(t *testing.T) {
	kv, blobs := NewMemoryStore(), NewMemoryStore()
	m := NewManager(kv, blobs)
	if raw, err := m.GetLibrary(); err != nil || raw != "[]" {
		t.Fatalf("%q: %v", raw, err)
	}
	for _, bad := range []string{"", "null", "{}", `[null]`, `[1]`, `[{}]`, `[{"elements":null}]`, `[{"elements":{}}]`, `[{"elements":[}]`} {
		if err := m.SaveLibrary(bad); !errors.Is(err, provider.ErrInvalidInput) {
			t.Errorf("%s: %v", bad, err)
		}
	}
	raw := `[{"id":"1","created":100,"elements":[],"unknown":{"x":1}},{"elements":[{}]}]`
	if err := m.SaveLibrary(raw); err != nil {
		t.Fatal(err)
	}
	if got, _ := blobs.Get(LibraryKey); got != raw {
		t.Fatalf("blob = %q", got)
	}
	if got, _ := kv.Get(LibraryKey); got != "" {
		t.Fatalf("library saved to KV: %q", got)
	}
}

func TestLibraryMergeAndReplace(t *testing.T) {
	s := NewMemoryStore()
	m := NewManager(s, s)
	local := `[{"id":"a","created":10,"elements":[],"name":"local"},{"id":"b","created":20,"elements":[]},{"elements":[]}]`
	incoming := `[{"id":"a","created":11,"elements":[],"name":"new"},{"id":"b","created":1,"elements":[],"name":"old"},{"id":"c","created":1,"elements":[]},{"elements":[]}]`
	if err := m.SaveLibrary(local); err != nil {
		t.Fatal(err)
	}
	if err := m.ImportLibrary(incoming, false); err != nil {
		t.Fatal(err)
	}
	raw, _ := m.GetLibrary()
	var items []map[string]any
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 5 || items[0]["name"] != "new" || items[1]["created"] != float64(20) || items[3]["id"] != "c" {
		t.Fatal(raw)
	}
	if err := m.ImportLibrary(incoming, true); err != nil {
		t.Fatal(err)
	}
	if got, _ := m.GetLibrary(); got != incoming {
		t.Fatal(got)
	}
}
