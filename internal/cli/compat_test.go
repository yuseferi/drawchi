package cli

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/yuseferi/drawchi/internal/provider"
)

func TestTokenCompatibility(t *testing.T) {
	t.Setenv("DRAWCHI_TOKEN", "")
	t.Setenv("DRAWVAULT_TOKEN", "legacy")
	t.Setenv("GITHUB_TOKEN", "github")
	if got := ResolveToken(context.Background(), ""); got != "legacy" {
		t.Fatal(got)
	}
	t.Setenv("DRAWCHI_TOKEN", "new")
	if got := ResolveToken(context.Background(), ""); got != "new" {
		t.Fatal(got)
	}
	if got := ResolveToken(context.Background(), "explicit"); got != "explicit" {
		t.Fatal(got)
	}
}

func TestLegacyStateMigration(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, ".drawvault")
	if err := os.Mkdir(old, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "state.json"), []byte(`{"owner":"alice","repo":"repo","branch":"main","dir":"diagrams","files":{"a.excalidraw":"oldsha"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	loc := provider.Location{Owner: "alice", Repo: "repo", Branch: "main", Path: "diagrams"}
	state, err := LoadState(root, loc)
	if err != nil || state.Files["a.excalidraw"] != "oldsha" {
		t.Fatalf("%+v %v", state, err)
	}
	if err := SaveState(root, state); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(old, "state.json")); err != nil {
		t.Fatal(err)
	}
	state, err = LoadState(root, loc)
	if err != nil || state.Files["a.excalidraw"] != "oldsha" {
		t.Fatalf("%+v %v", state, err)
	}
}

func TestLegacyStateIgnoredWhenNewDirectoryExists(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{".drawvault", ".drawchi"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, ".drawvault", "state.json"), []byte(`invalid`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadState(root, provider.Location{}); err != nil {
		t.Fatal(err)
	}
}
