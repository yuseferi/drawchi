package workspace

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/yuseferi/drawvault/internal/provider"
)

type historyFake struct {
	*fake
	data               []byte
	message, mime, ext string
}

func (f *historyFake) History(context.Context, provider.Credentials, provider.Location, int) ([]provider.Revision, error) {
	return []provider.Revision{{ID: "latest"}, {ID: "old", Message: "old message"}}, nil
}
func (f *historyFake) ReadRevision(_ context.Context, _ provider.Credentials, _ provider.Location, id string) ([]byte, error) {
	if id == "latest" {
		return f.fake.data, nil
	}
	if id != "old" {
		return nil, provider.ErrNotFound
	}
	return []byte(`{"type":"excalidraw","elements":[1],"goexcali":{"tags":[" Tag "]}}`), nil
}
func (f *historyFake) WriteSibling(_ context.Context, _ provider.Credentials, _ provider.Location, ext string, data []byte, mime, message string) (string, error) {
	f.data = data
	f.mime = mime
	f.ext = ext
	f.message = message
	return "url", nil
}

func TestHistoryRestorePreview(t *testing.T) {
	w, f, s := setup(t)
	f.blobRev = true
	ctx := context.Background()
	h := &historyFake{fake: f}
	w.providers["github"] = h
	browser, err := w.Sessions.Create("browser")
	if err != nil {
		t.Fatal(err)
	}
	r, err := w.ListHistory(ctx, browser.ID)
	if err != nil || r == nil || len(r) != 0 {
		t.Fatal(r, err)
	}
	if _, err = w.WritePreview(ctx, browser.ID, "svg", ""); !errors.Is(err, provider.ErrInvalidInput) {
		t.Fatal(err)
	}
	r, err = w.ListHistory(ctx, s.ID)
	if err != nil || len(r) != 0 {
		t.Fatal(r, err)
	}
	if _, err = w.Sync(ctx, s.ID, "push"); err != nil {
		t.Fatal(err)
	}
	r, err = w.ListHistory(ctx, s.ID)
	if err != nil || len(r) != 2 || !r[0].Current || r[1].Current {
		t.Fatal(r, err)
	}
	// Someone else pushed since: the newest commit is no longer what this session has.
	f.data = []byte(`{"type":"excalidraw","version":2,"source":"teammate","elements":[],"appState":{},"files":{}}`)
	if r, err = w.ListHistory(ctx, s.ID); err != nil || r[0].Current {
		t.Fatal("newest revision marked current after a remote change", r, err)
	}
	content, err := w.LoadRevision(ctx, s.ID, "old")
	if err != nil || content.Revision.Message != "old message" || strings.Contains(content.SceneJSON, "goexcali") || len(content.Tags) != 1 || content.Tags[0] != "Tag" {
		t.Fatal(content, err)
	}
	restored, err := w.RestoreRevision(ctx, s.ID, "old")
	if err != nil || restored.SyncStatus != "modified" || len(restored.Tags) != 1 || restored.Tags[0] != "Tag" || !strings.Contains(restored.SceneJSON, "[1]") {
		t.Fatal(restored, err)
	}
	link, err := w.WritePreview(ctx, s.ID, "svg", base64.StdEncoding.EncodeToString([]byte("svg")))
	if err != nil || link["webUrl"] != "url" || h.ext != ".svg" || h.mime != "image/svg+xml" || string(h.data) != "svg" || h.message != "chore(diagram): preview for Hello via drawvault" {
		t.Fatal(link, err, h)
	}
	if _, err = w.WritePreview(ctx, s.ID, "svg", "!"); !errors.Is(err, provider.ErrInvalidInput) {
		t.Fatal(err)
	}
	if _, err = w.Sessions.SetConflict(s.ID, restored.Location); err != nil {
		t.Fatal(err)
	}
	restored, err = w.RestoreRevision(ctx, s.ID, "old")
	if err != nil || restored.SyncStatus != "conflict" {
		t.Fatal(restored, err)
	}
}

func TestNewSettingsDefaults(t *testing.T) {
	w, _, _ := setup(t)
	s, err := w.GetSettings()
	if err != nil || s.AutoSync || s.AutoSyncDelaySec != 30 || s.PreviewFormat != "none" {
		t.Fatal(s, err)
	}
	if err := w.kv.Set(SettingsKey, `{"defaultLocation":null}`); err != nil {
		t.Fatal(err)
	}
	s, err = w.GetSettings()
	if err != nil || s.AutoSyncDelaySec != 30 || s.PreviewFormat != "none" {
		t.Fatal(s, err)
	}
	s.AutoSync = true
	s.AutoSyncDelaySec = 2
	s.PreviewFormat = "svg"
	s, err = w.SetSettings(s)
	if err != nil || s.AutoSyncDelaySec != 5 {
		t.Fatal(s, err)
	}
	s.AutoSyncDelaySec = 999
	s, err = w.SetSettings(s)
	if err != nil || s.AutoSyncDelaySec != 600 {
		t.Fatal(s, err)
	}
	s, err = w.GetSettings()
	if err != nil || !s.AutoSync || s.AutoSyncDelaySec != 600 || s.PreviewFormat != "svg" {
		t.Fatal(s, err)
	}
	for _, format := range []string{"jpg", ""} {
		s.PreviewFormat = format
		if _, err = w.SetSettings(s); !errors.Is(err, provider.ErrInvalidInput) {
			t.Fatal(err)
		}
	}
}
