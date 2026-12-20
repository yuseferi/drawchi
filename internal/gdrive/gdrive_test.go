package gdrive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/yuseferi/drawchi/internal/httpclient"
	"github.com/yuseferi/drawchi/internal/provider"
)

var ctx = context.Background()
var cred = provider.Credentials{Token: "test-token"}

func testClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("authorization = %q", got)
		}
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL+"/drive/v3/", srv.URL+"/upload/drive/v3/", httpclient.NewWithHTTP(srv.Client()))
}

func respond(t *testing.T, w http.ResponseWriter, value any) {
	t.Helper()
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Error(err)
	}
}

func TestNewAndAbout(t *testing.T) {
	defaults := New("", "", nil)
	if defaults.apiBase != defaultAPI || defaults.uploadBase != defaultUpload || defaults.hc == nil || defaults.Kind() != "gdrive" {
		t.Fatalf("unexpected defaults: %+v", defaults)
	}
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/drive/v3/about" || r.URL.Query().Get("fields") != "user(emailAddress,displayName,photoLink)" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
		}
		io.WriteString(w, `{"user":{"emailAddress":"alice@example.com","displayName":"Alice","photoLink":"https://photo"}}`)
	})
	email, name, photo, err := c.About(ctx, cred.Token)
	if err != nil || email != "alice@example.com" || name != "Alice" || photo != "https://photo" {
		t.Fatalf("About = %q %q %q %v", email, name, photo, err)
	}
}

func TestRead(t *testing.T) {
	for _, trashed := range []bool{false, true} {
		t.Run(fmt.Sprintf("trashed=%v", trashed), func(t *testing.T) {
			calls := 0
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != "GET" || r.URL.Path != "/drive/v3/files/file-id" {
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
				}
				if r.URL.Query().Get("alt") == "media" {
					io.WriteString(w, "drawing data")
					return
				}
				if r.URL.Query().Get("fields") != fileFields+",trashed" {
					t.Errorf("metadata fields = %s", r.URL.RawQuery)
				}
				respond(t, w, map[string]any{"id": "file-id", "name": "drawing.excalidraw", "version": "22", "headRevisionId": "rev-22", "modifiedTime": "2026-01-02T03:04:05Z", "webViewLink": "https://drive/file", "parents": []string{"folder"}, "trashed": trashed})
			})
			f, err := c.Read(ctx, cred, provider.Location{AccountID: "account", FileID: "file-id"})
			if trashed {
				if provider.Code(err) != "not_found" || calls != 1 {
					t.Fatalf("trashed: error=%v calls=%d", err, calls)
				}
				return
			}
			if err != nil || calls != 3 || string(f.Data) != "drawing data" || f.ModifiedAt != "2026-01-02T03:04:05Z" || f.Location != (provider.Location{Provider: "gdrive", AccountID: "account", FileID: "file-id", FolderID: "folder", Name: "drawing.excalidraw", Rev: "head:rev-22", WebURL: "https://drive/file"}) {
				t.Fatalf("Read = %+v, %v; calls=%d", f, err, calls)
			}
		})
	}
	c := New("", "", nil)
	if _, err := c.Read(ctx, cred, provider.Location{}); provider.Code(err) != "invalid_input" {
		t.Fatalf("missing ID: %v", err)
	}
}

