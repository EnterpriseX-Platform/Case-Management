// Package starters holds the base modules an organisation can begin with.
//
// A module is a folder here in the format of a solution pack (see
// importer.parsePack) with one more file, starter.json, that says what the
// module is for. A new folder is a new module: no code names one. What a
// module brings are ordinary case types, forms, pages, dashboards and apps
// that are changed on the builder's screens afterwards.
package starters

import (
	"archive/zip"
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

//go:embed */[a-z]*
var folders embed.FS

const about = "starter.json"

// Default are the modules that come with the server.
var Default = New(folders)

// Info is what a module says about itself, and what is in it.
type Info struct {
	Key     string     `json:"key"`
	Order   int        `json:"order"`
	Title   store.Text `json:"title"`
	About   store.Text `json:"about"`   // what people do with it
	BuiltIn store.Text `json:"builtIn"` // what of the subject the platform has without it
	Notes   store.Text `json:"notes"`   // its limits
	Version string     `json:"version"`

	App       string   `json:"app,omitempty"` // address of its app
	CaseTypes []Item   `json:"caseTypes"`
	Contents  Contents `json:"contents"`
	// Problem: the folder cannot be read; the module cannot be chosen
	Problem string `json:"problem,omitempty"`
}

type Item struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// Contents counts what the pack holds.
type Contents struct {
	CaseTypes  int `json:"caseTypes"`
	Forms      int `json:"forms"`
	Pages      int `json:"pages"`
	Dashboards int `json:"dashboards"`
	Reports    int `json:"reports"`
	Lists      int `json:"lists"`
}

// Shelf is a place with module folders.
type Shelf struct {
	fsys fs.FS
	list func() []Info
}

func New(fsys fs.FS) *Shelf {
	s := &Shelf{fsys: fsys}
	s.list = sync.OnceValue(s.read) // the folders are part of the program
	return s
}

// List are the modules in their order.
func (s *Shelf) List() []Info { return slices.Clone(s.list()) }

func (s *Shelf) read() []Info {
	out := []Info{}
	ds, _ := fs.ReadDir(s.fsys, ".")
	for _, d := range ds {
		if _, err := fs.Stat(s.fsys, d.Name()+"/"+about); !d.IsDir() || err != nil {
			continue
		}
		in, _, err := s.open(d.Name())
		if err != nil {
			in.Problem = err.Error()
		}
		out = append(out, in)
	}
	slices.SortStableFunc(out, func(a, b Info) int { return a.Order - b.Order })
	return out
}

func (s *Shelf) open(key string) (Info, *importer.Bundle, error) {
	in := Info{Key: key, CaseTypes: []Item{}}
	raw, err := fs.ReadFile(s.fsys, key+"/"+about)
	if err != nil {
		return in, nil, err
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return in, nil, fmt.Errorf("%s: %w", about, err)
	}
	if in.Key != key {
		in.Key = key
		return in, nil, fmt.Errorf("%s: the key is not the name of the folder", about)
	}
	if in.Title.String() == "" || in.Version == "" {
		return in, nil, fmt.Errorf("%s: a title and a version are needed", about)
	}
	b, err := s.Bundle(key)
	if err != nil {
		return in, nil, err
	}
	for _, p := range b.Processes {
		if !slices.ContainsFunc(in.CaseTypes, func(x Item) bool { return x.Key == p.Key }) { // versions of one type count once
			in.CaseTypes = append(in.CaseTypes, Item{p.Key, p.Name})
		}
	}
	in.Contents = Contents{len(in.CaseTypes), len(b.Forms), len(b.Screens), len(b.Dashboards), len(b.Reports), len(b.Lists)}
	if b.App != nil {
		in.App = b.App.Key
	}
	return in, b, nil
}

// Pack is the folder as the file the ordinary import screen takes.
func (s *Shelf) Pack(key string) ([]byte, error) {
	if !fs.ValidPath(key) || key == "." || strings.Contains(key, "/") {
		return nil, store.ErrNotFound
	}
	if _, err := fs.Stat(s.fsys, key+"/"+about); err != nil {
		return nil, store.ErrNotFound
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	err := fs.WalkDir(s.fsys, key, func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(s.fsys, name)
		if err != nil {
			return err
		}
		w, err := z.Create(strings.TrimPrefix(name, key+"/"))
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	})
	if err == nil {
		err = z.Close()
	}
	return buf.Bytes(), err
}

// Bundle reads a module with the importer's own parser.
func (s *Shelf) Bundle(key string) (*importer.Bundle, error) {
	data, err := s.Pack(key)
	if err != nil {
		return nil, err
	}
	return importer.Parse(key+".cmpack", data, importer.Options{Kind: "pack"})
}

// module is a pack as CreateTenant takes it.
// Import writes what it did into the job.
func (s *Shelf) module(key string) (app.Module, *importer.Bundle, *store.ImportJob, error) {
	in, b, err := s.open(key)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, store.ErrNotFound) {
		return app.Module{}, nil, nil, fmt.Errorf("%w: there is no module %q", app.ErrInvalid, key)
	}
	if err != nil {
		return app.Module{}, nil, nil, fmt.Errorf("%w: the module %q cannot be read: %v", app.ErrInvalid, key, err)
	}
	done := &store.ImportJob{}
	return app.Module{Key: key, Version: in.Version, Title: in.Title, App: b.App,
		Import: func(ctx context.Context, svc *app.Service, by app.Actor) ([]string, error) {
			job, err := importer.Commit(ctx, svc, by, b, path.Base(key)+" "+in.Version)
			if err != nil {
				return nil, err
			}
			*done = *job
			vids, _ := job.Summary["versions"].([]string)
			return vids, nil
		}}, b, done, nil
}

