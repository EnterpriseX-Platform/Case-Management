package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// packer writes the files of a solution pack (.cmpack).
type packer struct {
	s    *Service
	buf  bytes.Buffer
	z    *zip.Writer
	seen map[string]bool
}

func (s *Service) newPacker() *packer {
	p := &packer{s: s, seen: map[string]bool{}}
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
	rows, _ := layout["rows"].([]any)
	for _, r := range rows {
		rm, _ := r.(map[string]any)
		cols, _ := rm["cols"].([]any)
		for _, c := range cols {
			cm, _ := c.(map[string]any)
			m, ok := cm["image"].(map[string]any)
			if !ok {
				continue
			}
			fid, _ := m["id"].(string)
			fs, err := p.s.files()
			if err != nil {
				return err
			}
			f, err := fs.GetFile(ctx, fid)
			if err != nil || f.Deleted {
				delete(cm, "image")
				continue
			}
			data, err := p.s.getBlob(ctx, fs, f)
			if err != nil {
				return err
			}
			cm["image"] = map[string]any{"name": f.Name, "data": base64.StdEncoding.EncodeToString(data)}
		}
	}
	return nil
}

// process adds a version of a case type with every form and screen it uses,
// and returns its line in the manifest.
func (p *packer) process(ctx context.Context, key, vid string) (map[string]any, *store.Version, error) {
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
			if f := n.Ext["form"]; f != "" {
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
	proc := map[string]any{"key": key, "name": pd.Name, "category": pd.Category, "parentKey": pd.ParentKey,
		"numberPrefix": pd.NumberPrefix, "fiscalYear": v.FiscalYear, "bpmn": "flows/" + key + ".bpmn"}
	if err := p.put("flows/"+key+".bpmn", v.BPMN); err != nil {
		return nil, nil, err
	}
	if len(binds) > 0 {
		proc["bindings"] = "bindings/" + key + ".json"
		if err := p.put("bindings/"+key+".json", binds); err != nil {
			return nil, nil, err
		}
	}
	if v.Model != nil {
		proc["model"] = "models/" + key + ".json"
		if err := p.put("models/"+key+".json", v.Model); err != nil {
			return nil, nil, err
		}
	}
	for _, k := range keysOf(forms) {
		f, err := s.S.GetForm(ctx, k)
		if err != nil {
			if isNotFound(err) {
				continue
			}
			return nil, nil, err
		}
		if err := p.put("forms/"+k+".json", map[string]any{"key": f.Key, "name": f.Name, "schema": f.Schema}); err != nil {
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
		"processes": []any{proc}, "forms": []string{"forms/*.json"}, "screens": []string{"screens/*.json"}}); err != nil {
		return nil, "", err
	}
	if err := p.z.Close(); err != nil {
		return nil, "", err
	}
	return p.buf.Bytes(), fmt.Sprintf("%s-v%d.cmpack", key, v.No), nil
}

// AppFile is an app in a pack: what a release holds, with the case types
// named by key. Who may open the app and people by name stay behind.
type AppFile struct {
	Key     string           `json:"key"`
	Content store.AppContent `json:"content"`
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
	parts := make([]store.AppPart, 0, len(c.Parts))
	for _, x := range c.Parts {
		proc, _, err := p.process(ctx, x.Process, x.VersionID)
		if err != nil {
			return nil, "", err
		}
		procs = append(procs, proc)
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
		d.Owner = ""
		d.Report = nil // people's addresses
		d.Rev, d.UpdatedBy = 0, ""
		if err := p.put("dashboards/"+d.ID+".json", d); err != nil {
			return nil, "", err
		}
	}
	c.Screens, c.Dashboards = nil, nil
	if err := p.put("app.json", AppFile{Key: key, Content: c}); err != nil {
		return nil, "", err
	}
	if err := p.put("manifest.json", map[string]any{"name": c.Name.String(), "version": fmt.Sprintf("r%d", a.Live), "app": "app.json", "processes": procs,
		"forms": []string{"forms/*.json"}, "screens": []string{"screens/*.json"}, "dashboards": []string{"dashboards/*.json"}}); err != nil {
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
	return s.SaveApp(ctx, by, f.Key, AppEdit{Rev: a.Rev, Draft: &c})
}
