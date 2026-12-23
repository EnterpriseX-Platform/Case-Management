package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// A backup is worth what comes back from it. The check runs on a restored
// copy with the program and the keys of the real system: the audit trail has
// to be whole, files have to open and be the ones that were sent in, and no
// table may have been left behind.

// RestoreCheck is the result of one practice.
type RestoreCheck struct {
	At       time.Time        `json:"at"`
	Took     string           `json:"took"`
	Backup   time.Time        `json:"backup"` // newest entry in the copy: what came after it would be lost
	OK       bool             `json:"ok"`
	Tenants  int              `json:"tenants"`
	Rows     int64            `json:"rows"`
	Tables   map[string]int64 `json:"tables"`
	Seals    int64            `json:"seals"`
	Files    int              `json:"files"` // opened and compared
	Problems []string         `json:"problems"`
}

// CheckRestored examines the copy this service is connected to. live, when
// not nil, is the real system: a table with rows there and none here was lost.
func (s *Service) CheckRestored(ctx context.Context, live *Service, sample int) (*RestoreCheck, error) {
	db, ok := s.S.(store.RestoreChecker)
	if !ok {
		return nil, invalid("a restored copy is a PostgreSQL database")
	}
	began := time.Now()
	d := &RestoreCheck{At: began, Tables: map[string]int64{}, Problems: []string{}}
	bad := func(tenant, format string, a ...any) {
		if len(d.Problems) < 200 {
			d.Problems = append(d.Problems, tenant+": "+fmt.Sprintf(format, a...))
		}
	}
	keys, err := s.everyTenant(ctx)
	if err != nil {
		return nil, err
	}
	here := map[string]bool{}
	for _, k := range keys {
		here[k] = true
	}
	if live != nil {
		real, err := live.everyTenant(ctx)
		if err != nil {
			return nil, err
		}
		for _, k := range real {
			if !here[k] {
				bad(k, "the organisation is not in the copy")
			}
		}
	}
	for _, k := range keys {
		ctx := store.WithTenant(ctx, k)
		if k != store.PlatformTenant {
			d.Tenants++
		}
		rows, err := db.RowCounts(ctx)
		if err != nil {
			return nil, err
		}
		for t, n := range rows {
			d.Tables[t] += n
			d.Rows += n
		}
		if live != nil {
			if l, ok := live.S.(store.RestoreChecker); ok {
				now, err := l.RowCounts(ctx)
				if err != nil {
					return nil, err
				}
				for t, n := range now {
					if c, there := rows[t]; !there {
						bad(k, "table %s is not in the copy", t)
					} else if c == 0 && n > 0 && !passing[t] {
						bad(k, "table %s is empty in the copy, the real one has %d rows", t, n)
					}
				}
			}
		}
		a, err := s.VerifyAudit(ctx)
		if err != nil {
			return nil, err
		}
		d.Seals += a.Sealed
		for _, p := range a.Problems {
			bad(k, "audit trail: %s at no. %d", p.Kind, p.No)
		}
		last, err := db.LastWritten(ctx)
		if err != nil {
			return nil, err
		}
		if last.After(d.Backup) {
			d.Backup = last
		}
		fs, err := s.files()
		if err != nil {
			return nil, err
		}
		list, err := db.SampleFiles(ctx, sample)
		if err != nil {
			return nil, err
		}
		for _, f := range list {
			if _, err := s.getBlob(ctx, fs, f); err != nil {
				bad(k, "file %s does not open: %v", f.ID, err)
				continue
			}
			d.Files++
		}
	}
	if d.Rows == 0 {
		bad(s.HomeTenant(), "the copy is empty")
	}
	d.OK, d.Took = len(d.Problems) == 0, time.Since(began).Round(time.Millisecond).String()
	return d, nil
}

// everyTenant lists all whose data must come back: also organisations that were
// turned off, and the platform itself.
func (s *Service) everyTenant(ctx context.Context) ([]string, error) {
	out := []string{s.HomeTenant(), store.PlatformTenant}
	if ts, ok := s.tenantStore(); ok {
		list, err := ts.ListTenantDefs(ctx)
		if err != nil {
			return nil, err
		}
		for _, t := range list {
			if !slices.Contains(out, t.Key) {
				out = append(out, t.Key)
			}
		}
	}
	return out, nil
}

// passing are tables whose rows come and go, or are made again from others.
var passing = map[string]bool{"cm_job": true, "cm_outbox": true, "cm_session": true, "cm_traffic": true, "cm_search": true}

// KeepDrill writes the result into the real system, for the evidence set.
func (s *Service) KeepDrill(ctx context.Context, d *RestoreCheck) error {
	ctx = store.WithTenant(ctx, s.HomeTenant())
	return s.record(ctx, SystemActor("restore-check"), "backup.drill", "backup", d.At.Format(time.DateOnly), map[string]any{"ok": d.OK, "backup": d.Backup, "rows": d.Rows, "files": d.Files, "problems": len(d.Problems)}, func(ctx context.Context) error {
		return s.S.PutDoc(ctx, "drill", "last", d)
	})
}

// LastDrill is the newest result; the database is one for all organisations.
func (s *Service) LastDrill(ctx context.Context) (*RestoreCheck, error) {
	d := &RestoreCheck{}
	if err := s.S.GetDoc(store.WithTenant(ctx, s.HomeTenant()), "drill", "last", d); errors.Is(err, store.ErrNotFound) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return d, nil
}
