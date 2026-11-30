// Package provider defines the storage-provider contract shared by the GitHub and
// Google Drive backends. The session layer talks only to this interface.
package provider

import (
	"context"
	"errors"
)

// Location mirrors the Location type in web/src/types/drawvault.d.ts. Fields not
// relevant to a provider are "".
type Location struct {
	Provider   string `json:"provider"` // "browser" | "github" | "gdrive"
	AccountID  string `json:"accountId"`
	Owner      string `json:"owner"`
	Repo       string `json:"repo"`
	Branch     string `json:"branch"`
	Path       string `json:"path"`
	FileID     string `json:"fileId"`
	FolderID   string `json:"folderId"`
	FolderName string `json:"folderName"`
	Name       string `json:"name"`
	Encrypted  bool   `json:"encrypted"`
	Rev        string `json:"rev"`
	WebURL     string `json:"webUrl"`
	Label      string `json:"label"`
}

// Entry is a remote .excalidraw file found by List.
type Entry struct {
	Name       string
	Location   Location // file location; Rev is the current remote revision
	Size       int64
	ModifiedAt string // RFC3339 or ""
}

// File is the result of Read.
type File struct {
	Data       []byte
	Location   Location // resolved (branch filled, fileId/rev/webUrl current)
	ModifiedAt string
}

// WriteResult is the result of a successful Write.
type WriteResult struct {
	Location  Location // updated: Rev = new revision, FileID set for new gdrive files, WebURL set
	CommitURL string   // github only
}

// Credentials are resolved by the caller (account store) and passed per call.
type Credentials struct {
	Token string
}

// Provider is implemented by internal/github and internal/gdrive.
type Provider interface {
	Kind() string

	// Read fetches the file at loc. ErrNotFound if it does not exist.
	Read(ctx context.Context, cred Credentials, loc Location) (File, error)

	// Write stores data at loc.
	//   baseRev == ""  -> create; if the file already exists, return *ConflictError (never overwrite).
	//   baseRev != ""  -> update only if the current remote revision == baseRev, else *ConflictError.
	//   force == true  -> overwrite whatever is there (used by resolveConflict keepMine); baseRev ignored.
	// message is the commit message (github) and ignored by gdrive.
	Write(ctx context.Context, cred Credentials, loc Location, data []byte, baseRev string, force bool, message string) (WriteResult, error)

	// List returns .excalidraw files directly inside the folder location
	// (github: Owner/Repo/Branch/Path=folder; gdrive: FolderID, or "" = all files visible to the app).
	List(ctx context.Context, cred Credentials, folder Location) ([]Entry, error)
}

// Revision is one historical version of a file.
type Revision struct {
	ID        string
	CreatedAt string
	Author    string
	Message   string
	Size      int64
	WebURL    string
}

// Historian is implemented by providers that can list and read past versions of a file.
// Both github and gdrive implement it.
type Historian interface {
	// History returns up to limit revisions of the file at loc, newest first.
	History(ctx context.Context, cred Credentials, loc Location, limit int) ([]Revision, error)
	// ReadRevision returns the file content at revision id.
	ReadRevision(ctx context.Context, cred Credentials, loc Location, id string) ([]byte, error)
}

// SiblingWriter writes a derived file (e.g. a preview image) next to loc's file,
// replacing its extension with ext (".svg", ".png"). Always overwrites.
// Returns the sibling's web URL.
type SiblingWriter interface {
	WriteSibling(ctx context.Context, cred Credentials, loc Location, ext string, data []byte, mimeType string, message string) (webURL string, err error)
}

// ConflictError is returned by Write when the remote changed since baseRev.
type ConflictError struct {
	RemoteRev        string
	RemoteModifiedAt string
	RemoteWebURL     string
}

func (e *ConflictError) Error() string {
	return "the remote file changed since it was last synced"
}

// Classified errors. Providers wrap them (fmt.Errorf("...: %w", ErrX)) with a
// human-readable message; the bridge maps them to Result.code.
var (
	ErrAuthRequired  = errors.New("auth_required")
	ErrNotFound      = errors.New("not_found")
	ErrForbidden     = errors.New("forbidden")
	ErrRateLimited   = errors.New("rate_limited")
	ErrNetwork       = errors.New("network")
	ErrInvalidInput  = errors.New("invalid_input")
	ErrLocked        = errors.New("locked")
	ErrBadPassphrase = errors.New("bad_passphrase")
)

// Code maps an error to the Result.code string used by the bridge.
func Code(err error) string {
	var ce *ConflictError
	switch {
	case err == nil:
		return ""
	case errors.As(err, &ce):
		return ""
	case errors.Is(err, ErrAuthRequired):
		return "auth_required"
	case errors.Is(err, ErrNotFound):
		return "not_found"
	case errors.Is(err, ErrForbidden):
		return "forbidden"
	case errors.Is(err, ErrRateLimited):
		return "rate_limited"
	case errors.Is(err, ErrNetwork):
		return "network"
	case errors.Is(err, ErrInvalidInput):
		return "invalid_input"
	case errors.Is(err, ErrLocked):
		return "locked"
	case errors.Is(err, ErrBadPassphrase):
		return "bad_passphrase"
	}
	return ""
}
