package main

import (
	"context"
	"os"

	"github.com/yuseferi/drawvault/internal/cli"
	"github.com/yuseferi/drawvault/internal/mcpserver"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		os.Exit(mcpserver.RunStdio(context.Background(), os.Args[2:], version))
	}
	os.Exit(cli.Run(context.Background(), os.Args[1:], os.Stdout, os.Stderr, version))
}
