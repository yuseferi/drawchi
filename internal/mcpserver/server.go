// Package mcpserver exposes diagram operations via the Model Context Protocol.
package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/yuseferi/drawvault/internal/diagram"
	"github.com/yuseferi/drawvault/internal/provider"
	"golang.org/x/text/unicode/norm"
)

type DiagramEngine struct {
	Build     func(diagram.Spec) ([]byte, error)
	Summarize func([]byte) (diagram.Summary, error)
	Apply     func([]byte, []diagram.Op) ([]byte, error)
	Validate  func([]byte) error
}

func DefaultEngine() DiagramEngine {
	return DiagramEngine{diagram.Build, diagram.Summarize, diagram.Apply, diagram.Validate}
}

type service struct {
	b Backend
	d DiagramEngine
}
type pathInput struct {
	Path string `json:"path" jsonschema:"Relative .excalidraw path within the configured diagram folder"`
}
type listInput struct {
	Folder string `json:"folder,omitempty" jsonschema:"Optional relative folder to list"`
}
type readInput struct {
	Path   string `json:"path" jsonschema:"Relative .excalidraw path"`
	Format string `json:"format,omitempty" jsonschema:"summary (default), mermaid, markdown, or excalidraw"`
}
type searchInput struct {
	Query string `json:"query" jsonschema:"Text to find in diagram titles and labels, case and accent insensitive"`
}
type createInput struct {
	Path      string       `json:"path" jsonschema:"Relative .excalidraw path"`
	Spec      diagram.Spec `json:"spec"`
	Overwrite bool         `json:"overwrite,omitempty" jsonschema:"Replace an existing diagram only if true"`
}
type updateInput struct {
	Path string       `json:"path"`
	Ops  []diagram.Op `json:"ops"`
}
type writeInput struct {
	Path       string `json:"path"`
	Excalidraw string `json:"excalidraw" jsonschema:"Complete valid Excalidraw JSON document"`
}
type historyInput struct {
	Path  string `json:"path"`
	Limit int    `json:"limit,omitempty" jsonschema:"Maximum revisions, default 20, up to 100"`
}
type restoreInput struct {
	Path     string `json:"path"`
	Revision string `json:"revision" jsonschema:"Historical commit SHA"`
}
type listOutput struct {
	Diagrams []FileInfo `json:"diagrams"`
}
type readOutput struct {
	Path       string           `json:"path"`
	Summary    *diagram.Summary `json:"summary,omitempty"`
	Text       string           `json:"text,omitempty"`
	Excalidraw string           `json:"excalidraw,omitempty"`
}
type searchHit struct {
	Path    string   `json:"path"`
	Title   string   `json:"title,omitempty"`
	Matches []string `json:"matches"`
}
type searchOutput struct {
	Hits []searchHit `json:"hits"`
}
type writeOutput struct {
	Path    string          `json:"path"`
	Summary diagram.Summary `json:"summary"`
	WebURL  string          `json:"webUrl,omitempty"`
	AppURL  string          `json:"appUrl"`
	Note    string          `json:"note"`
	Message string          `json:"-"`
}
type historyOutput struct {
	Revisions []Revision `json:"revisions"`
}
type guideOutput struct {
	Guide   string       `json:"guide"`
	Example diagram.Spec `json:"example"`
}

func text(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}
func register[I, O any](s *mcp.Server, name, description string, annotations *mcp.ToolAnnotations, fn func(context.Context, I) (O, error)) {
	mcp.AddTool(s, &mcp.Tool{Name: name, Description: description, Annotations: annotations}, func(ctx context.Context, _ *mcp.CallToolRequest, in I) (*mcp.CallToolResult, O, error) {
		out, err := fn(ctx, in)
		msg := name + " completed."
		switch v := any(out).(type) {
		case readOutput:
			if v.Text != "" {
				msg = v.Text
			} else if v.Excalidraw != "" {
				msg = v.Excalidraw
			} else if v.Summary != nil {
				msg = v.Summary.Markdown()
			}
		case listOutput:
			msg = fmt.Sprintf("Found %d diagrams.", len(v.Diagrams))
		case searchOutput:
			msg = fmt.Sprintf("Found %d matching diagrams.", len(v.Hits))
		case historyOutput:
			msg = fmt.Sprintf("Found %d revisions.", len(v.Revisions))
		case writeOutput:
			msg = v.Message + "\n\n" + v.Summary.Mermaid()
		case guideOutput:
			msg = v.Guide
		}
		if msg == "" {
			msg = name + " completed."
		}
		return text(msg), out, err
	})
}

