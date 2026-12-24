package app

// Open data: what everybody may take of a dataset without an account. It goes
// out only after the app was published with it and a second person looked at
// exactly this version of it and approved. Rows that are equal in the chosen
// columns count together, and groups with too few rows are left out, so nobody
// can be found in them. Columns with personal, hidden or masked data cannot
// be chosen at all.

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// Licences a data set can have, by the name people know.
var openLicences = []string{"dga", "ccby", "cc0"}

// neverOpen are columns that name one case or one person.
var neverOpen = map[string]bool{"createdBy": true, "title": true}

func cleanOpen(d *store.Dataset, cols map[string]bool) error {
	o := d.Open
	if o.Title.String() == "" {
		o.Title = store.Text{Th: d.Name}
	}
	if o.Least < 1 || o.Least > 1000 {
		return invalid("the smallest group of the open data %q is between 1 and 1000", d.Name)
	}
	if !contains(openLicences, o.Licence) {
		return invalid("choose a licence for the open data %q", d.Name)
	}
	seen := map[string]bool{}
	for _, c := range o.Columns {
		if !cols[c] || neverOpen[c] || seen[c] {
			return invalid("a column of the open data %q cannot be used", d.Name)
		}
		seen[c] = true
	}
	return nil
}

// closedFields are the fields of a case type that must not leave: personal,
// hidden for somebody, masked, or with a record of who looks.
func (s *Service) closedFields(ctx context.Context, process string) (map[string]bool, error) {
	vs, err := s.S.ListVersions(ctx, process)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, v := range vs {
		for _, f := range s.CaseFields(ctx, v) { // also of forms without a model
			if f.Personal != "" || slices.ContainsFunc(f.Columns, func(c store.DataField) bool { return c.Personal != "" }) {
				out[f.Key] = true
			}
		}
		for k := range s.personalFields(ctx, v.ID) {
			out[k] = true
		}
		for k, r := range s.fieldRules(ctx, v.ID, "") {
			if len(r.hidden) > 0 || r.mask || r.logView {
				out[k] = true
			}
		}
	}
	return out, nil
}

// OpenProblem names a column that cannot be open, or "".
func (s *Service) openProblem(ctx context.Context, d *store.Dataset) (string, error) {
	closed, err := s.closedFields(ctx, d.Process)
	if err != nil {
		return "", err
	}
	for _, f := range d.Open.Columns {
		k := dataField(f)
		if strings.HasPrefix(f, "row.") {
			k = d.Table
		}
		if k != "" && closed[k] || neverOpen[f] {
			for _, c := range d.Columns {
				if c.Field == f {
					return firstNonEmpty(c.Label, f), nil
				}
			}
			return f, nil
		}
	}
	return "", nil
}

// OpenApproval says that somebody looked at one version of an open data set.
type OpenApproval struct {
	Sum string    `json:"sum"`
	By  string    `json:"by"`
	At  time.Time `json:"at"`
}

func openKey(app, key string) string { return app + "/" + key }

// openSum stands for everything that decides what goes out.
func openSum(d *store.Dataset) string {
	b, _ := json.Marshal([]any{d.Process, d.Table, d.Columns, d.Where, d.Open})
	return hashCode(string(b))
}

// OpenState is an open data set as the people of the app see it.
type OpenState struct {
	Key        string    `json:"key"`
	Name       string    `json:"name"`
	State      string    `json:"state"` // wait | open
	By         string    `json:"by,omitempty"`
	At         time.Time `json:"at,omitzero"`
	MayApprove bool      `json:"mayApprove"`
	MayEnd     bool      `json:"mayEnd"`
}

// publisher is who asked for the release in use, the first of the two people.
func (s *Service) publisher(ctx context.Context, a *store.App) string {
	r, err := s.S.GetAppRelease(ctx, a.Key, a.Live)
	if err != nil {
		return ""
	}
	return r.RequestedBy
}

func (s *Service) OpenStates(ctx context.Context, by Actor, app string) ([]OpenState, error) {
	a, err := s.dataApp(ctx, by, app)
	if err != nil {
		return nil, err
	}
	out := []OpenState{}
	la := s.liveApps(ctx)[app]
	if la == nil {
		return out, nil
	}
	made := s.publisher(ctx, a)
	for i := range la.content.Datasets {
		d := &la.content.Datasets[i]
		if d.Open == nil {
			continue
		}
		x := OpenState{Key: d.Key, Name: d.Name, State: "wait", MayApprove: s.mayDecide(by, a) && made != "" && made != by.ID}
		if ok := s.approvedOpen(ctx, app, d); ok != nil {
			x.State, x.By, x.At, x.MayApprove, x.MayEnd = "open", s.nameOf(ctx, ok.By), ok.At, false, s.mayDecide(by, a) || mayOwn(by, a)
		}
		out = append(out, x)
	}
	return out, nil
}

