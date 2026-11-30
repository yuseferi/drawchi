package workspace

import (
	"testing"

	"github.com/yuseferi/drawvault/internal/accounts"
	"github.com/yuseferi/drawvault/internal/session"
)

func TestPatchSettingsKeepsOtherFields(t *testing.T) {
	kv := session.NewMemoryStore()
	ws := New(kv, session.NewManager(kv, session.NewMemoryStore()), accounts.New(kv, nil, nil), nil)
	if _, err := ws.PatchSettings(`{"autoSync":true,"defaultLocation":{"provider":"github","accountId":"a","owner":"o","repo":"r","path":"diagrams"}}`); err != nil {
		t.Fatal(err)
	}
	if _, err := ws.PatchSettings(`{"previewFormat":"svg"}`); err != nil {
		t.Fatal(err)
	}
	s, err := ws.PatchSettings(`{"autoSyncDelaySec":60}`)
	if err != nil {
		t.Fatal(err)
	}
	if !s.AutoSync || s.PreviewFormat != "svg" || s.AutoSyncDelaySec != 60 || s.DefaultLocation == nil || s.DefaultLocation.Repo != "r" {
		t.Fatalf("patch lost fields: %+v", s)
	}
	if s, err = ws.PatchSettings(`{"defaultLocation":null}`); err != nil || s.DefaultLocation != nil || !s.AutoSync {
		t.Fatalf("clearing default: %+v %v", s, err)
	}
	for _, bad := range []string{`[]`, `null`, `{"nope":1}`, `{"autoSync":"yes"}`, `{"previewFormat":"gif"}`} {
		if _, err := ws.PatchSettings(bad); err == nil {
			t.Errorf("%s: expected error", bad)
		}
	}
}
