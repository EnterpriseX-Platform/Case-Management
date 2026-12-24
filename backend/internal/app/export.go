package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// packer writes the files of a solution pack (.cmpack).
type packer struct {
	s    *Service
	buf  bytes.Buffer
	z    *zip.Writer
	seen map[string]bool
	form map[string]int // the forms packed, with their revision
}

func (s *Service) newPacker() *packer {
	p := &packer{s: s, seen: map[string]bool{}, form: map[string]int{}}
	p.z = zip.NewWriter(&p.buf)
	return p
}

func (p *packer) put(name string, v any) error {
	if p.seen[name] {
		return nil
	}
	p.seen[name] = true
	w, err := p.z.Create(name)
	if err != nil {
		return err
	}
	if s, ok := v.(string); ok {
		_, err = w.Write([]byte(s))
		return err
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func (p *packer) screen(ctx context.Context, key string) error {
	sc, err := p.s.S.GetScreen(ctx, key)
	if err != nil {
		if isNotFound(err) {
			return nil
		}
		return err
	}
	if err := p.pictures(ctx, sc.Layout); err != nil {
		return err
	}
	return p.put("screens/"+key+".json", map[string]any{"key": sc.Key, "name": sc.Name, "kind": sc.Kind, "roles": sc.Roles, "process": sc.Process, "layout": sc.Layout})
}

// pictures puts the pictures of a page into its layout; the place it is
// imported to keeps them as files of its own.
func (p *packer) pictures(ctx context.Context, layout map[string]any) error {
	return eachPicture(layout, func(cm, m map[string]any, at string) error {
		fid, _ := m["id"].(string)
		fs, err := p.s.files()
		if err != nil {
			return err
		}
		f, err := fs.GetFile(ctx, fid)
		if err != nil || f.Deleted {
			delete(cm, at)
			return nil
		}
		data, err := p.s.getBlob(ctx, fs, f)
		if err != nil {
			return err
		}
		cm[at] = map[string]any{"name": f.Name, "data": base64.StdEncoding.EncodeToString(data)}
		return nil
	})
}

// process adds a version of a case type with every form and screen it uses,
// and returns its line in the manifest.
func (p *packer) process(ctx context.Context, key, vid string, variant ...string) (map[string]any, *store.Version, error) {
	s := p.s
	pd, err := s.S.GetProcess(ctx, key)
	if err != nil {
		return nil, nil, err
	}
	v, err := s.S.GetVersion(ctx, vid)
	if err != nil || v.ProcessKey != key {
		return nil, nil, invalid("version does not belong to %s", key)
	}
	binds, err := s.S.GetBindings(ctx, vid)
	if err != nil {
		return nil, nil, err
	}
	forms := map[string]bool{}
	screens := map[string]bool{}
	for _, b := range binds {
		if b.FormKey != "" {
			forms[b.FormKey] = true
		}
		if b.ScreenKey != "" {
			screens[b.ScreenKey] = true
		}
	}
	if x, _, err := s.Process(ctx, vid); err == nil {
		for _, n := range x.Nodes {
			for _, f := range stepForms(n) {
				forms[f] = true
			}
		}
	}
	if v.Model != nil {
		for _, a := range v.Model.Actions {
			if a.FormKey != "" {
				forms[a.FormKey] = true
			}
		}
	}
	for _, k := range extraForms(v.Model) {
		forms[k] = true
	}
	// the forms as this version keeps them. Two versions in one pack can keep
	// different revisions of a form: the second goes under a name of its own.
	packed := map[string]*store.Form{}
	flow, model := v.BPMN, v.Model
	for _, k := range keysOf(forms) {
		f, err := s.FormOf(ctx, vid, k)
		if err != nil {
			if isNotFound(err) {
				continue
			}
			return nil, nil, err
		}
		if rev, ok := p.form[k]; ok && rev != f.Version {
			x := *f
			x.Key, x.Name = fmt.Sprintf("%s-r%d", k, f.Version), fmt.Sprintf("%s (%d)", f.Name, f.Version)
			f = &x
			flow = renameForm(flow, k, f.Key)
			binds = slices.Clone(binds)
			for i := range binds {
				if binds[i].FormKey == k {
					binds[i].FormKey = f.Key
				}
			}
			if model != nil {
				m := *model
				m.Actions = slices.Clone(m.Actions)
				for i := range m.Actions {
					if m.Actions[i].FormKey == k {
						m.Actions[i].FormKey = f.Key
					}
				}
				if m.Extra != nil {
					e := *m.Extra
					e.Forms, e.Templates = slices.Clone(e.Forms), slices.Clone(e.Templates)
					for i := range e.Forms {
						if e.Forms[i] == k {
							e.Forms[i] = f.Key
						}
					}
					for i := range e.Templates {
						if e.Templates[i].FormKey == k {
							e.Templates[i].FormKey = f.Key
						}
					}
					m.Extra = &e
				}
				m.Data = slices.Clone(m.Data)
				for i := range m.Data {
					if m.Data[i].Form == k {
						m.Data[i].Form = f.Key
					}
				}
				model = &m
			}
		}
		p.form[f.Key] = f.Version
		packed[f.Key] = f
	}
	file := key + strings.Join(variant, "") // another version of a type in the same pack
	proc := map[string]any{"key": key, "name": pd.Name, "category": pd.Category, "parentKey": pd.ParentKey,
		"numberPrefix": pd.NumberPrefix, "fiscalYear": v.FiscalYear, "bpmn": "flows/" + file + ".bpmn"}
	if len(variant) > 0 {
		proc["variant"] = variant[0]
	}
	if pd.Number != nil {
		proc["number"] = pd.Number
	}
	if r := s.packedRounds(ctx, key); r != nil {
		proc["rounds"] = r
	}
	if c := s.packedClock(ctx, key); c != nil {
		proc["clock"] = c
		for _, r := range c.Rules {
			if err := p.addList(ctx, r.For.List); err != nil {
				return nil, nil, err
			}
		}
	}
	if err := p.put("flows/"+file+".bpmn", flow); err != nil {
		return nil, nil, err
	}
	if len(binds) > 0 {
		proc["bindings"] = "bindings/" + file + ".json"
		if err := p.put("bindings/"+file+".json", binds); err != nil {
			return nil, nil, err
		}
	}
	if model != nil {
		proc["model"] = "models/" + file + ".json"
		if err := p.put("models/"+file+".json", model); err != nil {
			return nil, nil, err
		}
		if err := p.modelLists(ctx, model); err != nil {
			return nil, nil, err
		}
	}
	for k, f := range packed {
		schema, err := p.formPack(ctx, f.Schema)
		if err != nil {
			return nil, nil, err
		}
		if err := p.put("forms/"+k+".json", map[string]any{"key": f.Key, "name": f.Name, "schema": schema}); err != nil {
			return nil, nil, err
		}
		if err := p.formLists(ctx, f); err != nil {
			return nil, nil, err
		}
	}
	for _, k := range keysOf(screens) {
		if err := p.screen(ctx, k); err != nil {
			return nil, nil, err
		}
	}
	return proc, v, nil
}

// renameForm lets the steps of a flow ask another form.
func renameForm(flow, was, now string) string {
	key, to := regexp.QuoteMeta(xmlText.Replace(was)), "${1}"+strings.ReplaceAll(xmlText.Replace(now), "$", "$$")+"${2}"
	flow = regexp.MustCompile(`(:form\s*=\s*["'])`+key+`(["'])`).ReplaceAllString(flow, to)
	const q = `(?:"|&quot;|&#34;)` // the settings of a group are JSON in an attribute
	return regexp.MustCompile(`(`+q+`chairForm`+q+`\s*:\s*`+q+`)`+key+`(`+q+`)`).ReplaceAllString(flow, to)
}

var xmlText = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

// ExportApp packages a case type version as a solution pack that the importer
// (or `cm push`) reads back: flow, case model, step screens and every form /
// screen they reference. Use it to move a case type between environments or
// keep it in git.
func (s *Service) ExportApp(ctx context.Context, key, vid string) ([]byte, string, error) {
	p := s.newPacker()
	proc, v, err := p.process(ctx, key, vid)
	if err != nil {
		return nil, "", err
	}
	if err := p.put("manifest.json", map[string]any{"name": proc["name"], "version": fmt.Sprintf("v%d", v.No),
		"processes": []any{proc}, "forms": []string{"forms/*.json"}, "screens": []string{"screens/*.json"}, "lists": []string{"lists/*.json"}}); err != nil {
		return nil, "", err
	}
	if err := p.z.Close(); err != nil {
		return nil, "", err
	}
	return p.buf.Bytes(), fmt.Sprintf("%s-v%d.cmpack", key, v.No), nil
}

// variantOf names a further version of a case type in a pack.
func variantOf(no int) string { return fmt.Sprintf("~v%d", no) }

// AppFile is an app in a pack: what a release holds, with the case types
// named by key. Who may open the app and people by name stay behind.
type AppFile struct {
	Key       string           `json:"key"`
	Content   store.AppContent `json:"content"`
	Calendars []CalendarFile   `json:"calendars,omitempty"`
}

// ExportWholeApp packages an app in one file: its case types, pages,
// dashboards, menu, roles and look. The draft is what is packed.
func (s *Service) ExportWholeApp(ctx context.Context, by Actor, key string) ([]byte, string, error) {
	a, err := s.S.GetApp(ctx, key)
	if err != nil {
		return nil, "", err
	}
	if !s.mayDesign(by, a) {
		return nil, "", ErrForbidden
	}
	p := s.newPacker()
	var procs []any
	c, err := s.freeze(ctx, a.Draft)
	if err != nil {
		return nil, "", err
	}
	cals, err := s.packCalendars(ctx, key)
	if err != nil {
		return nil, "", err
	}
	c.Menu = slices.Clone(c.Menu)
	for i := range c.Menu { // a calendar that is not of the app stays here: there the entry shows those of the app
		if m := &c.Menu[i]; m.Kind == "calendar" && !slices.ContainsFunc(cals, func(f CalendarFile) bool { return f.ID == m.Ref }) {
			m.Ref = ""
		}
	}
	parts := make([]store.AppPart, 0, len(c.Parts))
	for _, x := range c.Parts {
		proc, _, err := p.process(ctx, x.Process, x.VersionID)
		if err != nil {
			return nil, "", err
		}
		if x.Pick != nil {
			k := *x.Pick
			k.Rules = slices.Clone(k.Rules)
			if k.On {
				for _, y := range x.Each()[1:] {
					other, _, err := p.process(ctx, y.Process, y.VersionID, variantOf(y.VersionNo))
					if err != nil {
						return nil, "", err
					}
					procs = append(procs, other)
				}
			} else {
				k.Rules = nil // versions nobody uses
			}
			for i := range k.Rules {
				if k.Rules[i].VersionID == x.VersionID {
					k.Rules[i].VersionNo = 0
				}
				k.Rules[i].VersionID = ""
			}
			x.Pick = &k
		}
		procs = append(procs, proc)      // last: the newest draft where it is imported is the usual one
		x.VersionID, x.VersionNo = "", 0 // versions are numbered anew where it is imported
		parts = append(parts, x)
	}
	c.Parts = parts
	for _, sc := range c.Screens {
		if err := p.screen(ctx, sc.Key); err != nil {
			return nil, "", err
		}
	}
	for _, d := range c.Dashboards {
		d.Owner, d.UID = "", ""
		d.Report = nil // people's addresses
		d.Rev, d.UpdatedBy = 0, ""
		if err := p.put("dashboards/"+d.ID+".json", d); err != nil {
			return nil, "", err
		}
	}
	for _, t := range c.Reports {
		t.UID, t.Owner, t.Roles, t.Rev, t.UpdatedBy = "", "", nil, 0, ""
		if err := p.put("reports/"+t.ID+".json", t); err != nil {
			return nil, "", err
		}
	}
	c.Lists = s.packLists(ctx, slices.Concat(c.Lists, c.Views)) // shared views its pages show become lists of the app
	for i := range c.Lists {
		c.Lists[i].UID = ""
	}
	c.Screens, c.Dashboards, c.Reports, c.Views = nil, nil, nil, nil
	c.Linked = withoutHands(c.Linked)
	if err := p.put("app.json", AppFile{Key: key, Content: c, Calendars: cals}); err != nil {
		return nil, "", err
	}
	manifest := map[string]any{"name": c.Name.String(), "version": fmt.Sprintf("r%d", a.Live), "app": "app.json", "processes": procs,
		"forms": []string{"forms/*.json"}, "screens": []string{"screens/*.json"}, "dashboards": []string{"dashboards/*.json"}, "reports": []string{"reports/*.json"}, "lists": []string{"lists/*.json"}}
	if len(c.Linked) > 0 { // an older program would drop them without a word
		manifest["requires"] = []string{"linked"}
	}
	if err := p.put("manifest.json", manifest); err != nil {
		return nil, "", err
	}
	if err := p.z.Close(); err != nil {
		return nil, "", err
	}
	if err := s.audit(ctx, by, "app.export", "app", key, nil); err != nil {
		return nil, "", err
	}
	return p.buf.Bytes(), key + ".cmpack", nil
}

// packLists adds the shared lists whose cases a band of these counts. A list
// that counts one no longer there stands without its band, else the pack could
// not be imported.
func (s *Service) packLists(ctx context.Context, vs []store.WorkView) []store.WorkView {
	for i := 0; i < len(vs); i++ { // those added may count others themselves
		if vs[i].Summary == nil || vs[i].Summary.Of == "" {
			continue
		}
		of := vs[i].Summary.Of
		if slices.ContainsFunc(vs, func(v store.WorkView) bool { return v.ID == of }) {
			continue
		}
		if v := s.sharedList(ctx, of); v != nil {
			vs = append(vs, *v)
			continue
		}
		if vs[i].Summary = nil; vs[i].Card != nil && vs[i].Card.State == "summary" {
			card := *vs[i].Card
			card.State = "stage"
			vs[i].Card = &card
		}
	}
	return vs
}

// ImportAppDraft puts an app from a pack into the draft of the app at its
// address, which is made when it is not there. Nothing changes for the people
// using the app until the draft is published.
func (s *Service) ImportAppDraft(ctx context.Context, by Actor, f *AppFile, versions map[string]string) (*store.App, error) {
	a, err := s.S.GetApp(ctx, f.Key)
	if isNotFound(err) {
		a, err = s.CreateApp(ctx, by, f.Key, f.Content.Name)
	}
	if err != nil {
		return nil, err
	}
	c := f.Content
	c.Parts = append([]store.AppPart(nil), c.Parts...)
	for i, p := range c.Parts {
		vid := versions[p.Process]
		if vid == "" { // not in the pack: the version the app had, or the published one
			if old := partOf(&a.Draft, p.Process); old != nil {
				vid = old.VersionID
			} else if v, err := s.ResolveVersion(ctx, p.Process, 0); err == nil {
				vid = v.ID
			}
		}
		c.Parts[i].VersionID = vid
		if p.Pick != nil {
			k := *p.Pick
			k.Rules = nil
			for _, r := range p.Pick.Rules {
				if r.VersionID = vid; r.VersionNo != 0 {
					r.VersionID = versions[p.Process+variantOf(r.VersionNo)]
				}
				if r.VersionID != "" {
					k.Rules = append(k.Rules, r)
				}
			}
			c.Parts[i].Pick = &k
		}
	}
	// roles of the organisation are named by each organisation itself: keep
	// what was chosen here, and of the pack only names that exist here
	known := map[string]bool{}
	if rs, err := s.RoleNames(ctx); err == nil {
		for _, r := range rs {
			known[r] = true
		}
	}
	c.Roles = append([]store.AppRole(nil), c.Roles...)
	for i := range c.Roles {
		var keep []string
		for _, r := range c.Roles[i].Roles {
			if known[r] {
				keep = append(keep, r)
			}
		}
		for _, old := range a.Draft.Roles {
			if old.Key == c.Roles[i].Key && len(old.Roles) > 0 {
				keep = old.Roles
			}
		}
		c.Roles[i].Roles = keep
	}
	if len(f.Calendars) > 0 {
		if !s.mayDesign(by, a) {
			return nil, ErrForbidden
		}
		at, err := s.importCalendars(ctx, by, f.Key, f.Calendars)
		if err != nil {
			return nil, err
		}
		c.Menu = calendarsAt(c.Menu, at)
	}
	return s.SaveApp(ctx, by, f.Key, AppEdit{Rev: a.Rev, Draft: &c})
}