func (s *Service) approvedOpen(ctx context.Context, app string, d *store.Dataset) *OpenApproval {
	var ok OpenApproval
	if d.Open == nil || s.S.GetDoc(ctx, "opendata", openKey(app, d.Key), &ok) != nil || ok.Sum != openSum(d) {
		return nil
	}
	return &ok
}

// DecideOpen lets an open data set out, or takes it back at once.
func (s *Service) DecideOpen(ctx context.Context, by Actor, app, key string, open bool) error {
	a, err := s.dataApp(ctx, by, app)
	if err != nil {
		return err
	}
	d, err := s.liveOpen(ctx, app, key)
	if err != nil {
		return err
	}
	ctx = engine.WithApp(ctx, app)
	if !open {
		if !s.mayDecide(by, a) && !mayOwn(by, a) {
			return ErrForbidden
		}
		return s.record(ctx, by, "dataset.close", "dataset", openKey(app, key), map[string]any{"name": d.Name}, func(ctx context.Context) error {
			return s.S.DeleteDoc(ctx, "opendata", openKey(app, key))
		})
	}
	if !s.mayDecide(by, a) {
		return ErrForbidden
	}
	if made := s.publisher(ctx, a); made == "" || made == by.ID {
		return conflict("a second person has to approve open data: not the one who published the app")
	}
	if bad, err := s.openProblem(ctx, d); err != nil {
		return err
	} else if bad != "" {
		return invalid("the column %q holds personal or protected data and cannot be open", bad)
	}
	return s.record(ctx, by, "dataset.open", "dataset", openKey(app, key), map[string]any{"name": d.Name, "columns": d.Open.Columns, "least": d.Open.Least}, func(ctx context.Context) error {
		return s.S.PutDoc(ctx, "opendata", openKey(app, key), OpenApproval{Sum: openSum(d), By: by.ID, At: s.Now()})
	})
}

func (s *Service) liveOpen(ctx context.Context, app, key string) (*store.Dataset, error) {
	la := s.liveApps(ctx)[app]
	if la == nil || la.app.Status != "live" {
		return nil, store.ErrNotFound
	}
	i := slices.IndexFunc(la.content.Datasets, func(d store.Dataset) bool { return d.Key == key && d.Open != nil })
	if i < 0 {
		return nil, store.ErrNotFound
	}
	return &la.content.Datasets[i], nil
}

// ---- what everybody gets

// OpenTable is an open data set as it goes out.
type OpenTable struct {
	App     string     `json:"app"`
	AppID   string     `json:"appId,omitempty"`
	Key     string     `json:"key"`
	Title   store.Text `json:"title"`
	About   store.Text `json:"about"`
	Licence string     `json:"licence"`
	AppName store.Text `json:"appName"`
	At      time.Time  `json:"at"` // when the figures were worked out
	Cols    []DataCol  `json:"cols"`
	Rows    [][]any    `json:"rows"`
	Total   int        `json:"total"`
	Hidden  bool       `json:"hidden"` // small groups were left out
	Least   int        `json:"least"`
}

// openTables keeps what was worked out for a while: the pages are open to
// everybody, and the work must not be done for each of them.
type openTables struct {
	mu sync.Mutex
	m  map[string]*OpenTable
}

const openFor = 15 * time.Minute

var openCache = &openTables{m: map[string]*OpenTable{}}

// openRows puts equal rows together: a column with a number is added up, the
// others tell the groups apart. Groups below least are left out.
func openRows(d *DataRows, columns []string, least int) ([]DataCol, [][]any, bool) {
	var by, sum []int
	cols := []DataCol{}
	for _, f := range columns {
		if i := slices.IndexFunc(d.Cols, func(c DataCol) bool { return c.Field == f }); i > 0 && d.Cols[i].Kind != "number" {
			by, cols = append(by, i), append(cols, d.Cols[i])
		}
	}
	cols = append(cols, DataCol{Field: "count", Name: "จำนวน", Label: "จำนวน", Kind: "int"})
	for _, f := range columns {
		if i := slices.IndexFunc(d.Cols, func(c DataCol) bool { return c.Field == f }); i > 0 && d.Cols[i].Kind == "number" {
			sum, cols = append(sum, i), append(cols, d.Cols[i])
		}
	}
	type group struct {
		key  []any
		n    int
		sums []float64
		with []int // rows that have the number
	}
	gs, order := map[string]*group{}, []*group{}
	for _, r := range d.Rows {
		key := make([]any, len(by))
		for i, c := range by {
			key[i] = r[c]
			if t, ok := r[c].(string); ok && d.Cols[c].Kind == "time" { // the hour could tell who it was
				key[i], _, _ = strings.Cut(t, "T")
			}
		}
		b, _ := json.Marshal(key)
		g := gs[string(b)]
		if g == nil {
			g = &group{key: key, sums: make([]float64, len(sum)), with: make([]int, len(sum))}
			gs[string(b)] = g
			order = append(order, g)
		}
		g.n++
		for i, c := range sum {
			if x, ok := r[c].(float64); ok {
				g.sums[i] += x
				g.with[i]++
			}
		}
	}
	rows, hidden := [][]any{}, false
	for _, g := range order {
		if g.n < least {
			hidden = true
			continue
		}
		r := append(slices.Clone(g.key), float64(g.n))
		for i, x := range g.sums {
			if g.with[i] < least { // the sum of a few is as telling as a small group
				hidden = hidden || g.with[i] > 0
				r = append(r, nil)
				continue
			}
			r = append(r, round(x))
		}
		rows = append(rows, r)
	}
	slices.SortStableFunc(rows, func(a, b []any) int {
		for i := range by {
			if c := compareCells(a[i], b[i]); c != 0 {
				return c
			}
		}
		return 0
	})
	for i := range cols {
		if cols[i].Kind == "time" {
			cols[i].Kind = "date"
		}
	}
	return cols, rows, hidden
}

