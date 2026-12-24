package store

import (
	"context"
	"fmt"
	"strings"
)

// More kinds a stamp can be asked for, beside those that have ids.
const (
	KindVersion  = "version" // tables of their own
	KindBinding  = "binding"
	KindListRows = "x.listrows"
)

// StampStore says cheaply whether something changed, so that what was worked
// out of many records can be kept for as long as they stay the same.
type StampStore interface {
	// Stamp is another word after a record of these kinds was written or
	// deleted, by whichever process. It is the word of the records as they are:
	// taking away what was just added may give the word from before again. It
	// knows the kinds of stampTables.
	Stamp(ctx context.Context, kinds ...string) (string, error)
}

// stampTables are the kinds a stamp can be asked for and where they are kept.
// Memory counts the writes of these alone (touch): one more kind needs both.
var stampTables = map[string]string{KindProcess: "cm_process", KindVersion: "cm_version", KindBinding: "cm_binding", KindForm: "cm_form",
	KindOrg: "cm_doc", KindList: "cm_doc", KindListRows: "cm_doc"}

func errNoStamp(kind string) error { return fmt.Errorf("things of kind %q have no stamp", kind) }

func (m *Memory) touch(kind string) {
	m.idMu.Lock()
	defer m.idMu.Unlock()
	if m.wrote == nil {
		m.wrote = map[string]int{}
	}
	m.wrote[kind]++
}

func (m *Memory) Stamp(ctx context.Context, kinds ...string) (string, error) {
	m = m.at(ctx)
	m.idMu.Lock()
	defer m.idMu.Unlock()
	n := 0
	for _, k := range kinds {
		if stampTables[k] == "" {
			return "", errNoStamp(k)
		}
		n += m.wrote[k]
	}
	return fmt.Sprintf("%p %d", m, n), nil
}

// Stamp looks at the rows and not at what is in them: every write leaves a row
// of another transaction (xmin) or, twice in one, at another place (ctid).
func (p *Postgres) Stamp(ctx context.Context, kinds ...string) (string, error) {
	docs, parts := []string{}, []string{`SELECT 'doc '||xmin::text||' '||ctid::text AS x FROM cm_doc WHERE tenant_id=$1 AND kind=ANY($2::text[])`}
	for _, k := range kinds {
		switch t := stampTables[k]; t {
		case "":
			return "", errNoStamp(k)
		case "cm_doc":
			docs = append(docs, k)
		default:
			parts = append(parts, `SELECT '`+t+` '||xmin::text||' '||ctid::text FROM `+t+` WHERE tenant_id=$1`)
		}
	}
	var out string
	err := p.q(ctx).QueryRow(ctx, `SELECT count(*)::text||':'||COALESCE(sum(hashtextextended(x,7)::numeric),0)::text FROM (`+strings.Join(parts, " UNION ALL ")+`) r`,
		p.tenant(ctx), docs).Scan(&out)
	return out, err
}
