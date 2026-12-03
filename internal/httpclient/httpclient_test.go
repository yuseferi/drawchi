//go:build !js || !wasm

package httpclient

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHeaderCaseInsensitive(t *testing.T) {
	h := Header{}
	h.Set("Content-Type", "application/json")
	h.Add("X-Test", "one")
	h.Add("x-test", "two")
	if h.Get("content-type") != "application/json" || h.Get("X-TEST") != "one" {
		t.Fatalf("header lookup: %v", h)
	}
	if len(h.Values("X-Test")) != 2 {
		t.Fatalf("values: %v", h)
	}
}

func TestHTTPClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != MethodPost || r.Header.Get("X-Test") != "yes" {
			t.Errorf("request: %s %v", r.Method, r.Header)
		}
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Reply", "ok")
		w.WriteHeader(StatusCreated)
		_, _ = w.Write([]byte("echo:" + string(body)))
	}))
	defer srv.Close()
	req := &Request{Method: MethodPost, URL: srv.URL, Header: Header{}, Body: []byte("hello")}
	req.Header.Set("X-Test", "yes")
	resp, err := NewWithHTTP(srv.Client()).Do(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != StatusCreated || resp.Header.Get("x-reply") != "ok" || string(resp.Body) != "echo:hello" {
		t.Fatalf("response: %+v %q", resp, resp.Body)
	}
	if New() == nil {
		t.Fatal("default client is nil")
	}
}
