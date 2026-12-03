package cli

import (
	"context"
	"fmt"

	"github.com/yuseferi/drawchi/internal/provider"
)

func (a *app) runDrive(ctx context.Context, o options, cmd string, rest []string) int {
	token, err := a.googleAccessToken(ctx, o)
	if err != nil {
		fmt.Fprintln(a.err, err)
		return 1
	}
	folder := o.folder
	if folder == "" {
		folder = "root"
	}
	loc := provider.Location{Provider: "gdrive", FolderID: folder}
	cred := provider.Credentials{Token: token}
	a.client = a.gdrive
	if cmd == "check" {
		return a.checkDrive(ctx, cred, loc, o.json)
	}
	root := "."
	if cmd == "pull" && len(rest) == 1 {
		root = rest[0]
	}
	var code int
	switch cmd {
	case "ls":
		code, err = a.list(ctx, cred, loc, o.json)
	case "pull":
		code, err = a.pull(ctx, cred, loc, root, o.force)
	case "push":
		code, err = a.push(ctx, cred, loc, root, rest, o.force)
	case "status":
		code, err = a.status(ctx, cred, loc, root, o.json)
	case "history":
		code, err = a.history(ctx, cred, loc, rest[0], o.json)
	case "restore":
		code, err = a.restore(ctx, cred, loc, root, rest[0], rest[1])
	}
	if err != nil {
		fmt.Fprintln(a.err, err)
		if code == 0 {
			code = 1
		}
	}
	return code
}

func (a *app) checkDrive(ctx context.Context, cred provider.Credentials, loc provider.Location, asJSON bool) int {
	email, _, _, err := a.gdrive.About(ctx, cred.Token)
	if err != nil {
		fmt.Fprintln(a.err, err)
		return 1
	}
	entries, err := a.gdrive.List(ctx, cred, loc)
	if err != nil {
		fmt.Fprintln(a.err, err)
		return 1
	}
	if asJSON {
		if err := outputJSON(a.out, map[string]any{"ok": true, "provider": "gdrive", "account": email, "folderId": loc.FolderID, "drawings": len(entries)}); err != nil {
			fmt.Fprintln(a.err, err)
			return 1
		}
	} else {
		fmt.Fprintf(a.out, "token: pass: %s\n", email)
		fmt.Fprintf(a.out, "folder: pass: %s (%d drawings)\n", loc.FolderID, len(entries))
	}
	return 0
}
