package gdrive

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuseferi/drawchi/internal/httpclient"
	"github.com/yuseferi/drawchi/internal/provider"
)

func TestHistoryRevisionAndSibling(t *testing.T) {
	exists := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/files/id/revisions":
			if r.URL.Query().Get("pageSize") != "2" {
				t.Error(r.URL)
			}
			if r.URL.Query().Get("pageToken") == "" {
				fmt.Fprint(w, `{"nextPageToken":"next","revisions":[{"id":"1"},{"id":"2"}]}`)
			} else {
				fmt.Fprint(w, `{"revisions":[{"id":"3","size":"12","modifiedTime":"date","lastModifyingUser":{"displayName":"Alice"}}]}`)
			}
		case r.URL.Path == "/api/files/id/revisions/3":
			if r.URL.Query().Get("alt") != "media" {
				t.Error(r.URL)
			}
			fmt.Fprint(w, "scene")
		case r.URL.Path == "/api/files/id":
			fmt.Fprint(w, `{"id":"id","name":"a.excalidraw","parents":["folder"]}`)
		case r.URL.Path == "/api/files":
			if !strings.Contains(r.URL.Query().Get("q"), "a.svg") || !strings.Contains(r.URL.Query().Get("q"), "folder") {
				t.Error(r.URL)
			}
			if exists {
				fmt.Fprint(w, `{"files":[{"id":"sibling","webViewLink":"old"}]}`)
			} else {
				fmt.Fprint(w, `{"files":[]}`)
			}
		case r.URL.Path == "/upload/files/sibling" && r.Method == "PATCH":
			b, _ := io.ReadAll(r.Body)
			if string(b) != "svg" || r.Header.Get("Content-Type") != "image/svg+xml" {
				t.Error(string(b), r.Header)
			}
			fmt.Fprint(w, `{"id":"sibling","webViewLink":"updated"}`)
		case r.URL.Path == "/upload/files" && r.Method == "POST":
			_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil {
				t.Error(err)
				return
			}
			mr := multipart.NewReader(r.Body, params["boundary"])
			p, err := mr.NextPart()
			if err != nil {
				t.Error(err)
				return
			}
			var meta map[string]any
			if err := json.NewDecoder(p).Decode(&meta); err != nil {
				t.Error(err)
			}
			if meta["name"] != "a.svg" || meta["mimeType"] != "image/svg+xml" {
				t.Error(meta)
			}
			p, err = mr.NextPart()
			if err != nil {
				t.Error(err)
				return
			}
			b, _ := io.ReadAll(p)
			if string(b) != "svg" || p.Header.Get("Content-Type") != "image/svg+xml" {
				t.Error(string(b), p.Header)
			}
			fmt.Fprint(w, `{"id":"sibling","webViewLink":"created"}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := New(srv.URL+"/api", srv.URL+"/upload", httpclient.NewWithHTTP(srv.Client()))
	ctx := context.Background()
	cred := provider.Credentials{Token: "token"}
	loc := provider.Location{FileID: "id", WebURL: "file-url"}
	r, err := c.History(ctx, cred, loc, 2)
	if err != nil || len(r) != 2 || r[0].ID != "3" || r[1].ID != "2" || r[0].Size != 12 || r[0].Author != "Alice" || r[0].WebURL != "file-url" {
		t.Fatal(r, err)
	}
	b, err := c.ReadRevision(ctx, cred, loc, "3")
	if err != nil || string(b) != "scene" {
		t.Fatal(string(b), err)
	}
	for _, v := range []bool{false, true} {
		exists = v
		link, err := c.WriteSibling(ctx, cred, loc, ".svg", []byte("svg"), "image/svg+xml", "message")
		expected := "created"
		if v {
			expected = "updated"
		}
		if err != nil || link != expected {
			t.Fatal(link, err)
		}
	}
}
