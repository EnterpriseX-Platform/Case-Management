package app

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Where the content of files lives: the database (default), a directory
// (CM_FILES_DIR) or an S3 compatible service (CM_S3_ENDPOINT, CM_S3_BUCKET,
// CM_S3_REGION, CM_S3_ACCESS_KEY, CM_S3_SECRET_KEY). Each file keeps the name
// of the place it was written to, so the setting can change at any time.
// With CM_DATA_KEY set the content is encrypted, each file with its own key.

func fileStorage() string {
	switch {
	case os.Getenv("CM_S3_BUCKET") != "":
		return "s3"
	case os.Getenv("CM_FILES_DIR") != "":
		return "dir"
	}
	return "db"
}

func filesEncrypted() bool { return strings.TrimSpace(os.Getenv("CM_DATA_KEY")) != "" }

func (s *Service) putBlob(ctx context.Context, fs store.FileStore, f *store.FileMeta, data []byte) error {
	if f.Key != "" {
		key, err := s.unwrap("files", f.Key, f.ID)
		if err != nil {
			return err
		}
		if data, err = lock(key, data, []byte(f.ID)); err != nil {
			return err
		}
	}
	switch f.Storage {
	case "s3":
		return s3Do(ctx, http.MethodPut, s.blobName(ctx, f), data, nil)
	case "dir":
		p := s.filePath(ctx, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			return err
		}
		return os.WriteFile(p, data, 0o640)
	}
	return fs.PutBlob(ctx, f.ID, data)
}

// errDamaged says a file is not what was uploaded.
var errDamaged = errors.New("the file is damaged: its content is not what was uploaded")

func (s *Service) getBlob(ctx context.Context, fs store.FileStore, f *store.FileMeta) ([]byte, error) {
	var data []byte
	var err error
	switch f.Storage {
	case "s3":
		err = s3Do(ctx, http.MethodGet, s.blobName(ctx, f), nil, &data)
	case "dir":
		data, err = os.ReadFile(s.filePath(ctx, f))
	default:
		data, err = fs.GetBlob(ctx, f.ID)
	}
	if err != nil {
		return nil, err
	}
	if f.Key != "" {
		key, err := s.unwrap("files", f.Key, f.ID)
		if err != nil {
			return nil, err
		}
		if data, err = unlock(key, data, []byte(f.ID)); err != nil {
			return nil, errDamaged
		}
	}
	if sum := sha256.Sum256(data); f.SHA256 != "" && hex.EncodeToString(sum[:]) != f.SHA256 {
		return nil, errDamaged
	}
	return data, nil
}

func (s *Service) dropBlob(ctx context.Context, fs store.FileStore, f *store.FileMeta) error {
	switch f.Storage {
	case "s3":
		return s3Do(ctx, http.MethodDelete, s.blobName(ctx, f), nil, nil)
	case "dir":
		if err := os.Remove(s.filePath(ctx, f)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	return fs.DeleteBlob(ctx, f.ID)
}

// newFileKey makes a file's own key, encrypted, or "" without CM_DATA_KEY.
func (s *Service) newFileKey(id string) (string, error) {
	if !filesEncrypted() {
		return "", nil
	}
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		return "", err
	}
	return s.wrap("files", k, id)
}

// filePath is a file's place in the directory; tenants other than the home
// one have their own folder.
func (s *Service) filePath(ctx context.Context, f *store.FileMeta) string {
	return filepath.Join(os.Getenv("CM_FILES_DIR"), s.tenantOf(ctx), f.ID[:2], f.ID)
}

func (s *Service) blobName(ctx context.Context, f *store.FileMeta) string {
	return firstNonEmpty(s.tenantOf(ctx), "default") + "/" + f.ID[:2] + "/" + f.ID
}

// ---- S3 (signature version 4, addresses with the bucket in the path)

var s3Client = &http.Client{Timeout: 60 * time.Second}

func s3Do(ctx context.Context, method, name string, body []byte, out *[]byte) error {
	region := envOr("CM_S3_REGION", "us-east-1")
	base := strings.TrimRight(envOr("CM_S3_ENDPOINT", "https://s3."+region+".amazonaws.com"), "/")
	u, err := url.Parse(base + "/" + os.Getenv("CM_S3_BUCKET") + "/" + name)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	signV4(req, body, region, os.Getenv("CM_S3_ACCESS_KEY"), os.Getenv("CM_S3_SECRET_KEY"), time.Now())
	res, err := s3Client.Do(req)
	if err != nil {
		return fmt.Errorf("the file storage does not answer: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		if method == http.MethodDelete {
			return nil
		}
		return store.ErrNotFound
	}
	if res.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 300))
		return fmt.Errorf("the file storage answered %d: %s", res.StatusCode, b)
	}
	if out != nil {
		*out, err = io.ReadAll(res.Body)
	}
	return err
}

func signV4(r *http.Request, body []byte, region, access, secret string, now time.Time) {
	day, at := now.UTC().Format("20060102"), now.UTC().Format("20060102T150405Z")
	h := sha256.Sum256(body)
	sum := hex.EncodeToString(h[:])
	r.Header.Set("X-Amz-Date", at)
	r.Header.Set("X-Amz-Content-Sha256", sum)
	const signed = "host;x-amz-content-sha256;x-amz-date"
	canon := strings.Join([]string{r.Method, r.URL.EscapedPath(), "", "host:" + r.URL.Host, "x-amz-content-sha256:" + sum, "x-amz-date:" + at, "", signed, sum}, "\n")
	ch := sha256.Sum256([]byte(canon))
	scope := day + "/" + region + "/s3/aws4_request"
	mac := func(k []byte, s string) []byte { m := hmac.New(sha256.New, k); m.Write([]byte(s)); return m.Sum(nil) }
	key := mac(mac(mac(mac([]byte("AWS4"+secret), day), region), "s3"), "aws4_request")
	sig := hex.EncodeToString(mac(key, "AWS4-HMAC-SHA256\n"+at+"\n"+scope+"\n"+hex.EncodeToString(ch[:])))
	r.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+access+"/"+scope+", SignedHeaders="+signed+", Signature="+sig)
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

