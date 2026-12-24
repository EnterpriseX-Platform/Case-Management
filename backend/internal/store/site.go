package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// AppSite is the site an app has for the public: people without an account of
// the organisation see it, at /{tenant}/site/{app} and at a domain of its own.
// It is part of the content, so it goes through releases and packs.
type AppSite struct {
	On      bool   `json:"on"`
	Title   Text   `json:"title"`
	Tagline Text   `json:"tagline,omitzero"`
	Home    string `json:"home,omitempty"` // key of a page (screen of kind portal); "" = made from the services
	// Pages are further pages with an address of their own, /p/{key}.
	Pages    []SitePage   `json:"pages,omitempty"`
	Menu     []SiteMenu   `json:"menu,omitempty"` // empty = made from what there is
	Accounts string       `json:"accounts"`       // none | offered | needed: may people have an account, must they
	Contact  *SiteContact `json:"contact,omitempty"`
	Links    []SiteLink   `json:"links,omitempty"` // at the foot
	Staff    bool         `json:"staff,omitempty"` // show the way in for officials
	Theme    *Theme       `json:"theme,omitempty"` // differences from the look of the app
}

type SitePage struct {
	Key   string `json:"key"`
	Title Text   `json:"title"`
}

type SiteMenu struct {
	Label Text   `json:"label"`
	Kind  string `json:"kind"`         // home | page | services | service | track | news | data | link
	To    string `json:"to,omitempty"` // page: its key, service: the case type, link: the address
}

type SiteContact struct {
	Address Text   `json:"address,omitzero"`
	Phone   string `json:"phone,omitempty"`
	Email   string `json:"email,omitempty"`
	Hours   Text   `json:"hours,omitzero"`
}

type SiteLink struct {
	Label Text   `json:"label"`
	URL   string `json:"url"`
}

// ServiceCount is how a service did: how many cases came, how many are
// finished, and from when to when the finished ones took.
type ServiceCount struct {
	Received, Finished int
	Took               [][2]time.Time
}

// SiteStore is what the sites of apps need. CountService counts the cases of
// a case type in an app, archived ones too; Took holds those that finished
// after since.
type SiteStore interface {
	CountService(ctx context.Context, app, processKey string, since time.Time) (*ServiceCount, error)
	// DropDocsBefore deletes the records of a kind whose "at" lies before a moment.
	DropDocsBefore(ctx context.Context, kind string, before time.Time) error
}

func (m *Memory) DropDocsBefore(ctx context.Context, kind string, before time.Time) error {
	m = m.at(ctx)
	x := m.id()
	x.mu.Lock()
	defer x.mu.Unlock()
	for k, b := range x.docs[docKind(kind)] {
		var v struct {
			At time.Time `json:"at"`
		}
		if json.Unmarshal(b, &v) == nil && !v.At.IsZero() && v.At.Before(before) {
			delete(x.docs[docKind(kind)], k)
			m.forget(docKind(kind), k)
		}
	}
	return nil
}

func (p *Postgres) DropDocsBefore(ctx context.Context, kind string, before time.Time) error {
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind=$2 AND (data->>'at')::timestamptz < $3`, p.tenant(ctx), docKind(kind), before)
}

func (m *Memory) CountService(ctx context.Context, app, processKey string, since time.Time) (*ServiceCount, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	out := &ServiceCount{}
	for _, c := range m.cases {
		if c.App != app || c.ProcessKey != processKey || c.Test || c.Unnumbered {
			continue
		}
		out.Received++
		if c.Status == "completed" {
			out.Finished++
			if c.Erased == nil && c.UpdatedAt.After(since) { // erasing it changed the time
				out.Took = append(out.Took, [2]time.Time{c.UpdatedAt.Add(-c.Ran()), c.UpdatedAt})
			}
		}
	}
	return out, nil
}

func (p *Postgres) CountService(ctx context.Context, app, processKey string, since time.Time) (*ServiceCount, error) {
	const from = `(SELECT status, created_at + make_interval(secs => COALESCE((data->>'closedFor')::float8, 0)) AS began, CASE WHEN data->'erased' IS NULL THEN (data->>'updatedAt')::timestamptz END AS done FROM %s
		WHERE tenant_id=$1 AND process_key=$3 AND data->>'app'=$2 AND COALESCE(data->>'test','')<>'true' AND COALESCE(data->>'unnumbered','')<>'true')`
	all := "(" + fmt.Sprintf(from, "cm_case") + " UNION ALL " + fmt.Sprintf(from, "cm_case_archive") + ") x"
	out := &ServiceCount{}
	if err := p.q(ctx).QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE status='completed') FROM `+all, p.tenant(ctx), app, processKey).Scan(&out.Received, &out.Finished); err != nil {
		return nil, err
	}
	rows, err := p.q(ctx).Query(ctx, `SELECT began, done FROM `+all+` WHERE status='completed' AND done > $4 ORDER BY done DESC LIMIT 5000`, p.tenant(ctx), app, processKey, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var x [2]time.Time
		if err := rows.Scan(&x[0], &x[1]); err != nil {
			return nil, err
		}
		out.Took = append(out.Took, x)
	}
	return out, rows.Err()
}
