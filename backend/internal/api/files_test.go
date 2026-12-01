package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Upload over HTTP (multipart), stored in a directory, then preview and download.
func TestFileHTTP(t *testing.T) {
	t.Setenv("CM_FILES_DIR", t.TempDir())
	svc := app.New(store.NewMemory(), nil, []byte("secret"))
	h := (&Server{S: svc}).Handler()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "scan.pdf")
	fw.Write([]byte("%PDF-1.4\n(hello) Tj\n"))
	mw.Close()
	r := httptest.NewRequest("POST", "/api/files", &body)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	r.Header.Set("X-User", "u1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("upload %d %s", w.Code, w.Body)
	}
	var out []store.FileMeta
	json.Unmarshal(w.Body.Bytes(), &out)
	if len(out) != 1 || out[0].Storage != "dir" || out[0].ContentType != "application/pdf" {
		t.Fatalf("%+v", out)
	}
	get := func(user, q string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/files/"+out[0].ID+q, nil)
		r.Header.Set("X-User", user)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := get("u1", "?preview=1"); w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "inline") || !strings.HasPrefix(w.Body.String(), "%PDF") {
		t.Fatalf("preview %d %v", w.Code, w.Header())
	}
	if w := get("u1", ""); !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("download %v", w.Header())
	}
	if w := get("u2", ""); w.Code != 403 {
		t.Fatalf("other user %d", w.Code)
	}
}