// New constructs an MCP server. Pass DefaultEngine() in production or inject a fake in tests.
func New(b Backend, d DiagramEngine, readOnly bool, version string) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "drawvault", Version: version}, nil)
	svc := &service{b, d}
	read := &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: boolPtr(false), IdempotentHint: true}
	write := &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: boolPtr(true), IdempotentHint: false}
	register(s, "list_diagrams", "List available diagrams and their paths before reading or editing; optionally restrict to a relative folder.", read, func(ctx context.Context, in listInput) (listOutput, error) {
		rows, err := b.List(ctx, in.Folder)
		return listOutput{rows}, err
	})
	register(s, "read_diagram", "Inspect an existing diagram. Use format=mermaid for the cheapest compact graphical view; summary is the default, markdown is readable prose, and excalidraw returns full raw JSON only when needed.", read, svc.read)
	register(s, "search_diagrams", "Find diagrams by title, node labels, arrow labels or free text, ignoring case and accents; then use read_diagram to inspect a match.", read, svc.search)
	register(s, "diagram_history", "Find historical revisions before restore_diagram; local history requires a git repository.", read, func(ctx context.Context, in historyInput) (historyOutput, error) {
		rows, err := b.History(ctx, in.Path, in.Limit)
		return historyOutput{rows}, err
	})
	register(s, "describe_spec_format", "Learn the structural Spec format and see an example before using create_diagram.", read, func(_ context.Context, _ struct{}) (guideOutput, error) {
		return guideOutput{Guide: "Use unique node IDs, labels, optional shapes and colors. Connect IDs with edges; direction is LR or TB. Optional groups contain nodes by group ID.", Example: diagram.Spec{Title: "Service architecture", Direction: "LR", Nodes: []diagram.Node{{ID: "client", Label: "Client", Shape: "rectangle", Color: "blue"}, {ID: "api", Label: "API", Color: "green"}}, Edges: []diagram.Edge{{From: "client", To: "api", Label: "HTTPS"}}}}, nil
	})
	if !readOnly {
		register(s, "create_diagram", "Prefer this tool to create a diagram from a structural Spec; use describe_spec_format for guidance. Existing files are refused unless overwrite is true, which replaces their contents.", write, svc.create)
		register(s, "update_diagram", "Prefer this tool for structural edits to an existing drawing; inspect with read_diagram first. Operations preserve untouched content but may remove or replace elements.", write, svc.update)
		register(s, "write_diagram", "Replace or create a drawing from complete raw Excalidraw JSON. Prefer create_diagram or update_diagram unless you already have a full scene that must be written unchanged.", write, svc.write)
		register(s, "restore_diagram", "Replace the current drawing with a historical revision as a new, conflict-checked version. Use diagram_history to find revisions; this does not rewrite git history.", write, svc.restore)
	}
	const mime = "application/vnd.excalidraw+json"
	s.AddResourceTemplate(&mcp.ResourceTemplate{Name: "diagram", URITemplate: "drawvault://diagram/{+path}", MIMEType: mime, Description: "Raw Excalidraw diagram"}, func(ctx context.Context, r *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return svc.resource(ctx, r.Params.URI)
	})
	s.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if method == "resources/list" {
				rows, err := b.List(ctx, "")
				if err != nil {
					return nil, err
				}
				out := &mcp.ListResourcesResult{Resources: []*mcp.Resource{}}
				for _, row := range rows {
					u := url.URL{Scheme: "drawvault", Host: "diagram", Path: "/" + row.Path}
					out.Resources = append(out.Resources, &mcp.Resource{Name: row.Name, URI: u.String(), MIMEType: mime, Size: row.Size})
				}
				return out, nil
			}
			if method == "resources/read" {
				r, ok := req.(*mcp.ReadResourceRequest)
				if ok {
					return svc.resource(ctx, r.Params.URI)
				}
			}
			return next(ctx, method, req)
		}
	})
	s.AddPrompt(&mcp.Prompt{Name: "diagram_architecture", Description: "Inspect a codebase and create an architecture diagram."}, func(context.Context, *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		return &mcp.GetPromptResult{Messages: []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: "Inspect this codebase and create an architecture diagram with create_diagram. Identify the main components, data flows and external dependencies; use describe_spec_format first if needed."}}}}, nil
	})
	return s
}
func boolPtr(v bool) *bool { return &v }
func (s *service) resource(ctx context.Context, uri string) (*mcp.ReadResourceResult, error) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "drawvault" || u.Host != "diagram" || u.RawQuery != "" || u.Fragment != "" {
		return nil, mcp.ResourceNotFoundError(uri)
	}
	f, err := s.b.Read(ctx, strings.TrimPrefix(u.Path, "/"))
	if err != nil {
		return nil, err
	}
	return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: "application/vnd.excalidraw+json", Text: string(f.Data)}}}, nil
}
func (s *service) read(ctx context.Context, in readInput) (readOutput, error) {
	if in.Format != "" && in.Format != "summary" && in.Format != "mermaid" && in.Format != "markdown" && in.Format != "excalidraw" {
		return readOutput{}, errors.New("invalid format")
	}
	f, err := s.b.Read(ctx, in.Path)
	if err != nil {
		return readOutput{}, err
	}
	out := readOutput{Path: in.Path}
	if in.Format == "excalidraw" {
		out.Excalidraw = string(f.Data)
		return out, nil
	}
	sum, err := s.d.Summarize(f.Data)
	if err != nil {
		return out, err
	}
	out.Summary = &sum
	if in.Format == "mermaid" {
		out.Text = sum.Mermaid()
	}
	if in.Format == "markdown" {
		out.Text = sum.Markdown()
	}
	return out, nil
}
func fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
func (s *service) search(ctx context.Context, in searchInput) (searchOutput, error) {
	q := fold(strings.TrimSpace(in.Query))
	if q == "" {
		return searchOutput{}, errors.New("query is required")
	}
	rows, err := s.b.List(ctx, "")
	if err != nil {
		return searchOutput{}, err
	}
	out := searchOutput{Hits: []searchHit{}}
	for _, row := range rows {
		f, err := s.b.Read(ctx, row.Path)
		if err != nil {
			return out, err
		}
		sum, err := s.d.Summarize(f.Data)
		if err != nil {
			return out, fmt.Errorf("%s: %w", row.Path, err)
		}
		values := []string{sum.Title}
		for _, n := range sum.Nodes {
			values = append(values, n.Label)
		}
		for _, e := range sum.Edges {
			values = append(values, e.Label)
		}
		values = append(values, sum.FreeText...)
		hit := searchHit{Path: row.Path, Title: sum.Title, Matches: []string{}}
		for _, v := range values {
			if v != "" && strings.Contains(fold(v), q) {
				hit.Matches = append(hit.Matches, v)
			}
		}
		if len(hit.Matches) > 0 {
			out.Hits = append(out.Hits, hit)
		}
	}
	return out, nil
}
func missing(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, provider.ErrNotFound)
}
func (s *service) result(p string, f File) (writeOutput, error) {
	sum, err := s.d.Summarize(f.Data)
	const appURL = "https://yuseferi.github.io/drawvault/"
	out := writeOutput{Path: p, Summary: sum, WebURL: f.URL, AppURL: appURL}
	switch b := s.b.(type) {
	case *GitHubBackend:
		out.Note = "In drawvault, open the Library in the sidebar to import it."
		out.Message = fmt.Sprintf("Committed %s to %s/%s@%s: %s. %s", path.Join(b.loc.Path, p), b.loc.Owner, b.loc.Repo, b.loc.Branch, f.URL, out.Note)
	case *LocalBackend:
		out.Note = "Open it in drawvault (" + appURL + ") with ☰ → Open, or in any Excalidraw editor."
		out.Message = fmt.Sprintf("Saved %s (%s, %s). %s", filepath.Join(b.root.Name(), filepath.FromSlash(p)), counted(len(sum.Nodes), "node"), counted(len(sum.Edges), "arrow"), out.Note)
	default:
		out.Note = "Open it in drawvault (" + appURL + "), or in any Excalidraw editor."
		out.Message = fmt.Sprintf("Saved %s (%s, %s). %s", p, counted(len(sum.Nodes), "node"), counted(len(sum.Edges), "arrow"), out.Note)
	}
	return out, err
}

