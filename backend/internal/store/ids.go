package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/jackc/pgx/v5"
)

// Kinds of things that have an id beside their name.
const (
	KindProcess = "process" // a table of its own, like the next two
	KindForm    = "form"
	KindScreen  = "screen"

	KindApp          = "app"
	KindOrg          = "org"
	KindAccess       = "access"
	KindUser         = "user"
	KindQueue        = "queue"
	KindRegistration = "registration"
	KindDashboard    = "dashboard"
	KindReport       = "report_template"
	KindView         = "view"
	KindWebhook      = "webhook"
	KindAssignRule   = "assignrule"

	KindList     = "x.list"
	KindFormPart = "x.formpart"
	KindPurpose  = "x.purpose"
)

var withIDs = map[string]bool{KindProcess: true, KindForm: true, KindScreen: true, KindApp: true, KindOrg: true, KindAccess: true, KindUser: true,
	KindQueue: true, KindRegistration: true, KindDashboard: true, KindReport: true, KindView: true, KindWebhook: true, KindAssignRule: true,
	KindList: true, KindFormPart: true, KindPurpose: true}

// namedByID are kinds whose name was an id all along when the builder made
// them: such a name is the id.
var namedByID = map[string]bool{KindDashboard: true, KindReport: true, KindView: true, KindWebhook: true, KindAssignRule: true}

// Ident is one thing by both of its names.
type Ident struct{ ID, Key string }

// IDStore finds things by their id. Ids are unique within a tenant and kind,
// never across tenants.
type IDStore interface {
	// Ident finds a thing of the tenant by its id, else by its key. ErrNotFound.
	Ident(ctx context.Context, kind, ref string) (Ident, error)
	// Idents are all of a kind: id by key. Frozen forms (key@rev) are left out.
	Idents(ctx context.Context, kind string) (map[string]string, error)
}

func errNoIDs(kind string) error { return fmt.Errorf("things of kind %q have no ids", kind) }

// refKey is ref as the key of a kind is written.
func refKey(kind, ref string) string {
	switch kind {
	case KindOrg:
		return orgKey(ref)
	case KindRegistration:
		return credKey(ref)
	}
	return ref
}

// frozenForm says whether a key is that of a copy kept for a published version.
func frozenForm(kind, key string) bool { return kind == KindForm && strings.Contains(key, "@") }

// ---- memory

// ident gives the id of kind/key: the one it has, the key itself where that
// was the id all along, else a new one; "" for a queue that only counts whose
// turn it is ("_rr-…"), as in Postgres.
func (m *Memory) ident(kind, key string) string {
	if kind == KindQueue && strings.HasPrefix(key, "_rr-") {
		return ""
	}
	m.idMu.Lock()
	defer m.idMu.Unlock()
	if x := m.ids[kind][key]; x != "" {
		return x
	}
	x := key
	if !namedByID[kind] || !id.Valid(key) {
		x = id.New()
	}
	if m.ids == nil {
		m.ids = map[string]map[string]string{}
	}
	if m.ids[kind] == nil {
		m.ids[kind] = map[string]string{}
	}
	m.ids[kind][key] = x
	return x
}

// forget drops the id of something deleted: made again it gets a new one.
func (m *Memory) forget(kind, key string) {
	m.idMu.Lock()
	defer m.idMu.Unlock()
	delete(m.ids[kind], key)
}

func (m *Memory) Ident(ctx context.Context, kind, ref string) (Ident, error) {
	if !withIDs[kind] {
		return Ident{}, errNoIDs(kind)
	}
	m = m.at(ctx)
	m.idMu.Lock()
	defer m.idMu.Unlock()
	for k, x := range m.ids[kind] {
		if x == ref {
			return Ident{ID: x, Key: k}, nil
		}
	}
	if k := refKey(kind, ref); m.ids[kind][k] != "" {
		return Ident{ID: m.ids[kind][k], Key: k}, nil
	}
	return Ident{}, ErrNotFound
}

func (m *Memory) Idents(ctx context.Context, kind string) (map[string]string, error) {
	if !withIDs[kind] {
		return nil, errNoIDs(kind)
	}
	m = m.at(ctx)
	m.idMu.Lock()
	defer m.idMu.Unlock()
	out := map[string]string{}
	for k, x := range m.ids[kind] {
		if !frozenForm(kind, k) {
			out[k] = x
		}
	}
	return out, nil
}

// laid is v as JSON with its id over whatever it brought along.
func laid(v any, id string) (json.RawMessage, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var x map[string]json.RawMessage
	if err := json.Unmarshal(b, &x); err != nil || x == nil {
		return b, err
	}
	x["id"], _ = json.Marshal(id)
	return json.Marshal(x)
}

// ---- postgres

// Every read of these kinds lays the column over the data: the column is the
// truth, an id in the data is what somebody brought or an older version wrote.
const (
	withID    = `data || jsonb_build_object('id', id)`
	withUID   = `data || jsonb_build_object('uid', id)`
	withAnyID = `CASE WHEN id IS NULL THEN data ELSE ` + withID + ` END` // small records: only some kinds have ids
)

// idRows are the rows of a kind that have an id; the kind is one of withIDs.
func idRows(kind string) string {
	switch kind {
	case KindProcess, KindForm, KindScreen:
		return ` FROM cm_` + kind + ` WHERE tenant_id=$1`
	}
	return ` FROM cm_doc WHERE tenant_id=$1 AND kind='` + kind + `' AND id IS NOT NULL`
}

func (p *Postgres) Ident(ctx context.Context, kind, ref string) (Ident, error) {
	if !withIDs[kind] {
		return Ident{}, errNoIDs(kind)
	}
	var x Ident
	err := p.q(ctx).QueryRow(ctx, `SELECT id, key`+idRows(kind)+` AND (id=$2 OR key=$3) ORDER BY (id=$2) DESC LIMIT 1`,
		p.tenant(ctx), ref, refKey(kind, ref)).Scan(&x.ID, &x.Key)
	if errors.Is(err, pgx.ErrNoRows) {
		return Ident{}, ErrNotFound
	}
	return x, err
}

func (p *Postgres) Idents(ctx context.Context, kind string) (map[string]string, error) {
	if !withIDs[kind] {
		return nil, errNoIDs(kind)
	}
	sql := `SELECT id, key` + idRows(kind)
	if kind == KindForm {
		sql += ` AND strpos(key,'@')=0` // frozenForm
	}
	rows, err := p.q(ctx).Query(ctx, sql, p.tenant(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var x Ident
		if err := rows.Scan(&x.ID, &x.Key); err != nil {
			return nil, err
		}
		out[x.Key] = x.ID
	}
	return out, rows.Err()
}
