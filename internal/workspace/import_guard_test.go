package workspace

import (
	"context"
	"errors"
	"testing"
)

// Importing a file linked to a session with unsynced edits must not discard them.
func TestImportRemoteKeepsUnsyncedEdits(t *testing.T) {
	w, _, s := setup(t)
	ctx := context.Background()
	if _, err := w.Sync(ctx, s.ID, "push"); err != nil {
		t.Fatal(err)
	}
	linked, err := w.Sessions.Load(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	edited := `{"type":"excalidraw","version":2,"source":"local edit","elements":[],"appState":{},"files":{}}`
	if _, err := w.Sessions.Save(s.ID, edited); err != nil {
		t.Fatal(err)
	}
	if _, err := w.ImportRemote(ctx, linked.Location); !errors.Is(err, ErrUnsynced) {
		t.Fatalf("want ErrUnsynced, got %v", err)
	}
	if kept, _ := w.Sessions.Load(s.ID); kept.SceneJSON != edited {
		t.Fatal("local edit was replaced")
	}
	if _, err := w.ImportRemote(ctx, linked.Location, true); err != nil {
		t.Fatalf("explicit replace: %v", err)
	}
}

// A pull whose remote read finishes after the user edited the drawing must not overwrite it.
func TestPullRefusesWhenChangedMeanwhile(t *testing.T) {
	w, f, s := setup(t)
	ctx := context.Background()
	if _, err := w.Sync(ctx, s.ID, "push"); err != nil {
		t.Fatal(err)
	}
	before, _ := w.Sessions.Load(s.ID)
	edited := `{"type":"excalidraw","version":2,"source":"edited during pull","elements":[],"appState":{},"files":{}}`
	f.onRead = func() { _, _ = w.Sessions.Save(s.ID, edited) }
	if _, err := w.pull(ctx, before); err == nil {
		t.Fatal("pull overwrote a concurrent edit")
	}
	if kept, _ := w.Sessions.Load(s.ID); kept.SceneJSON != edited {
		t.Fatal("concurrent edit lost")
	}
}
