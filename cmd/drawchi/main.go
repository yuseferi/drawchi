package main

import (
	"context"
	"os"

	"github.com/yuseferi/drawchi/internal/cli"
	"github.com/yuseferi/drawchi/internal/mcpserver"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		os.Exit(mcpserver.RunStdio(context.Background(), os.Args[2:], version))
	}
	os.Exit(cli.Run(context.Background(), os.Args[1:], os.Stdout, os.Stderr, version))
}
