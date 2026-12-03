package gdrive

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/yuseferi/drawchi/internal/provider"
)

func TestCreateFolder(t *testing.T) {
	var got map[string]any
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/drive/v3/files" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		if r.URL.Query().Get("supportsAllDrives") != "true" {
			t.Errorf("missing supportsAllDrives: %s", r.URL)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		respond(t, w, map[string]any{"id": "new-folder", "name": got["name"]})
	})
	id, name, err := c.CreateFolder(ctx, cred, "  Diagrams  ", "")
	if err != nil || id != "new-folder" || name != "Diagrams" {
		t.Fatalf("CreateFolder = %q %q %v", id, name, err)
	}
	if got["mimeType"] != "application/vnd.google-apps.folder" || got["parents"].([]any)[0] != "root" {
		t.Fatalf("request body = %v", got)
	}
	if _, _, err := c.CreateFolder(ctx, cred, "   ", ""); provider.Code(err) != "invalid_input" {
		t.Fatalf("blank name: %v", err)
	}
}