func TestCreateMultipart(t *testing.T) {
	for _, folder := range []string{"folder", ""} {
		t.Run("folder="+folder, func(t *testing.T) {
			wantFolder := folder
			if folder == "" {
				wantFolder = "root"
			}
			calls := 0
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls++
				switch r.Method {
				case "GET":
					if r.URL.Path != "/drive/v3/files" || r.URL.Query().Get("q") != "name = 'test.excalidraw' and '"+wantFolder+"' in parents and trashed = false" || r.URL.Query().Get("fields") != "files(id,version,headRevisionId,modifiedTime,webViewLink)" {
						t.Errorf("bad search %s", r.URL)
					}
					io.WriteString(w, `{"files":[]}`)
				case "POST":
					if r.URL.Path != "/upload/drive/v3/files" || r.URL.Query().Get("uploadType") != "multipart" || r.URL.Query().Get("fields") != fileFields {
						t.Errorf("bad upload %s", r.URL)
					}
					mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
					if err != nil || mediaType != "multipart/related" || params["boundary"] == "" {
						t.Fatalf("content type = %q, %v", r.Header.Get("Content-Type"), err)
					}
					mr := multipart.NewReader(r.Body, params["boundary"])
					part, err := mr.NextPart()
					if err != nil || part.Header.Get("Content-Type") != "application/json; charset=UTF-8" {
						t.Fatalf("metadata part: %v", err)
					}
					var metadata map[string]any
					if err := json.NewDecoder(part).Decode(&metadata); err != nil {
						t.Fatal(err)
					}
					want := map[string]any{"name": "test.excalidraw", "mimeType": mimeType, "parents": []any{wantFolder}}
					if !reflect.DeepEqual(metadata, want) {
						t.Errorf("metadata = %#v", metadata)
					}
					part, err = mr.NextPart()
					if err != nil || part.Header.Get("Content-Type") != mimeType {
						t.Fatalf("media part: %v", err)
					}
					data, err := io.ReadAll(part)
					if err != nil || string(data) != `{"drawing":true}` {
						t.Errorf("media = %q, %v", data, err)
					}
					if _, err := mr.NextPart(); err != io.EOF {
						t.Errorf("expected end of multipart, got %v", err)
					}
					respond(t, w, map[string]any{"id": "new-id", "name": "test.excalidraw", "version": "1", "webViewLink": "https://new", "parents": []string{wantFolder}})
				default:
					t.Errorf("unexpected method %s", r.Method)
				}
			})
			loc := provider.Location{AccountID: "account", FolderID: folder, Name: "test.excalidraw"}
			got, err := c.Write(ctx, cred, loc, []byte(`{"drawing":true}`), "", false, "ignored")
			want := provider.Location{Provider: "gdrive", AccountID: "account", FolderID: wantFolder, Name: "test.excalidraw", FileID: "new-id", Rev: "1", WebURL: "https://new"}
			if err != nil || got.Location != want || calls != 2 {
				t.Fatalf("Write = %+v, %v, calls=%d", got, err, calls)
			}
		})
	}
}

func TestWriteExisting(t *testing.T) {
	tests := []struct {
		name, id, base  string
		force, conflict bool
	}{
		{"create conflict", "", "", false, true},
		{"create force", "", "", true, false},
		{"update", "id", "7", false, false},
		{"stale", "id", "6", false, true},
		{"empty base", "id", "", false, true},
		{"force update", "id", "6", true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gets, patches := 0, 0
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.Method {
				case "GET":
					gets++
					if tt.id == "" {
						io.WriteString(w, `{"files":[{"id":"id","version":"7","modifiedTime":"when","webViewLink":"https://old"}]}`)
					} else {
						if r.URL.Path != "/drive/v3/files/id" || r.URL.Query().Get("fields") != fileFields+",trashed" {
							t.Errorf("metadata request = %s", r.URL)
						}
						io.WriteString(w, `{"id":"id","name":"test.excalidraw","version":"7","modifiedTime":"when","webViewLink":"https://old","parents":["folder"]}`)
					}
				case "PATCH":
					patches++
					data, _ := io.ReadAll(r.Body)
					if r.URL.Path != "/upload/drive/v3/files/id" || r.URL.Query().Get("uploadType") != "media" || r.URL.Query().Get("fields") != fileFields || r.Header.Get("Content-Type") != mimeType || string(data) != "new data" {
						t.Errorf("bad PATCH: %s, %q", r.URL, data)
					}
					io.WriteString(w, `{"id":"id","name":"test.excalidraw","version":"8","webViewLink":"https://new","parents":["folder"]}`)
				default:
					t.Errorf("unexpected %s", r.Method)
				}
			})
			got, err := c.Write(ctx, cred, provider.Location{AccountID: "account", FileID: tt.id, FolderID: "folder", Name: "test.excalidraw"}, []byte("new data"), tt.base, tt.force, "")
			if tt.conflict {
				var conflict *provider.ConflictError
				if !errors.As(err, &conflict) || conflict.RemoteRev != "7" || conflict.RemoteModifiedAt != "when" || conflict.RemoteWebURL != "https://old" || patches != 0 {
					t.Fatalf("conflict=%+v err=%v patches=%d", conflict, err, patches)
				}
			} else {
				want := provider.Location{Provider: "gdrive", AccountID: "account", FileID: "id", FolderID: "folder", Name: "test.excalidraw", Rev: "8", WebURL: "https://new"}
				if err != nil || got.Location != want || patches != 1 {
					t.Fatalf("result=%+v err=%v patches=%d", got, err, patches)
				}
			}
			if gets != 1 {
				t.Errorf("GETs = %d", gets)
			}
		})
	}
}

