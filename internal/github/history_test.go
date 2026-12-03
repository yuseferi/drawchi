package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yuseferi/drawchi/internal/httpclient"
	"github.com/yuseferi/drawchi/internal/provider"
)

func TestHistoryRevisionAndSibling(t *testing.T) {
	exists := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.Header.Get("If-None-Match") == "" {
			t.Error("missing cache bypass")
		}
		switch {
		case r.URL.Path == "/repos/o/r/commits":
			if q := r.URL.Query(); q.Get("path") != "diagrams/a.excalidraw" || q.Get("sha") != "main" || q.Get("per_page") != "2" {
				t.Error(q)
			}
			fmt.Fprint(w, `[{"sha":"one","html_url":"url","author":{"login":"login"},"commit":{"message":"first\nsecond","author":{"date":"date","name":"name"}}},{"sha":"two","commit":{"author":{"name":"fallback"}}}]`)
		case r.URL.Path == "/repos/o/r/contents/diagrams/a.excalidraw":
			if r.URL.Query().Get("ref") != "one" {
				t.Error(r.URL)
			}
			fmt.Fprint(w, `{"encoding":"none","sha":"blob"}`)
		case r.URL.Path == "/repos/o/r/git/blobs/blob":
			fmt.Fprint(w, `{"encoding":"base64","content":"aGVsbG8="}`)
		case r.URL.Path == "/repos/o/r/contents/diagrams/a.svg" && r.Method == "GET":
			if r.URL.Query().Get("ref") != "main" {
				t.Error(r.URL)
			}
			if !exists {
				http.NotFound(w, r)
			} else {
				fmt.Fprint(w, `{"sha":"old"}`)
			}
		case r.URL.Path == "/repos/o/r/contents/diagrams/a.svg" && r.Method == "PUT":
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body["message"] != "message" || body["content"] != base64.StdEncoding.EncodeToString([]byte("svg")) || body["branch"] != "main" || (exists && body["sha"] != "old") || (!exists && body["sha"] != "") {
				t.Error(body)
			}
			fmt.Fprint(w, `{"content":{"sha":"new","html_url":"sibling"}}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := New(srv.URL, httpclient.NewWithHTTP(srv.Client()))
	ctx := context.Background()
	cred := provider.Credentials{Token: "token"}
	loc := provider.Location{Owner: "o", Repo: "r", Branch: "main", Path: "diagrams/a.excalidraw"}
	r, err := c.History(ctx, cred, loc, 2)
	if err != nil || len(r) != 2 || r[0].ID != "one" || r[0].Author != "login" || r[0].Message != "first" || r[0].CreatedAt != "date" || r[1].Author != "fallback" {
		t.Fatal(r, err)
	}
	b, err := c.ReadRevision(ctx, cred, loc, "one")
	if err != nil || string(b) != "hello" {
		t.Fatal(string(b), err)
	}
	for _, v := range []bool{false, true} {
		exists = v
		link, err := c.WriteSibling(ctx, cred, loc, ".svg", []byte("svg"), "image/svg+xml", "message")
		if err != nil || link != "sibling" {
			t.Fatal(link, err)
		}
	}
}
