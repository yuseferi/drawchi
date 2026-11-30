package workspace

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/yuseferi/drawchi/internal/provider"
	"github.com/yuseferi/drawchi/internal/session"
)

type Revision struct {
	ID        string `json:"id"`
	CreatedAt string `json:"createdAt"`
	Author    string `json:"author"`
	Message   string `json:"message"`
	Size      int64  `json:"size"`
	WebURL    string `json:"webUrl"`
	Current   bool   `json:"current"`
}
type RevisionContent struct {
	Revision  Revision `json:"revision"`
	SceneJSON string   `json:"sceneJSON"`
	Tags      []string `json:"tags"`
}

func (w *Workspace) ListHistory(ctx context.Context, id string) ([]Revision, error) {
	s, err := w.Sessions.Load(id)
	if err != nil {
		return nil, err
	}
	out := []Revision{}
	if s.Location.Provider == "browser" || s.Location.Rev == "" || (s.Location.Provider == "github" && s.Location.Path == "") || (s.Location.Provider == "gdrive" && s.Location.FileID == "") {
		return out, nil
	}
	p, c, err := w.backend(ctx, &s.Location)
	if err != nil {
		return nil, err
	}
	h, ok := p.(provider.Historian)
	if !ok {
		return nil, invalid("provider does not support history")
	}
	revisions, err := h.History(ctx, c, s.Location, 50)
	w.observe(s.Location, c, err)
	if err != nil {
		return nil, err
	}
	// Mark the revision the session was last synced to as current. GitHub history lists
	// commits while the session stores the file's blob SHA, so compare the newest revision's
	// content hash with that SHA (one extra read). Drive revisions don't map to the stored
	// file version, so nothing is marked there rather than guessing.
	currentIndex := -1
	if len(revisions) > 0 && s.Location.Provider == "github" && (s.SyncStatus == "synced" || s.SyncStatus == "modified") {
		if data, e := h.ReadRevision(ctx, c, s.Location, revisions[0].ID); e == nil && gitBlobSHA(data) == s.Location.Rev {
			currentIndex = 0
		}
	}
	for i, r := range revisions {
		if i == 50 {
			break
		}
		out = append(out, Revision{r.ID, r.CreatedAt, r.Author, r.Message, r.Size, r.WebURL, i == currentIndex})
	}
	return out, nil
}

func (w *Workspace) loadRevision(ctx context.Context, s session.Session, revisionID string) (RevisionContent, error) {
	if revisionID == "" || s.Location.Provider == "browser" || s.Location.Rev == "" || (s.Location.Provider == "github" && s.Location.Path == "") || (s.Location.Provider == "gdrive" && s.Location.FileID == "") {
		return RevisionContent{}, invalid("revision unavailable")
	}
	if s.Location.Encrypted {
		if err := w.Accounts.Vault.RequireUnlocked(); err != nil {
			return RevisionContent{}, err
		}
	}
	list, err := w.ListHistory(ctx, s.ID)
	if err != nil {
		return RevisionContent{}, err
	}
	revision := Revision{ID: revisionID}
	for _, r := range list {
		if r.ID == revisionID {
			revision = r
			break
		}
	}
	p, c, err := w.backend(ctx, &s.Location)
	if err != nil {
		return RevisionContent{}, err
	}
	h, ok := p.(provider.Historian)
	if !ok {
		return RevisionContent{}, invalid("provider does not support history")
	}
	data, err := h.ReadRevision(ctx, c, s.Location, revisionID)
	w.observe(s.Location, c, err)
	if err != nil {
		return RevisionContent{}, err
	}
	if s.Location.Encrypted {
		data, err = w.Accounts.Vault.Open(data)
		if err != nil {
			return RevisionContent{}, err
		}
	}
	tags, err := session.SceneTags(data)
	if err != nil {
		return RevisionContent{}, err
	}
	var doc map[string]json.RawMessage
	if err = json.Unmarshal(data, &doc); err != nil {
		return RevisionContent{}, err
	}
	if doc == nil {
		return RevisionContent{}, fmt.Errorf("invalid scene")
	}
	delete(doc, "drawchi")
	delete(doc, "drawvault")
	delete(doc, "goexcali")
	scene, err := json.Marshal(doc)
	if err != nil {
		return RevisionContent{}, err
	}
	return RevisionContent{Revision: revision, SceneJSON: string(scene), Tags: tags}, nil
}

func (w *Workspace) LoadRevision(ctx context.Context, id, revisionID string) (RevisionContent, error) {
	s, err := w.Sessions.Load(id)
	if err != nil {
		return RevisionContent{}, err
	}
	return w.loadRevision(ctx, s, revisionID)
}

func (w *Workspace) RestoreRevision(ctx context.Context, id, revisionID string) (session.Session, error) {
	s, err := w.Sessions.Load(id)
	if err != nil {
		return session.Session{}, err
	}
	r, err := w.loadRevision(ctx, s, revisionID)
	if err != nil {
		return session.Session{}, err
	}
	return w.Sessions.RestoreRevision(id, s.Location, r.SceneJSON, r.Tags)
}

func (w *Workspace) WritePreview(ctx context.Context, id, format, encoded string) (map[string]string, error) {
	s, err := w.Sessions.Load(id)
	if err != nil {
		return nil, err
	}
	if s.Location.Encrypted {
		return nil, invalid("encrypted locations cannot have previews")
	}
	if s.Location.Provider == "browser" {
		return nil, invalid("browser sessions have no remote preview")
	}
	mime := ""
	switch format {
	case "svg":
		mime = "image/svg+xml"
	case "png":
		mime = "image/png"
	default:
		return nil, invalid("invalid preview format")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, invalid("invalid preview data")
	}
	p, c, err := w.backend(ctx, &s.Location)
	if err != nil {
		return nil, err
	}
	sibling, ok := p.(provider.SiblingWriter)
	if !ok {
		return nil, invalid("provider does not support previews")
	}
	link, err := sibling.WriteSibling(ctx, c, s.Location, "."+format, data, mime, "chore(diagram): preview for "+s.Title+" via drawchi")
	w.observe(s.Location, c, err)
	if err != nil {
		return nil, err
	}
	return map[string]string{"webUrl": link}, nil
}

// gitBlobSHA is the SHA-1 Git assigns to a file's content ("blob <size>\x00<data>").
func gitBlobSHA(data []byte) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(data))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}
