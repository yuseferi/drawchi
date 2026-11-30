package mcpserver

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Run starts an MCP server. Diagnostics go to errOut; stdio protocol uses in and out.
func Run(ctx context.Context, args []string, in io.ReadCloser, out io.WriteCloser, errOut io.Writer, version string) int {
	fs := flag.NewFlagSet("drawvault mcp", flag.ContinueOnError)
	fs.SetOutput(errOut)
	local := fs.String("local", "", "Local drawings directory (default ./diagrams)")
	repo := fs.String("repo", "", "GitHub owner/repo")
	branch := fs.String("branch", "", "GitHub branch")
	dir := fs.String("dir", "diagrams", "GitHub directory")
	readOnly := fs.Bool("read-only", false, "Disable write tools")
	addr := fs.String("http", "", "Serve streamable HTTP, e.g. :8080")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(errOut, "mcp takes no positional arguments")
		return 2
	}
	if *repo != "" && *local != "" {
		fmt.Fprintln(errOut, "--repo and --local are mutually exclusive")
		return 2
	}
	if *repo == "" && (*branch != "" || *dir != "diagrams") {
		fmt.Fprintln(errOut, "--branch and --dir require --repo")
		return 2
	}
	var b Backend
	if *repo != "" {
		gh, err := NewGitHubBackend(ctx, *repo, *branch, *dir)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		b = gh
	} else {
		if *local == "" {
			*local = "diagrams"
		}
		localBackend, err := NewLocalBackend(*local)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		defer localBackend.Close()
		b = localBackend
	}
	s := New(b, DefaultEngine(), *readOnly, version)
	if *addr == "" {
		if err := s.Run(ctx, &mcp.IOTransport{Reader: in, Writer: out}); err != nil && !errors.Is(err, context.Canceled) {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	}
	address := *addr
	if strings.HasPrefix(address, ":") {
		address = "127.0.0.1" + address
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil || host != "localhost" && (net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback()) {
		fmt.Fprintln(errOut, "--http must bind to a loopback address; HTTP has no authentication")
		return 2
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, nil)
	server := &http.Server{Handler: http.NewCrossOriginProtection().Handler(h), ReadHeaderTimeout: 10 * time.Second}
	go func() { <-ctx.Done(); _ = server.Close() }()
	fmt.Fprintf(errOut, "drawvault MCP listening on %s\n", listener.Addr())
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

// RunStdio starts the server using the process's standard streams.
func RunStdio(ctx context.Context, args []string, version string) int {
	return Run(ctx, args, os.Stdin, os.Stdout, os.Stderr, version)
}