// OpenDataList is the catalogue.
func (s *Service) OpenDataList(ctx context.Context) []OpenTable {
	out := []OpenTable{}
	for _, la := range s.liveApps(ctx) {
		if la.app.Status != "live" {
			continue
		}
		for i := range la.content.Datasets {
			d := &la.content.Datasets[i]
			if ok := s.approvedOpen(ctx, la.app.Key, d); ok != nil {
				out = append(out, OpenTable{App: la.app.Key, AppID: la.app.ID, Key: d.Key, Title: d.Open.Title, About: d.Open.About, Licence: d.Open.Licence, AppName: la.content.Name, At: ok.At, Least: d.Open.Least, Cols: []DataCol{}, Rows: [][]any{}})
			}
		}
	}
	slices.SortFunc(out, func(a, b OpenTable) int {
		return cmp.Or(strings.Compare(a.Title.String(), b.Title.String()), strings.Compare(a.App+a.Key, b.App+b.Key))
	})
	return out
}

// OpenData is one open data set with its rows.
func (s *Service) OpenData(ctx context.Context, app, key string) (*OpenTable, error) {
	d, err := s.liveOpen(ctx, app, key)
	if err != nil {
		return nil, err
	}
	if s.approvedOpen(ctx, app, d) == nil {
		return nil, store.ErrNotFound
	}
	// a field may have become personal since it was approved
	if bad, err := s.openProblem(ctx, d); err != nil {
		return nil, err
	} else if bad != "" {
		return nil, store.ErrNotFound
	}
	at := strings.Join([]string{s.tenantOf(ctx), app, key, openSum(d)}, "|")
	openCache.mu.Lock()
	defer openCache.mu.Unlock() // one after the other: the second one finds it done
	if x := openCache.m[at]; x != nil && s.Now().Sub(x.At) < openFor && !s.Now().Before(x.At) {
		return x, nil
	}
	x, err := s.openTable(ctx, app, d)
	if err != nil {
		return nil, err
	}
	if len(openCache.m) > 200 {
		clear(openCache.m)
	}
	openCache.m[at] = x
	return x, nil
}

func (s *Service) openTable(ctx context.Context, app string, d *store.Dataset) (*OpenTable, error) {
	// the server reads: which columns go out was checked above
	rows, err := s.runDataset(engine.WithApp(ctx, app), SystemActor("system", RoleAdmin), d, "")
	if err != nil {
		return nil, err
	}
	x := &OpenTable{App: app, AppID: s.ID(ctx, store.KindApp, app), Key: d.Key, Title: d.Open.Title, About: d.Open.About, Licence: d.Open.Licence, At: s.Now(), Least: d.Open.Least}
	if la := s.liveApps(ctx)[app]; la != nil {
		x.AppName = la.content.Name
	}
	x.Cols, x.Rows, x.Hidden = openRows(rows, d.Open.Columns, d.Open.Least)
	x.Total = len(x.Rows)
	return x, nil
}

// PreviewOpen shows the people of the app what would go out.
func (s *Service) PreviewOpen(ctx context.Context, by Actor, app string, d store.Dataset) (*OpenTable, error) {
	if _, err := s.dataApp(ctx, by, app); err != nil {
		return nil, err
	}
	if d.Open == nil {
		return nil, invalid("the data set is not meant for everybody")
	}
	d.Key, d.Name = "preview", firstNonEmpty(d.Name, "preview")
	if err := cleanDatasets([]store.Dataset{d}); err != nil {
		return nil, err
	}
	if !superuser(by) && !s.TypeAccess(ctx, by, d.Process).Can("view") {
		return nil, ErrForbidden
	}
	if bad, err := s.openProblem(ctx, &d); err != nil {
		return nil, err
	} else if bad != "" {
		return nil, invalid("the column %q holds personal or protected data and cannot be open", bad)
	}
	x, err := s.openTable(ctx, app, &d)
	if err == nil {
		x.Rows = x.Rows[:min(len(x.Rows), 20)]
	}
	return x, err
}