func counted(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", n, noun)
}
func (s *service) create(ctx context.Context, in createInput) (writeOutput, error) {
	old, err := s.b.Read(ctx, in.Path)
	if err != nil && !missing(err) {
		return writeOutput{}, err
	}
	if err == nil && !in.Overwrite {
		return writeOutput{}, errors.New("drawing already exists")
	}
	data, err := s.d.Build(in.Spec)
	if err != nil {
		return writeOutput{}, err
	}
	if err = s.d.Validate(data); err != nil {
		return writeOutput{}, err
	}
	f, err := s.b.Write(ctx, in.Path, data, old.Revision, "create", in.Overwrite)
	if err != nil {
		return writeOutput{}, err
	}
	return s.result(in.Path, f)
}
func (s *service) update(ctx context.Context, in updateInput) (writeOutput, error) {
	old, err := s.b.Read(ctx, in.Path)
	if err != nil {
		return writeOutput{}, err
	}
	data, err := s.d.Apply(old.Data, in.Ops)
	if err != nil {
		return writeOutput{}, err
	}
	if err = s.d.Validate(data); err != nil {
		return writeOutput{}, err
	}
	f, err := s.b.Write(ctx, in.Path, data, old.Revision, "update", true)
	if err != nil {
		return writeOutput{}, err
	}
	return s.result(in.Path, f)
}
func (s *service) write(ctx context.Context, in writeInput) (writeOutput, error) {
	data := []byte(in.Excalidraw)
	if err := s.d.Validate(data); err != nil {
		return writeOutput{}, err
	}
	old, err := s.b.Read(ctx, in.Path)
	if err != nil && !missing(err) {
		return writeOutput{}, err
	}
	f, err := s.b.Write(ctx, in.Path, data, old.Revision, "write", true)
	if err != nil {
		return writeOutput{}, err
	}
	return s.result(in.Path, f)
}
func (s *service) restore(ctx context.Context, in restoreInput) (writeOutput, error) {
	old, err := s.b.Read(ctx, in.Path)
	if err != nil {
		return writeOutput{}, err
	}
	data, err := s.b.ReadRevision(ctx, in.Path, in.Revision)
	if err != nil {
		return writeOutput{}, err
	}
	if err = s.d.Validate(data); err != nil {
		return writeOutput{}, err
	}
	f, err := s.b.Write(ctx, in.Path, data, old.Revision, "restore", true)
	if err != nil {
		return writeOutput{}, err
	}
	return s.result(in.Path, f)
}
