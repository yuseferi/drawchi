package mcpserver

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type discardCloser struct{ io.Writer }

func (discardCloser) Close() error { return nil }

func TestRunRejectsInvalidOptions(t *testing.T) {
	tests := []struct {
		name string
		args []string
		code int
		want string
	}{
		{"help", []string{"--help"}, 0, "Usage"},
		{"unknown flag", []string{"--unknown"}, 2, "flag provided but not defined"},
		{"positional argument", []string{"extra"}, 2, "takes no positional arguments"},
		{"both backends", []string{"--repo", "a/b", "--local", "somewhere"}, 2, "mutually exclusive"},
		{"branch without repo", []string{"--branch", "main"}, 2, "require --repo"},
		{"directory without repo", []string{"--dir", "other"}, 2, "require --repo"},
		{"public HTTP listener", []string{"--http", "0.0.0.0:8080"}, 2, "loopback"},
		{"malformed HTTP address", []string{"--http", "invalid"}, 2, "loopback"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var diagnostics strings.Builder
			args := append([]string{"--local", t.TempDir()}, tt.args...)
			// These cases require the default backend to exercise argument validation.
			if tt.name == "both backends" {
				args = tt.args
			}
			code := Run(context.Background(), args, io.NopCloser(strings.NewReader("")), discardCloser{io.Discard}, &diagnostics, "test")
			if code != tt.code || !strings.Contains(diagnostics.String(), tt.want) {
				t.Fatalf("exit=%d diagnostics=%q, want %d containing %q", code, diagnostics.String(), tt.code, tt.want)
			}
		})
	}
}

func TestRunLocalDirectoryCannotBeCreated(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	var diagnostics strings.Builder
	code := Run(context.Background(), []string{"--local", filepath.Join(file, "child")}, io.NopCloser(strings.NewReader("")), discardCloser{io.Discard}, &diagnostics, "test")
	if code != 1 || diagnostics.Len() == 0 {
		t.Fatalf("exit=%d diagnostics=%q", code, diagnostics.String())
	}
}

type readyWriter struct{ ready chan string }

func (w readyWriter) Write(p []byte) (int, error) {
	select {
	case w.ready <- string(p):
	default:
	}
	return len(p), nil
}

func TestRunHTTPRejectsCrossOriginAndShutsDown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	ready := make(chan string, 1)
	done := make(chan int, 1)
	dir := t.TempDir()
	go func() {
		done <- Run(ctx, []string{"--local", dir, "--http", "127.0.0.1:0"}, io.NopCloser(strings.NewReader("")), discardCloser{io.Discard}, readyWriter{ready}, "test")
	}()
	var addr string
	select {
	case message := <-ready:
		if _, err := fmt.Sscanf(message, "drawchi MCP listening on %s", &addr); err != nil {
			t.Fatalf("startup message %q: %v", message, err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not start")
	}
	req, err := http.NewRequest(http.MethodPost, "http://"+addr, strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", "https://untrusted.example")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin request status=%d, want 403", resp.StatusCode)
	}
	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("shutdown exit=%d", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not stop after cancellation")
	}
}
