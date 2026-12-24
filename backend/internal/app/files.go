package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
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
	// what protects the files here: shown to the administrator
	Encrypted bool `json:"encrypted"`
	Scanned   bool `json:"scanned"`
}

func (s *Service) FileLimits(ctx context.Context) FileLimits {
	l := FileLimits{MaxBytes: defaultMaxMB << 20, Types: DefaultFileTypes, Storage: fileStorage(), Encrypted: filesEncrypted(), Scanned: os.Getenv("CM_CLAMD") != ""}
	if st, err := s.S.GetSettings(ctx); err == nil && st != nil && st.Files != nil {
		if st.Files.MaxMB > 0 {
			l.MaxBytes = int64(st.Files.MaxMB) << 20
		}
		if len(st.Files.Types) > 0 {
			l.Types = st.Files.Types
		}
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
	return s.upload(ctx, by, caseID, "", name, data, nil)
}

// UploadFor is UploadFile for a field: put into a case before the form is
// sent, the file is open only to who may see that field.
func (s *Service) UploadFor(ctx context.Context, by Actor, caseID, field, name string, data []byte) (*store.FileMeta, error) {
	return s.upload(ctx, by, caseID, field, name, data, nil)
}

// UploadVersion stores a new version of a document of a case; the earlier
// ones stay as they are. The uploader of the document, or somebody who works
// on or manages the case, may do so.
func (s *Service) UploadVersion(ctx context.Context, by Actor, fileID, name string, data []byte) (*store.FileMeta, error) {
	fs, err := s.files()
	if err != nil {
		return nil, err
	}
	old, err := fs.GetFile(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if old.Deleted || old.CaseID == "" {
		return nil, invalid("only a file of a case has versions")
	}
	if err := s.canOpen(ctx, by, fs, old, ""); err != nil {
		return nil, err
	}
	c, err := s.viewCase(ctx, by, old.CaseID)
	if err != nil {
		return nil, err
	}
	acc := s.Access(ctx, by, c)
	if old.UploadedBy != by.ID && !acc.Can("work") && !acc.Can("manage") {
		return nil, ErrForbidden
	}
	if err := s.inTheirHands(ctx, by, c, acc); err != nil {
		return nil, err
	}
	return s.upload(ctx, by, old.CaseID, "", name, data, old)
}

func (s *Service) upload(ctx context.Context, by Actor, caseID, field, name string, data []byte, old *store.FileMeta) (*store.FileMeta, error) {
	fs, err := s.files()
	if err != nil {
		return nil, err
	}
	var c *store.Case
	if caseID != "" {
		if c, err = s.viewCase(ctx, by, caseID); err != nil {
			return nil, err
		}
	}
	task, ofTask := strings.CutPrefix(field, extraField)
	if ofTask { // also who handed the case in may add to the answer of a task they have
		w, err := s.S.GetWork(ctx, task)
		if err != nil {
			return nil, err
		}
		if w.Extra == nil || w.Over() || w.CaseID != caseID || !s.canWork(ctx, by, w) || !s.poolAllowed(ctx, by, w) || !mayKnow(by, c, w) {
			return nil, ErrForbidden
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
	if !isWhatItSays(e, data) {
		return nil, fmt.Errorf("%w: the content of %s is not a .%s file", ErrInvalid, name, e)
	}
	sum := sha256.Sum256(data)
	f := &store.FileMeta{
		ID: id.New(), CaseID: caseID, Name: name, ContentType: contentType(name, data), Size: int64(len(data)),
		SHA256: hex.EncodeToString(sum[:]), Storage: lim.Storage, UploadedBy: by.ID, UploadedAt: s.Now(),
		Text: ExtractText(name, data),
	}
	if lim.Scanned {
		switch found, err := scan(ctx, data); {
		case err != nil: // kept, but nobody opens it before it was checked
			slog.WarnContext(ctx, "the virus check does not answer", "err", err)
			f.Scan = "pending"
		case found != "":
			if err := s.audit(ctx, by, "file.infected", "case", caseID, map[string]any{"name": f.Name, "virus": found, "sha256": f.SHA256}); err != nil {
				return nil, err
			}
			return nil, fmt.Errorf("%w: %s holds a virus (%s) and was not taken in", ErrInvalid, name, found)
		default:
			now := s.Now()
			f.Scan, f.ScanAt = "clean", &now
		}
	}
	if f.Key, err = s.newFileKey(f.ID); err != nil {
		return nil, err
	}
	info := map[string]any{"file": f.ID, "name": f.Name, "size": f.Size, "sha256": f.SHA256}
	if ofTask {
		info["work"] = task
	}
	if err := s.record(ctx, by, "file.upload", "case", caseID, info, func(ctx context.Context) error {
		if old != nil {
			if err := s.S.Lock(ctx, "files of "+caseID); err != nil { // numbers are given one after the other
				return err
			}
			f.Doc, f.Class = firstNonEmpty(old.Doc, old.ID), old.Class
			all, err := fs.ListFiles(ctx, caseID)
			if err != nil {
				return err
			}
			f.No = 1
			for _, x := range all {
				if x.ID == f.Doc || x.Doc == f.Doc {
					f.No = max(f.No, x.No)
				}
			}
			f.No++
			info["doc"], info["no"] = f.Doc, f.No
		}
		if caseID != "" && field != "" {
			if err := s.S.PutDoc(ctx, "fileplace", caseID+"|"+f.ID+"|"+field, filePlace{File: f.ID, Field: field}); err != nil {
				return err
			}
		}
		if err := fs.PutFile(ctx, f); err != nil {
			return err
		}
		return s.putBlob(ctx, fs, f, data)
	}); err != nil {
		return nil, err
	}
	if caseID != "" {
		s.markStale(ctx, caseID)
	}
	return outside(f), nil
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
	if kind, key, ok := strings.Cut(f.Owner, ":"); ok { // before the case: a case cannot take such a file
		return s.canOpenOwned(ctx, by, kind, key, f.ID)
	}
	if f.CaseID != "" {
		c, err := s.viewCase(ctx, by, f.CaseID)
		if err == nil && f.UploadedBy != by.ID && s.hiddenFiles(ctx, by, c)[f.ID] {
			return ErrForbidden
		}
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
	if !contains(fileRefs(c.Instance.Vars), f.ID) || s.hiddenFiles(ctx, by, c)[f.ID] {
		return ErrForbidden
	}
	s.claimFiles(ctx, fs, c)
	f.CaseID = c.ID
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
	if f.Scan == "pending" {
		return nil, nil, conflict("the virus check of this file has not finished yet")
	}
	data, err := s.getBlob(ctx, fs, f)
	if errors.Is(err, errDamaged) {
		slog.ErrorContext(ctx, "a file is damaged", "file", f.ID, "case", f.CaseID)
		_ = s.audit(ctx, by, "file.damaged", "case", f.CaseID, map[string]any{"file": f.ID, "name": f.Name})
	}
	if err != nil {
		return nil, nil, err
	}
	if mode != "preview" || !Inline(f) {
		mode = "download"
	}
	if f.Owner == "" || mode != "preview" { // the pictures of a page are not worth a line each
		kind, key := "case", f.CaseID
		if f.Owner != "" {
			kind, key, _ = strings.Cut(f.Owner, ":")
		}
		if err := s.audit(ctx, by, "file."+mode, kind, key, map[string]any{"file": f.ID, "name": f.Name, "ip": ip}); err != nil {
			return nil, nil, err
		}
	}
	return outside(f), data, nil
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
	return outside(f), nil
}

// outside is a file's description as it leaves the server.
func outside(f *store.FileMeta) *store.FileMeta {
	c := *f
	c.Text, c.Key = "", ""
	return &c
}

// FileClasses says who a document is meant for; "" is internal.
var FileClasses = []string{"", "public", "confidential"}

// SetFileClass changes who a document is meant for, for all its versions.
// The text of a confidential file is not in the search.
func (s *Service) SetFileClass(ctx context.Context, by Actor, fileID, class string) error {
	if !contains(FileClasses, class) {
		return invalid("unknown class")
	}
	fs, err := s.files()
	if err != nil {
		return err
	}
	f, err := fs.GetFile(ctx, fileID)
	if err != nil {
		return err
	}
	if f.Deleted || f.CaseID == "" {
		return store.ErrNotFound
	}
	c, err := s.viewCase(ctx, by, f.CaseID)
	if err != nil {
		return err
	}
	if f.UploadedBy != by.ID && !s.Access(ctx, by, c).Can("manage") {
		return ErrForbidden
	}
	doc := firstNonEmpty(f.Doc, f.ID)
	err = s.record(ctx, by, "file.class", "case", f.CaseID, map[string]any{"file": f.ID, "name": f.Name, "from": f.Class, "to": class}, func(ctx context.Context) error {
		all, err := fs.ListFiles(ctx, f.CaseID)
		if err != nil {
			return err
		}
		for _, x := range all {
			if x.ID != doc && x.Doc != doc {
				continue
			}
			x.Class = class
			if err := fs.PutFile(ctx, x); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		s.markStale(ctx, f.CaseID)
	}
	return err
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
	hid := s.hiddenFiles(ctx, by, c)
	for _, f := range all {
		if (f.Deleted && !withDeleted) || (hid[f.ID] && f.UploadedBy != by.ID) {
			continue
		}
		out = append(out, outside(f))
	}
	return out, err
}

// claimFiles attaches unattached files that the case data references. A file
// of a page or an announcement stays what it is, whatever the answers say.
func (s *Service) claimFiles(ctx context.Context, fs store.FileStore, c *store.Case) {
	changed := false
	for _, fid := range fileRefs(c.Instance.Vars) {
		f, err := fs.GetFile(ctx, fid)
		if err != nil || f.CaseID != "" || f.Owner != "" {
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

// filePlace is a field a file of a case stood in (doc "fileplace", key
// case|file|field): when it is replaced, who may not see the field may not see
// the old file either.
type filePlace struct {
	File  string `json:"file"`
	Field string `json:"field"`
}

// keepPlaces writes down where the files stood that new data replaces.
func (s *Service) keepPlaces(ctx context.Context, c *store.Case, data map[string]any) error {
	for k, v := range data {
		now := fileRefs(v)
		for _, f := range fileRefs(c.Instance.Vars[k]) {
			if contains(now, f) {
				continue
			}
			if err := s.S.PutDoc(ctx, "fileplace", c.ID+"|"+f+"|"+k, filePlace{File: f, Field: k}); err != nil {
				return err
			}
		}
	}
	return nil
}

// ownFiles gives files that somebody just uploaded to an announcement or a
// page. A file of anybody else, or of a case, cannot be taken this way.
func (s *Service) ownFiles(ctx context.Context, by Actor, owner string, refs []store.FileRef) error {
	if len(refs) == 0 {
		return nil
	}
	fs, err := s.files()
	if err != nil {
		return err
	}
	for _, r := range refs {
		f, err := fs.GetFile(ctx, r.ID)
		if err != nil || f.Deleted {
			return invalid("the file %q is not there any more", r.Name)
		}
		if f.Owner == owner {
			continue
		}
		if f.Owner != "" || f.CaseID != "" || f.UploadedBy != by.ID {
			return invalid("the file %q belongs to something else: upload it here", r.Name)
		}
		f.Owner = owner
		if err := fs.PutFile(ctx, f); err != nil {
			return err
		}
	}
	return nil
}

// canOpenOwned checks access to a file of an announcement, a page or a form.
func (s *Service) canOpenOwned(ctx context.Context, by Actor, kind, key, fileID string) error {
	switch kind {
	case "news":
		n, err := s.S.GetNews(ctx, key)
		if err != nil {
			return err
		}
		if n.Live != nil && s.mayReadNews(ctx, by, n) &&
			(n.Live.Image != nil && n.Live.Image.ID == fileID || slices.ContainsFunc(n.Live.Files, func(r store.FileRef) bool { return r.ID == fileID })) {
			return nil
		}
		_, _, err = s.loadNews(ctx, by, key) // a draft: those who write or approve
		return err
	case "activity":
		return s.mayReadActivity(ctx, by, key, fileID)
	case "page", "form", "formpart": // pictures of pages, instructions in forms: everyone who can sign in to the organisation
		return nil
	}
	return ErrForbidden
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
	if f.CaseID != "" && f.Owner == "" {
		c, err := s.viewCase(ctx, by, f.CaseID)
		if err != nil {
			return err
		}
		acc := s.Access(ctx, by, c)
		if f.UploadedBy != by.ID && !acc.Can("manage") {
			return ErrForbidden
		}
		if err := needRight(acc, RightDelete); err != nil {
			return err
		}
		if err := s.inTheirHands(ctx, by, c, acc); err != nil {
			return err
		}
	} else if f.UploadedBy != by.ID {
		return ErrForbidden
	} else if f.Owner != "" {
		return invalid("take the file out of the page or announcement instead")
	}
	now := s.Now()
	f.Deleted, f.DeletedBy, f.DeletedAt, f.DeleteReason = true, by.ID, &now, reason
	if err := s.record(ctx, by, "file.delete", "case", f.CaseID, map[string]any{"file": f.ID, "name": f.Name, "reason": reason}, func(ctx context.Context) error { return fs.PutFile(ctx, f) }); err != nil {
		return err
	}
	if f.CaseID != "" {
		s.markStale(ctx, f.CaseID)
	}
	return nil
}