func TestListPaginationAndFiltering(t *testing.T) {
	for _, folder := range []string{"folder", ""} {
		t.Run("folder="+folder, func(t *testing.T) {
			calls := 0
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls++
				wantQ := "trashed = false and name contains '.excalidraw'"
				if folder != "" {
					wantQ += " and 'folder' in parents"
				}
				q := r.URL.Query()
				if r.Method != "GET" || r.URL.Path != "/drive/v3/files" || q.Get("q") != wantQ || q.Get("pageSize") != "100" || q.Get("fields") != "nextPageToken,files(id,name,version,headRevisionId,size,modifiedTime,webViewLink,parents)" {
					t.Errorf("bad list request %s", r.URL)
				}
				if calls == 1 && q.Get("pageToken") != "" || calls == 2 && q.Get("pageToken") != "next" {
					t.Errorf("bad pageToken %q", q.Get("pageToken"))
				}
				if calls == 1 {
					io.WriteString(w, `{"nextPageToken":"next","files":[{"id":"1","name":"one.excalidraw","version":"2","headRevisionId":"rev-one","size":"123","modifiedTime":"when","webViewLink":"https://one","parents":["folder"]},{"id":"no","name":"bad.excalidraw.bak"}]}`)
				} else {
					io.WriteString(w, `{"files":[{"id":"2","name":"two.excalidraw","version":"3","size":"4","parents":["other"]},{"id":"3","name":"secret.excalidraw.enc","version":"4","headRevisionId":"rev-secret"}]}`)
				}
			})
			got, err := c.List(ctx, cred, provider.Location{AccountID: "account", FolderID: folder})
			want := []provider.Entry{
				{Name: "one.excalidraw", Size: 123, ModifiedAt: "when", Location: provider.Location{Provider: "gdrive", AccountID: "account", FileID: "1", FolderID: "folder", Name: "one.excalidraw", Rev: "head:rev-one", WebURL: "https://one"}},
				{Name: "two.excalidraw", Size: 4, Location: provider.Location{Provider: "gdrive", AccountID: "account", FileID: "2", FolderID: "other", Name: "two.excalidraw", Rev: "3"}},
				{Name: "secret.excalidraw.enc", Location: provider.Location{Provider: "gdrive", AccountID: "account", FileID: "3", Name: "secret.excalidraw.enc", Rev: "head:rev-secret", Encrypted: true}},
			}
			if err != nil || calls != 2 || !reflect.DeepEqual(got, want) {
				t.Fatalf("List = %+v, %v, calls=%d", got, err, calls)
			}
		})
	}
}

func TestListPageLimit(t *testing.T) {
	calls := 0
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		respond(t, w, map[string]any{"nextPageToken": fmt.Sprintf("page%d", calls), "files": []any{}})
	})
	got, err := c.List(ctx, cred, provider.Location{})
	if err != nil || len(got) != 0 || calls != 5 {
		t.Fatalf("List = %v, %v; calls=%d", got, err, calls)
	}
}

func TestQueryEscaping(t *testing.T) {
	name, folder := `a'b\c.excalidraw`, `folder'\id`
	wantFolder := `folder\'\\id`
	calls := 0
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		var want string
		if calls == 1 {
			want = `name = 'a\'b\\c.excalidraw' and '` + wantFolder + `' in parents and trashed = false`
		} else {
			want = `trashed = false and name contains '.excalidraw' and '` + wantFolder + `' in parents`
		}
		if got := r.URL.Query().Get("q"); got != want {
			t.Errorf("q = %q, want %q", got, want)
		}
		if calls == 1 {
			io.WriteString(w, `{"files":[{"id":"id","version":"1"}]}`)
		} else {
			io.WriteString(w, `{"files":[]}`)
		}
	})
	_, err := c.Write(ctx, cred, provider.Location{FolderID: folder, Name: name}, nil, "", false, "")
	var conflict *provider.ConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("expected conflict: %v", err)
	}
	if _, err := c.List(ctx, cred, provider.Location{FolderID: folder}); err != nil {
		t.Fatal(err)
	}
}

