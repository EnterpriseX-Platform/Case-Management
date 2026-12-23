package app_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

var aPDF = []byte("%PDF-1.4\nthe content of a small letter")

func TestFilesAreEncryptedAndChecked(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	t.Setenv("CM_FILES_DIR", dir)
	t.Setenv("CM_DATA_KEY", "first")
	s := app.New(newStore(t), nil, []byte("x"))
	c := personalCase(t, s, ctx)
	f, err := s.UploadFile(ctx, clerk, c.ID, "letter.pdf", aPDF)
	if err != nil || f.Key != "" || f.Text != "" {
		t.Fatal(f, err)
	}
	var path string
	_ = filepath.Walk(dir, func(p string, i os.FileInfo, _ error) error {
		if !i.IsDir() {
			path = p
		}
		return nil
	})
	b, err := os.ReadFile(path)
	if err != nil || bytes.Contains(b, []byte("letter")) || bytes.Contains(b, []byte("%PDF")) {
		t.Fatal("the content lies open on the disk")
	}
	open := func() ([]byte, error) { _, d, err := s.OpenFile(ctx, clerk, f.ID, "", "download", ""); return d, err }
	if d, err := open(); err != nil || !bytes.Equal(d, aPDF) {
		t.Fatal(err)
	}
	t.Setenv("CM_DATA_KEY", "second,first") // the key was changed
	if d, err := open(); err != nil || !bytes.Equal(d, aPDF) {
		t.Fatal(err)
	}
	b[len(b)-1] ^= 1
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := open(); err == nil {
		t.Fatal("a changed file was given out")
	}
	if as, _ := s.S.ListAudit(ctx, c.ID, 1); as[0].Action != "file.damaged" {
		t.Fatal(as[0])
	}
	for name, data := range map[string]string{"a.pdf": "MZ\x90 a program", "b.png": "%PDF-1.4", "c.txt": "a\x00b"} {
		if _, err := s.UploadFile(ctx, clerk, c.ID, name, []byte(data)); err == nil {
			t.Error(name, "was taken in")
		}
	}
}

func TestVersionsOfADocument(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	c := personalCase(t, s, ctx)
	f1, err := s.UploadFile(ctx, clerk, c.ID, "plan.pdf", aPDF)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetFileClass(ctx, clerk, f1.ID, "confidential"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.UploadVersion(ctx, clerk, f1.ID, "plan2.pdf", append(aPDF, 'x')); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	fs, err := s.CaseFiles(ctx, clerk, c.ID, false)
	if err != nil || len(fs) != 5 {
		t.Fatal(len(fs), err)
	}
	nos := map[int]bool{}
	for _, f := range fs {
		nos[f.No] = true
		if f.Class != "confidential" || f.ID != f1.ID && f.Doc != f1.ID {
			t.Error(f)
		}
	}
	if len(nos) != 5 || !nos[5] {
		t.Fatal("numbers given twice: ", nos)
	}
}

// clamd answers like the real one: FOUND for the text EICAR.
func clamd(t *testing.T) (addr string, stop func()) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				head := make([]byte, 10)
				if _, err := io.ReadFull(c, head); err != nil || string(head) != "zINSTREAM\x00" {
					return
				}
				var all []byte
				for {
					var n uint32
					if binary.Read(c, binary.BigEndian, &n) != nil || n == 0 {
						break
					}
					b := make([]byte, n)
					if _, err := io.ReadFull(c, b); err != nil {
						return
					}
					all = append(all, b...)
				}
				if bytes.Contains(all, []byte("EICAR")) {
					_, _ = c.Write([]byte("stream: Eicar-Test-Signature FOUND\x00"))
				} else {
					_, _ = c.Write([]byte("stream: OK\x00"))
				}
			}()
		}
	}()
	return l.Addr().String(), func() { l.Close() }
}

func TestVirusCheck(t *testing.T) {
	ctx := context.Background()
	addr, stop := clamd(t)
	t.Setenv("CM_CLAMD", addr)
	s := app.New(newStore(t), nil, []byte("x"))
	c := personalCase(t, s, ctx)
	good, err := s.UploadFile(ctx, clerk, c.ID, "a.pdf", aPDF)
	if err != nil || good.Scan != "clean" {
		t.Fatal(good, err)
	}
	bad := append(append([]byte{}, aPDF...), "EICAR"...)
	if _, err := s.UploadFile(ctx, clerk, c.ID, "b.pdf", bad); err == nil || !strings.Contains(err.Error(), "virus") {
		t.Fatal(err)
	}
	stop() // the check is away: files are kept closed until it is back
	g2, err := s.UploadFile(ctx, clerk, c.ID, "c.pdf", aPDF)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := s.UploadFile(ctx, clerk, c.ID, "d.pdf", bad)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.OpenFile(ctx, clerk, g2.ID, "", "download", ""); err == nil {
		t.Fatal("opened before it was checked")
	}
	addr, stop = clamd(t)
	defer stop()
	t.Setenv("CM_CLAMD", addr)
	if _, err := s.RunScans(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.OpenFile(ctx, clerk, g2.ID, "", "download", ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.OpenFile(ctx, clerk, b2.ID, "", "download", ""); err == nil {
		t.Fatal("a file with a virus opens")
	}
	if _, err := s.S.(store.FileStore).GetBlob(ctx, b2.ID); err == nil {
		t.Fatal("its content is still there")
	}
}

func TestFilesInS3(t *testing.T) {
	ctx := context.Background()
	var mu sync.Mutex
	have := map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=ak/") || !strings.HasPrefix(r.URL.Path, "/cm/") {
			w.WriteHeader(403)
			return
		}
		switch r.Method {
		case "PUT":
			have[r.URL.Path], _ = io.ReadAll(r.Body)
		case "GET":
			b, ok := have[r.URL.Path]
			if !ok {
				w.WriteHeader(404)
			}
			_, _ = w.Write(b)
		}
	}))
	defer srv.Close()
	t.Setenv("CM_S3_ENDPOINT", srv.URL)
	t.Setenv("CM_S3_BUCKET", "cm")
	t.Setenv("CM_S3_ACCESS_KEY", "ak")
	t.Setenv("CM_S3_SECRET_KEY", "sk")
	s := app.New(newStore(t), nil, []byte("x"))
	c := personalCase(t, s, ctx)
	f, err := s.UploadFile(ctx, clerk, c.ID, "a.pdf", aPDF)
	if err != nil || f.Storage != "s3" || len(have) != 1 {
		t.Fatal(f, err)
	}
	if _, d, err := s.OpenFile(ctx, clerk, f.ID, "", "download", ""); err != nil || !bytes.Equal(d, aPDF) {
		t.Fatal(err)
	}
}