// Modules are the chosen modules, each once and in the order of the shelf.
func (s *Shelf) Modules(keys []string) ([]app.Module, error) {
	order, seen := map[string]int{}, map[string]bool{}
	for i, x := range s.list() {
		order[x.Key] = i
	}
	keys = slices.DeleteFunc(slices.Clone(keys), func(k string) bool {
		twice := seen[k]
		seen[k] = true
		return twice
	})
	slices.SortStableFunc(keys, func(a, b string) int { return order[a] - order[b] })
	var out []app.Module
	for _, k := range keys {
		m, _, _, err := s.module(k)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// ---- a living organisation

// State is a module as an organisation sees it.
type State struct {
	Info
	// Here: its app or a case type of it is in the organisation already.
	Here bool            `json:"here"`
	Last *app.ModuleHere `json:"last,omitempty"` // when it was brought in last, and which version
}

func maySee(by app.Actor) bool {
	return !by.Outside && (by.Has(app.RoleDesigner) || by.Has(app.RoleAdmin))
}

func (s *Shelf) State(ctx context.Context, svc *app.Service, by app.Actor) ([]State, error) {
	if !maySee(by) {
		return nil, app.ErrForbidden
	}
	last, err := svc.ModulesHere(ctx)
	if err != nil {
		return nil, err
	}
	ps, err := svc.S.ListProcesses(ctx)
	if err != nil {
		return nil, err
	}
	as, err := svc.S.ListApps(ctx)
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, p := range ps {
		have["type "+p.Key] = true
	}
	for _, a := range as {
		have["app "+a.Key] = true
	}
	out := []State{}
	for _, in := range s.List() {
		x := State{Info: in, Here: in.App != "" && have["app "+in.App] || slices.ContainsFunc(in.CaseTypes, func(p Item) bool { return have["type "+p.Key] })}
		if l, ok := last[in.Key]; ok {
			x.Last = &l
		}
		out = append(out, x)
	}
	return out, nil
}

// Added says what an import into a living organisation made: drafts.
type Added struct {
	Key       string `json:"key"`
	Version   string `json:"version"`
	App       string `json:"app,omitempty"`
	CaseTypes []Item `json:"caseTypes"`
	// IDs of what it holds, by kind and key: {"form":{"request":"…"}}
	IDs    map[string]map[string]string `json:"ids"`
	Issues []string                     `json:"issues,omitempty"`
}

// Add imports a module into a living organisation, as drafts: its people
// publish them the usual way, with an approval. What the organisation has
// already is touched only when the caller says again: then case types get a
// new draft version, and forms, pages, dashboards and reports a new version
// beside the earlier ones, as with any import.
func (s *Shelf) Add(ctx context.Context, svc *app.Service, by app.Actor, key string, again bool) (*Added, error) {
	if !maySee(by) || by.Preview {
		return nil, app.ErrForbidden
	}
	m, b, done, err := s.module(key)
	if err != nil {
		return nil, err
	}
	err = svc.S.Tx(ctx, func(ctx context.Context) error {
		if err := svc.S.Lock(ctx, "module "+key); err != nil { // two clicks on "Add"
			return err
		}
		if !again {
			here, err := clashes(ctx, svc, b)
			if err != nil {
				return err
			}
			if len(here) > 0 {
				return fmt.Errorf("%w: this organisation has parts of the module already: %s", app.ErrConflict, strings.Join(here, ", "))
			}
		}
		if _, err := m.Import(ctx, svc, by); err != nil {
			return err
		}
		return svc.NoteModule(ctx, by, m, again)
	})
	if err != nil {
		return nil, err
	}
	in, _, _ := s.open(key)
	ids, _ := done.Summary["ids"].(map[string]map[string]string)
	return &Added{Key: key, Version: m.Version, App: in.App, CaseTypes: in.CaseTypes, IDs: ids, Issues: done.Issues}, nil
}

// clashes are the names of what is there already of a pack. Lists of choices are left
// out: an import never changes one that is there.
func clashes(ctx context.Context, svc *app.Service, b *importer.Bundle) ([]string, error) {
	var out []string
	var bad error
	look := func(name string, err error) {
		if err == nil {
			if !slices.Contains(out, name) {
				out = append(out, name)
			}
		} else if !errors.Is(err, store.ErrNotFound) && bad == nil {
			bad = err
		}
	}
	if b.App != nil {
		_, err := svc.S.GetApp(ctx, b.App.Key)
		look(b.App.Content.Name.String(), err)
	}
	for _, p := range b.Processes {
		_, err := svc.S.GetProcess(ctx, p.Key)
		look(p.Name, err)
	}
	for _, f := range b.Forms {
		_, err := svc.S.GetForm(ctx, f.Key)
		look(f.Name, err)
	}
	for _, p := range b.Screens {
		_, err := svc.S.GetScreen(ctx, p.Key)
		look(p.Name, err)
	}
	ds, err := svc.S.ListDashboards(ctx)
	if err != nil {
		return nil, err
	}
	for _, d := range b.Dashboards {
		if slices.ContainsFunc(ds, func(x *store.Dashboard) bool { return x.ID == d.ID }) {
			look(d.Name, nil)
		}
	}
	if len(b.Reports) > 0 {
		ts, err := svc.S.ListReportTemplates(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range b.Reports {
			if slices.ContainsFunc(ts, func(x *store.ReportTemplate) bool { return x.ID == r.ID }) {
				look(r.Name, nil)
			}
		}
	}
	return out, bad
}
