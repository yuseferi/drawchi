package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/yuseferi/drawchi/internal/diagram"
)

func fakeEngine() DiagramEngine {
	return DiagramEngine{
		Build: func(s diagram.Spec) ([]byte, error) {
			return json.Marshal(map[string]any{"type": "excalidraw", "elements": []any{}, "title": s.Title})
		},
		Summarize: func(data []byte) (diagram.Summary, error) {
			var v struct {
				Title string `json:"title"`
			}
			if err := json.Unmarshal(data, &v); err != nil {
				return diagram.Summary{}, err
			}
			return diagram.Summary{Title: v.Title, Nodes: []diagram.SummaryNode{}, Edges: []diagram.SummaryEdge{}, FreeText: []string{}, Counts: map[string]int{}}, nil
		},
		Apply: func(data []byte, ops []diagram.Op) ([]byte, error) {
			var v map[string]any
			if err := json.Unmarshal(data, &v); err != nil {
				return nil, err
			}
			for _, op := range ops {
				if op.Op == "set_title" {
					v["title"] = op.Label
				}
			}
			return json.Marshal(v)
		},
		Validate: func(data []byte) error {
			var v struct {
				Type     string `json:"type"`
				Elements []any  `json:"elements"`
			}
			if json.Unmarshal(data, &v) != nil || v.Type != "excalidraw" || v.Elements == nil {
				return errors.New("invalid scene")
			}
			return nil
		},
	}
}
func connect(t *testing.T, b Backend, ro bool) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	server := New(b, fakeEngine(), ro, "test-version")
	ss, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close(); ss.Close() })
	return cs
}
func call(t *testing.T, cs *mcp.ClientSession, name string, args any, fail bool) *mcp.CallToolResult {
	t.Helper()
	r, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if r.IsError != fail {
		t.Fatalf("%s: expected error %v got %+v", name, fail, r)
	}
	if !fail && (r.StructuredContent == nil || len(r.Content) == 0) {
		t.Fatalf("%s missing structured or text content", name)
	}
	return r
}
func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func TestMCPToolsLocal(t *testing.T) {
	root := t.TempDir()
	git(t, root, "init")
	git(t, root, "config", "user.email", "test@example.test")
	git(t, root, "config", "user.name", "Test")
	b, err := NewLocalBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	cs := connect(t, b, false)
	call(t, cs, "describe_spec_format", map[string]any{}, false)
	call(t, cs, "create_diagram", map[string]any{"path": "arch.excalidraw", "spec": map[string]any{"title": "Café", "nodes": []any{}}}, false)
	call(t, cs, "create_diagram", map[string]any{"path": "arch.excalidraw", "spec": map[string]any{"nodes": []any{}}}, true)
	for _, format := range []string{"summary", "markdown", "mermaid", "excalidraw"} {
		call(t, cs, "read_diagram", map[string]any{"path": "arch.excalidraw", "format": format}, false)
	}
	r := call(t, cs, "search_diagrams", map[string]any{"query": "CAFE"}, false)
	if !strings.Contains(fmtJSON(t, r.StructuredContent), "arch.excalidraw") {
		t.Fatal("search missed accent-folded title")
	}
	call(t, cs, "list_diagrams", map[string]any{}, false)
	git(t, root, "add", "arch.excalidraw")
	git(t, root, "commit", "-m", "initial")
	call(t, cs, "update_diagram", map[string]any{"path": "arch.excalidraw", "ops": []any{map[string]any{"op": "set_title", "label": "New"}}}, false)
	git(t, root, "add", "arch.excalidraw")
	git(t, root, "commit", "-m", "updated")
	call(t, cs, "diagram_history", map[string]any{"path": "arch.excalidraw"}, false)
	cmd := exec.Command("git", "rev-list", "--max-parents=0", "HEAD")
	cmd.Dir = root
	rev, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	call(t, cs, "restore_diagram", map[string]any{"path": "arch.excalidraw", "revision": strings.TrimSpace(string(rev))}, false)
	call(t, cs, "write_diagram", map[string]any{"path": "arch.excalidraw", "excalidraw": "{\"type\":\"excalidraw\",\"elements\":[]}"}, false)
	call(t, cs, "write_diagram", map[string]any{"path": "arch.excalidraw", "excalidraw": "{}"}, true)
	for _, p := range []string{"../outside.excalidraw", "/tmp/outside.excalidraw", "sub/../bad.excalidraw", "bad.txt"} {
		call(t, cs, "read_diagram", map[string]any{"path": p}, true)
	}
	resources, err := cs.ListResources(context.Background(), nil)
	if err != nil || len(resources.Resources) != 1 {
		t.Fatalf("resources: %+v %v", resources, err)
	}
	res, err := cs.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: resources.Resources[0].URI})
	if err != nil || len(res.Contents) != 1 {
		t.Fatalf("resource: %+v %v", res, err)
	}
	if _, err := cs.GetPrompt(context.Background(), &mcp.GetPromptParams{Name: "diagram_architecture"}); err != nil {
		t.Fatal(err)
	}
}
func fmtJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
func TestReadOnlyAndPathSecurity(t *testing.T) {
	root := t.TempDir()
	b, err := NewLocalBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	cs := connect(t, b, true)
	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) != 5 {
		t.Fatalf("read-only tools: %d", len(tools.Tools))
	}
	for _, tool := range tools.Tools {
		if strings.Contains(tool.Name, "write") || strings.Contains(tool.Name, "create") || strings.Contains(tool.Name, "update") || strings.Contains(tool.Name, "restore") {
			t.Fatal(tool.Name)
		}
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.excalidraw"), []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	call(t, cs, "read_diagram", map[string]any{"path": "link/secret.excalidraw"}, true)
}

