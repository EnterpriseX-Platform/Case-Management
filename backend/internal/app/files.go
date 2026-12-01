package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// DefaultFileTypes are accepted when the settings name none.
var DefaultFileTypes = []string{"pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx", "odt", "ods", "odp",
	"txt", "csv", "rtf", "png", "jpg", "jpeg", "gif", "webp", "bmp", "tif", "tiff", "zip"}

const defaultMaxMB = 25

// FileLimits are the upload rules in force.
type FileLimits struct {
	MaxBytes int64    `json:"maxBytes"`
	Types    []string `json:"types"`
	Storage  string   `json:"storage"`
}

func (s *Service) FileLimits(ctx context.Context) FileLimits {
	l := FileLimits{MaxBytes: defaultMaxMB << 20, Types: DefaultFileTypes, Storage: "db"}
	if st, err := s.S.GetSettings(ctx); err == nil && st != nil && st.Files != nil {
		if st.Files.MaxMB > 0 {
			l.MaxBytes = int64(st.Files.MaxMB) << 20
		}
		if len(st.Files.Types) > 0 {
			l.Types = st.Files.Types
		}
	}
	if os.Getenv("CM_FILES_DIR") != "" {
		l.Storage = "dir"
	}
	return l
}

func (s *Service) files() (store.FileStore, error) {
	fs, ok := s.S.(store.FileStore)
	if !ok {
		return nil, errors.New("file storage is not available")
	}
	return fs, nil
}

// blob drivers: the database (default) or a directory (CM_FILES_DIR).
func (s *Service) putBlob(ctx context.Context, fs store.FileStore, f *store.FileMeta, data []byte) error {
	if f.Storage == "dir" {
		dir := os.Getenv("CM_FILES_DIR")
		p := filepath.Join(dir, f.ID[:2], f.ID)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			return err
		}
		return os.WriteFile(p, data, 0o640)
	}
	return fs.PutBlob(ctx, f.ID, data)
}

func (s *Service) getBlob(ctx context.Context, fs store.FileStore, f *store.FileMeta) ([]byte, error) {
	if f.Storage == "dir" {
		return os.ReadFile(filepath.Join(os.Getenv("CM_FILES_DIR"), f.ID[:2], f.ID))
	}
	return fs.GetBlob(ctx, f.ID)
}

// viewCase loads a case the caller may view.
func (s *Service) viewCase(ctx context.Context, by Actor, caseID string) (*store.Case, error) {
	c, err := s.S.GetCase(ctx, caseID)
	if err != nil {
		return nil, err
	}
	if !s.Access(ctx, by, c).Can("view") {
		return nil, ErrForbidden
	}
	return c, nil
}

