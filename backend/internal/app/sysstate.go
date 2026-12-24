package app

// The state of the system for its administrators: how much there is, whether
// e-mail goes out and when the last backup was made. Nothing is changed here.

import (
	"context"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

type SystemPage struct {
	At    time.Time `json:"at"`
	Since time.Time `json:"since"` // this server works since
	*store.SystemFacts
	Mail MailState `json:"mail"`
	Hold *Hold     `json:"hold,omitempty"` // calls, mail and deadlines wait
	// Whole is about the whole installation: only for who looks after all of it.
	Whole *WholeState `json:"whole,omitempty"`
}

type MailState struct {
	Ready  bool   `json:"ready"`
	Sender string `json:"sender,omitempty"`
	OK     bool   `json:"ok"` // the mail server answered just now
}

type WholeState struct {
	Database int64         `json:"database"` // bytes, 0 = not known
	Version  string        `json:"version,omitempty"`
	Tenants  int           `json:"tenants"`
	Backup   *BackupTrace  `json:"backup,omitempty"`
	Looked   bool          `json:"looked"` // whether the server can see the folder of the backups
	Drill    *RestoreCheck `json:"drill,omitempty"`
}

// BackupTrace is the newest finished backup in the folder of deploy/backup.
type BackupTrace struct {
	At    time.Time `json:"at"`
	Bytes int64     `json:"bytes"`
}

var serverSince = time.Now()

func (s *Service) SystemPage(ctx context.Context, by Actor) (*SystemPage, error) {
	if !isAdmin(by) {
		return nil, ErrForbidden
	}
	p := &SystemPage{At: s.Now(), Since: serverSince, SystemFacts: &store.SystemFacts{}, Mail: MailState{Ready: MailReady()}}
	db, ok := s.S.(store.SystemState)
	if ok {
		f, err := db.SystemFacts(ctx)
		if err != nil {
			return nil, err
		}
		p.SystemFacts = f
	}
	if p.Mail.Ready {
		p.Mail.Sender, p.Mail.OK = smtpFrom().Address, mailAnswers()
	}
	mine := s.overAll(ctx, by)
	if h, err := s.OnHold(ctx); err != nil {
		return nil, err
	} else if h != nil {
		p.Hold = &Hold{Why: h.Why, By: h.By, At: h.At, Mine: mine}
	}
	// an organisation that shares the installation with others is not told of them
	keys := s.TenantKeys(ctx)
	if !mine {
		return p, nil
	}
	w := &WholeState{Tenants: len(keys)}
	if ok {
		var err error
		if w.Database, w.Version, err = db.DatabaseSize(ctx); err != nil { // not every account of a database may ask
			slog.Warn("the size of the database is not known", "error", err)
		}
	}
	w.Backup, w.Looked = lastBackup(os.Getenv("BACKUP_DIR"))
	var err error
	if w.Drill, err = s.LastDrill(ctx); err != nil {
		return nil, err
	}
	p.Whole = w
	return p, nil
}

// lastBackup reads what backup.sh leaves: a folder named by its time, which
// gets this name only when everything in it is written.
func lastBackup(dir string) (*BackupTrace, bool) {
	if dir == "" {
		return nil, false
	}
	l, err := os.ReadDir(dir)
	if err != nil {
		return nil, false
	}
	for i := len(l) - 1; i >= 0; i-- { // sorted by name, the newest last
		at, err := time.Parse("20060102T150405Z", l[i].Name())
		if err != nil || !l[i].IsDir() {
			continue
		}
		b := &BackupTrace{At: at}
		files, _ := os.ReadDir(filepath.Join(dir, l[i].Name()))
		for _, f := range files {
			if x, err := f.Info(); err == nil {
				b.Bytes += x.Size()
			}
		}
		return b, true
	}
	return nil, true
}

var mailSeen struct {
	sync.Mutex
	at time.Time
	ok bool
}

// mailAnswers opens a connection to the mail server and closes it again; the
// answer holds for a minute. No e-mail is sent.
func mailAnswers() bool {
	host := os.Getenv("SMTP_HOST")
	if host == "" {
		return false
	}
	mailSeen.Lock()
	defer mailSeen.Unlock()
	if time.Since(mailSeen.at) < time.Minute {
		return mailSeen.ok
	}
	c, err := net.DialTimeout("tcp", net.JoinHostPort(host, firstNonEmpty(os.Getenv("SMTP_PORT"), "587")), 3*time.Second)
	if err == nil {
		_ = c.Close()
	}
	mailSeen.at, mailSeen.ok = time.Now(), err == nil
	return mailSeen.ok
}