func TestDefaultEngineIntegration(t *testing.T) {
	b, err := NewLocalBackend(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	srv, client := mcp.NewInMemoryTransports()
	session, err := New(b, DefaultEngine(), false, "test-version").Connect(context.Background(), srv, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(context.Background(), client, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	created := call(t, cs, "create_diagram", map[string]any{"path": "real.excalidraw", "spec": map[string]any{"title": "Architecture", "nodes": []any{map[string]any{"id": "api", "label": "API"}}}}, false)
	for _, want := range []string{filepath.Join(b.root.Name(), "real.excalidraw"), "1 node, 0 arrows", "☰ → Open", "https://yuseferi.github.io/drawchi/", "graph LR", "API"} {
		if !strings.Contains(contentText(t, created), want) {
			t.Errorf("create text missing %q: %s", want, contentText(t, created))
		}
	}
	updated := call(t, cs, "update_diagram", map[string]any{"path": "real.excalidraw", "ops": []any{map[string]any{"op": "relabel", "id": "api", "label": "Service"}}}, false)
	if !strings.Contains(contentText(t, updated), "Service") || !strings.Contains(contentText(t, updated), "graph LR") {
		t.Errorf("update missing Mermaid: %s", contentText(t, updated))
	}
	res := call(t, cs, "read_diagram", map[string]any{"path": "real.excalidraw", "format": "mermaid"}, false)
	if !strings.Contains(fmtJSON(t, res.StructuredContent), "Service") {
		t.Fatal("real diagram update not reflected")
	}
}

func contentText(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	var texts []string
	for _, c := range result.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			texts = append(texts, tc.Text)
		}
	}
	return strings.Join(texts, "\n")
}

func TestToolAnnotationsAndVersion(t *testing.T) {
	b, err := NewLocalBackend(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	cs := connect(t, b, false)
	if got := cs.InitializeResult().ServerInfo.Version; got != "test-version" {
		t.Fatalf("version = %q", got)
	}
	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) != 9 {
		t.Fatalf("got %d tools", len(tools.Tools))
	}
	writes := map[string]bool{"create_diagram": true, "update_diagram": true, "write_diagram": true, "restore_diagram": true}
	for _, tool := range tools.Tools {
		a := tool.Annotations
		if a == nil || a.DestructiveHint == nil || a.ReadOnlyHint == writes[tool.Name] || *a.DestructiveHint != writes[tool.Name] || a.IdempotentHint == writes[tool.Name] {
			t.Errorf("%s: annotations = %+v", tool.Name, a)
		}
		if tool.Name == "read_diagram" && !strings.Contains(tool.Description, "format=mermaid") {
			t.Error("missing mermaid guidance")
		}
		if tool.Name == "write_diagram" && !strings.Contains(tool.Description, "create_diagram or update_diagram") {
			t.Error("missing write guidance")
		}
	}
}

func TestRunMissingTokenStdio(t *testing.T) {
	for _, key := range []string{"DRAWCHI_TOKEN", "DRAWVAULT_TOKEN", "GITHUB_TOKEN", "GH_TOKEN"} {
		t.Setenv(key, "")
	}
	t.Setenv("PATH", t.TempDir()) // Do not consult a real gh login.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	serverIn, clientOut := io.Pipe()
	clientIn, serverOut := io.Pipe()
	var diagnostics strings.Builder
	done := make(chan int, 1)
	go func() {
		done <- Run(ctx, []string{"--repo", "acme/drawings"}, serverIn, serverOut, &diagnostics, "0.8.0")
	}()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, &mcp.IOTransport{Reader: clientIn, Writer: clientOut}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := cs.InitializeResult().ServerInfo.Version; got != "0.8.0" {
		t.Fatalf("version = %q", got)
	}
	for _, tc := range []struct {
		name string
		args any
	}{
		{"list_diagrams", map[string]any{}},
		{"read_diagram", map[string]any{"path": "x.excalidraw"}},
		{"search_diagrams", map[string]any{"query": "x"}},
		{"diagram_history", map[string]any{"path": "x.excalidraw"}},
		{"create_diagram", map[string]any{"path": "x.excalidraw", "spec": map[string]any{"nodes": []any{}}}},
		{"update_diagram", map[string]any{"path": "x.excalidraw", "ops": []any{}}},
		{"restore_diagram", map[string]any{"path": "x.excalidraw", "revision": "abc123"}},
		{"write_diagram", map[string]any{"path": "x.excalidraw", "excalidraw": "{\"type\":\"excalidraw\",\"elements\":[]}"}},
	} {
		res := call(t, cs, tc.name, tc.args, true)
		if got := contentText(t, res); !strings.Contains(got, "Set DRAWCHI_TOKEN or GITHUB_TOKEN") {
			t.Errorf("%s: %s", tc.name, got)
		}
	}
	call(t, cs, "describe_spec_format", map[string]any{}, false)
	_ = cs.Close()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit %d: %s", code, diagnostics.String())
		}
	case <-ctx.Done():
		t.Fatal("server did not exit")
	}
}