// UploadFile stores a file. With a case id the caller must be able to view
// that case; without one the file stays private to the uploader until a
// case references it (a form field value) and someone opens it there.
func (s *Service) UploadFile(ctx context.Context, by Actor, caseID, name string, data []byte) (*store.FileMeta, error) {
	fs, err := s.files()
	if err != nil {
		return nil, err
	}
	if caseID != "" {
		if _, err := s.viewCase(ctx, by, caseID); err != nil {
			return nil, err
		}
	}
	name = filepath.Base(strings.ReplaceAll(strings.TrimSpace(name), `\`, "/"))
	if name == "" || name == "." || name == "/" {
		return nil, fmt.Errorf("%w: file name is missing", ErrInvalid)
	}
	lim := s.FileLimits(ctx)
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: %s is empty", ErrInvalid, name)
	}
	if int64(len(data)) > lim.MaxBytes {
		return nil, fmt.Errorf("%w: %s is larger than %d MB", ErrInvalid, name, lim.MaxBytes>>20)
	}
	e := strings.ToLower(ext(name))
	if !contains(lowerAll(lim.Types), e) {
		return nil, fmt.Errorf("%w: files of type .%s are not accepted", ErrInvalid, e)
	}
	sum := sha256.Sum256(data)
	f := &store.FileMeta{
		ID: id.New(), CaseID: caseID, Name: name, ContentType: contentType(name, data), Size: int64(len(data)),
		SHA256: hex.EncodeToString(sum[:]), Storage: lim.Storage, UploadedBy: by.ID, UploadedAt: s.Now(),
		Text: ExtractText(name, data),
	}
	if err := fs.PutFile(ctx, f); err != nil {
		return nil, err
	}
	if err := s.putBlob(ctx, fs, f, data); err != nil {
		return nil, err
	}
	s.audit(ctx, by, "file.upload", "case", caseID, map[string]any{"file": f.ID, "name": f.Name, "size": f.Size, "sha256": f.SHA256})
	if caseID != "" {
		s.markStale(ctx, caseID)
	}
	f.Text = ""
	return f, nil
}

func lowerAll(xs []string) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(x), "."))
	}
	return out
}

// contentType trusts the content for the types shown inline and the name
// for the rest (office files are all zip containers).
func contentType(name string, data []byte) string {
	sniff := http.DetectContentType(data)
	if strings.HasPrefix(sniff, "image/") || sniff == "application/pdf" {
		return sniff
	}
	types := map[string]string{
		"docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		"xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		"pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
		"doc":  "application/msword", "xls": "application/vnd.ms-excel", "ppt": "application/vnd.ms-powerpoint",
		"csv": "text/csv; charset=utf-8", "txt": "text/plain; charset=utf-8", "zip": "application/zip",
	}
	if t, ok := types[strings.ToLower(ext(name))]; ok {
		return t
	}
	return "application/octet-stream"
}

// Inline reports whether a file may be shown in the browser (PDF and raster
// images, decided from the content, never SVG or HTML).
func Inline(f *store.FileMeta) bool {
	return f.ContentType == "application/pdf" || strings.HasPrefix(f.ContentType, "image/") && f.ContentType != "image/svg+xml"
}

// canOpen checks access to a file. Unattached files: the uploader, or a
// viewer of caseHint when that case's data references the file (which
// attaches it to the case).
func (s *Service) canOpen(ctx context.Context, by Actor, fs store.FileStore, f *store.FileMeta, caseHint string) error {
	if f.CaseID != "" {
		_, err := s.viewCase(ctx, by, f.CaseID)
		return err
	}
	if f.UploadedBy == by.ID {
		return nil
	}
	if caseHint == "" {
		return ErrForbidden
	}
	c, err := s.viewCase(ctx, by, caseHint)
	if err != nil {
		return err
	}
	if !contains(fileRefs(c.Instance.Vars), f.ID) {
		return ErrForbidden
	}
	f.CaseID = c.ID
	_ = fs.PutFile(ctx, f)
	s.markStale(ctx, c.ID)
	return nil
}

// OpenFile returns a file's content and records who opened it, when and
// from where (mode: preview | download).
func (s *Service) OpenFile(ctx context.Context, by Actor, fileID, caseHint, mode, ip string) (*store.FileMeta, []byte, error) {
	fs, err := s.files()
	if err != nil {
		return nil, nil, err
	}
	f, err := fs.GetFile(ctx, fileID)
	if err != nil {
		return nil, nil, err
	}
	if f.Deleted {
		return nil, nil, store.ErrNotFound
	}
	if err := s.canOpen(ctx, by, fs, f, caseHint); err != nil {
		return nil, nil, err
	}
	data, err := s.getBlob(ctx, fs, f)
	if err != nil {
		return nil, nil, err
	}
	if mode != "preview" || !Inline(f) {
		mode = "download"
	}
	s.audit(ctx, by, "file."+mode, "case", f.CaseID, map[string]any{"file": f.ID, "name": f.Name, "ip": ip})
	f.Text = ""
	return f, data, nil
}

// FileInfo returns a file's metadata (same access as opening it, not logged).
func (s *Service) FileInfo(ctx context.Context, by Actor, fileID, caseHint string) (*store.FileMeta, error) {
	fs, err := s.files()
	if err != nil {
		return nil, err
	}
	f, err := fs.GetFile(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if err := s.canOpen(ctx, by, fs, f, caseHint); err != nil {
		return nil, err
	}
	f.Text = ""
	return f, nil
}

// CaseFiles lists a case's files, attaching files its data references.
func (s *Service) CaseFiles(ctx context.Context, by Actor, caseID string, withDeleted bool) ([]*store.FileMeta, error) {
	fs, err := s.files()
	if err != nil {
		return nil, err
	}
	c, err := s.viewCase(ctx, by, caseID)
	if err != nil {
		return nil, err
	}
	s.claimFiles(ctx, fs, c)
	all, err := fs.ListFiles(ctx, caseID)
	out := []*store.FileMeta{}
	for _, f := range all {
		if f.Deleted && !withDeleted {
			continue
		}
		f.Text = ""
		out = append(out, f)
	}
	return out, err
}

// claimFiles attaches unattached files that the case data references.
func (s *Service) claimFiles(ctx context.Context, fs store.FileStore, c *store.Case) {
	changed := false
	for _, fid := range fileRefs(c.Instance.Vars) {
		f, err := fs.GetFile(ctx, fid)
		if err != nil || f.CaseID != "" {
			continue
		}
		f.CaseID = c.ID
		if fs.PutFile(ctx, f) == nil {
			changed = true
		}
	}
	if changed {
		s.markStale(ctx, c.ID)
	}
}

// fileRefs finds file references ({"id": ..., "sha256"|"size": ...}) in case data.
func fileRefs(v any) []string {
	var out []string
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if id, ok := x["id"].(string); ok && id != "" {
				if _, ok := x["name"]; ok {
					if _, ok := x["size"]; ok {
						out = append(out, id)
						return
					}
				}
			}
			for _, e := range x {
				walk(e)
			}
		case []any:
			for _, e := range x {
				walk(e)
			}
		}
	}
	walk(v)
	return out
}

// DeleteFile hides a file (soft delete) with a reason. The uploader, or
// someone who manages the case, may delete it.
func (s *Service) DeleteFile(ctx context.Context, by Actor, fileID, reason string) error {
	fs, err := s.files()
	if err != nil {
		return err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return fmt.Errorf("%w: a reason is required", ErrInvalid)
	}
	f, err := fs.GetFile(ctx, fileID)
	if err != nil {
		return err
	}
	if f.Deleted {
		return store.ErrNotFound
	}
	if f.CaseID != "" {
		c, err := s.viewCase(ctx, by, f.CaseID)
		if err != nil {
			return err
		}
		if f.UploadedBy != by.ID && !s.Access(ctx, by, c).Can("manage") {
			return ErrForbidden
		}
	} else if f.UploadedBy != by.ID {
		return ErrForbidden
	}
	now := s.Now()
	f.Deleted, f.DeletedBy, f.DeletedAt, f.DeleteReason = true, by.ID, &now, reason
	if err := fs.PutFile(ctx, f); err != nil {
		return err
	}
	s.audit(ctx, by, "file.delete", "case", f.CaseID, map[string]any{"file": f.ID, "name": f.Name, "reason": reason})
	if f.CaseID != "" {
		s.markStale(ctx, f.CaseID)
	}
	return nil
}