func TestErrors(t *testing.T) {
	tests := []struct {
		status                int
		reason, code, message string
	}{
		{401, "", "auth_required", "Google sign-in expired — reconnect Google Drive"},
		{403, "rateLimitExceeded", "rate_limited", "rate limit"},
		{403, "userRateLimitExceeded", "rate_limited", "rate limit"},
		{403, "insufficientPermissions", "forbidden", "drive.file only sees files drawchi created or you picked"},
		{404, "", "not_found", "not found"},
		{500, "", "", "HTTP 500"},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%d_%s", tt.status, tt.reason), func(t *testing.T) {
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				respond(t, w, map[string]any{"error": map[string]any{"message": "Google says no", "errors": []map[string]string{{"reason": tt.reason}}}})
			})
			_, _, _, err := c.About(ctx, cred.Token)
			if err == nil || provider.Code(err) != tt.code || !strings.Contains(err.Error(), tt.message) || !strings.Contains(err.Error(), "(Google says no)") {
				t.Fatalf("error = %v, code=%q", err, provider.Code(err))
			}
		})
	}
	t.Run("transport", func(t *testing.T) {
		c := New("https://example.invalid", "", httpclient.NewWithHTTP(&http.Client{Transport: failingTransport{}}))
		_, _, _, err := c.About(ctx, cred.Token)
		if provider.Code(err) != "network" {
			t.Fatalf("error = %v", err)
		}
	})
}

type failingTransport struct{}

func (failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("connection failed")
}

func TestSharedDriveSupport(t *testing.T) {
	var listChecked, readChecked, mediaChecked bool
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("supportsAllDrives") != "true" {
			t.Errorf("%s %s missing supportsAllDrives", r.Method, r.URL)
		}
		switch {
		case r.URL.Path == "/drive/v3/files" && r.Method == http.MethodGet:
			listChecked = true
			if r.URL.Query().Get("includeItemsFromAllDrives") != "true" {
				t.Errorf("list missing includeItemsFromAllDrives: %s", r.URL)
			}
			respond(t, w, map[string]any{"files": []any{}})
		case r.URL.Path == "/drive/v3/files/file-id" && r.URL.Query().Get("alt") == "media":
			mediaChecked = true
			io.WriteString(w, "data")
		case r.URL.Path == "/drive/v3/files/file-id":
			readChecked = true
			respond(t, w, map[string]any{"id": "file-id", "name": "a.excalidraw", "version": "1", "parents": []string{"folder"}})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
		}
	})
	if _, err := c.List(ctx, cred, provider.Location{FolderID: "folder"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Read(ctx, cred, provider.Location{FileID: "file-id"}); err != nil {
		t.Fatal(err)
	}
	if !listChecked || !readChecked || !mediaChecked {
		t.Fatalf("list=%v read=%v media=%v", listChecked, readChecked, mediaChecked)
	}
}

func TestSyncAcrossDriveMetadataChanges(t *testing.T) {
	patches := 0
	head := 1
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Query().Get("fields"), "headRevisionId") {
			t.Error("missing headRevisionId")
		}
		version := 2 * head
		if r.Method == "PATCH" {
			patches++
			head++
			version++
		}
		respond(t, w, map[string]string{"id": "id", "version": fmt.Sprint(version), "headRevisionId": fmt.Sprint(head)})
	})
	loc := provider.Location{FileID: "id", Rev: "2"} // saved by an older client
	for range 3 {
		result, err := client.Write(ctx, cred, loc, []byte("drawing"), loc.Rev, false, "")
		if err != nil {
			t.Fatal(err)
		}
		loc = result.Location
	}
	head++ // external upload
	_, err := client.Write(ctx, cred, loc, []byte("drawing"), loc.Rev, false, "")
	var collision *provider.ConflictError
	if !errors.As(err, &collision) || patches != 3 {
		t.Fatalf("patches=%d err=%v", patches, err)
	}
}