// ---- virus check (clamd at CM_CLAMD, host:port)

// scan asks clamd about the content: the name of what it found, or "".
func scan(ctx context.Context, data []byte) (string, error) {
	d := net.Dialer{Timeout: 5 * time.Second}
	c, err := d.DialContext(ctx, "tcp", os.Getenv("CM_CLAMD"))
	if err != nil {
		return "", err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(60 * time.Second))
	if _, err := c.Write([]byte("zINSTREAM\x00")); err != nil {
		return "", err
	}
	for len(data) > 0 {
		n := min(len(data), 64<<10)
		var l [4]byte
		binary.BigEndian.PutUint32(l[:], uint32(n))
		if _, err := c.Write(append(l[:], data[:n]...)); err != nil {
			return "", err
		}
		data = data[n:]
	}
	if _, err := c.Write([]byte{0, 0, 0, 0}); err != nil {
		return "", err
	}
	b, err := io.ReadAll(io.LimitReader(c, 4096))
	if err != nil {
		return "", err
	}
	ans := strings.TrimSpace(strings.Trim(string(b), "\x00"))
	ans = strings.TrimPrefix(ans, "stream: ")
	if v, ok := strings.CutSuffix(ans, " FOUND"); ok {
		return v, nil
	}
	if ans != "OK" {
		return "", fmt.Errorf("the virus check answered %q", ans)
	}
	return "", nil
}

// RunScans checks files that were uploaded while the virus check was away.
func (s *Service) RunScans(ctx context.Context) (int, error) {
	if os.Getenv("CM_CLAMD") == "" {
		return 0, nil
	}
	fs, err := s.files()
	if err != nil {
		return 0, err
	}
	list, err := fs.UnscannedFiles(ctx, 20)
	if err != nil {
		return 0, err
	}
	for _, f := range list {
		data, err := s.getBlob(ctx, fs, f)
		if err != nil {
			slog.ErrorContext(ctx, "a file waiting for the virus check cannot be read", "file", f.ID, "err", err)
			continue
		}
		found, err := scan(ctx, data)
		if err != nil {
			return 0, err // still away
		}
		now := s.Now()
		f.ScanAt = &now
		full, err := fs.GetFile(ctx, f.ID) // with its text
		if err != nil {
			return 0, err
		}
		full.Scan, full.ScanAt = "clean", &now
		if found == "" {
			if err := fs.PutFile(ctx, full); err != nil {
				return 0, err
			}
			continue
		}
		full.Scan, full.Deleted, full.DeletedAt, full.DeletedBy, full.DeleteReason, full.Text = "infected", true, &now, "system:scan", "virus: "+found, ""
		if err := s.record(ctx, SystemActor("scan"), "file.infected", "case", full.CaseID, map[string]any{"file": full.ID, "name": full.Name, "virus": found, "sha256": full.SHA256}, func(ctx context.Context) error {
			if err := s.dropBlob(ctx, fs, full); err != nil {
				return err
			}
			return fs.PutFile(ctx, full)
		}); err != nil {
			return 0, err
		}
		if full.CaseID != "" {
			s.markStale(ctx, full.CaseID)
		}
		s.notify(ctx, full.UploadedBy, "file-infected", full.Name, "/cases/"+full.CaseID)
	}
	return len(list), nil
}

// ---- what a file really is

var magics = map[string][]string{
	"pdf": {"%PDF-"}, "png": {"\x89PNG\r\n\x1a\n"}, "jpg": {"\xff\xd8\xff"}, "jpeg": {"\xff\xd8\xff"}, "gif": {"GIF87a", "GIF89a"},
	"webp": {"RIFF"}, "bmp": {"BM"}, "tif": {"II*\x00", "MM\x00*"}, "tiff": {"II*\x00", "MM\x00*"}, "rtf": {"{\\rtf"},
	"zip": {"PK"}, "docx": {"PK"}, "xlsx": {"PK"}, "pptx": {"PK"}, "odt": {"PK"}, "ods": {"PK"}, "odp": {"PK"},
	"doc": {"\xd0\xcf\x11\xe0"}, "xls": {"\xd0\xcf\x11\xe0"}, "ppt": {"\xd0\xcf\x11\xe0"},
}

// isWhatItSays compares the beginning of a file with its ending in the name.
// A PDF may have a little before its mark.
func isWhatItSays(ext string, data []byte) bool {
	head := data[:min(len(data), 1024)]
	if ms, ok := magics[ext]; ok {
		for _, m := range ms {
			if bytes.HasPrefix(head, []byte(m)) || ext == "pdf" && bytes.Contains(head, []byte(m)) {
				return true
			}
		}
		return false
	}
	if ext == "txt" || ext == "csv" { // UTF-16 text begins with its mark
		return bytes.HasPrefix(head, []byte("\xff\xfe")) || bytes.HasPrefix(head, []byte("\xfe\xff")) || !bytes.ContainsRune(head, 0)
	}
	for _, m := range []string{"MZ", "\x7fELF", "#!", "\xca\xfe\xba\xbe", "\xcf\xfa\xed\xfe"} { // programs never
		if bytes.HasPrefix(head, []byte(m)) {
			return false
		}
	}
	return true
}
