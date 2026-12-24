package app

// The first value of a field can be taken from somewhere: the person who
// fills in the form, their organisation, or the case ("first"). Together with
// read-only it is worked out here and never taken from what was sent.

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// FirstSources are the places beyond the fixed ones: what this organisation
// keeps about people and about organisations.
type FirstSources struct {
	Person []store.Option `json:"person"`
	Org    []store.Option `json:"org"`
}

func (s *Service) FirstSources(ctx context.Context, by Actor) (*FirstSources, error) {
	if !by.Has(RoleDesigner) {
		return nil, ErrForbidden
	}
	out := &FirstSources{Person: []store.Option{}, Org: []store.Option{}}
	for _, a := range s.UserAttributes(ctx) {
		out.Person = append(out.Person, store.Option{Value: a.Key, Label: firstNonEmpty(a.Label, a.Key)})
	}
	os, err := s.S.ListOrgs(ctx)
	if err != nil {
		return nil, err
	}
	names, words := map[string]bool{}, map[string]string{}
	for _, a := range s.orgSettings(ctx).Attributes {
		words[a.Key] = a.Label
	}
	for _, o := range os {
		for k := range o.Attrs {
			names[k] = true
		}
	}
	for _, k := range slices.Sorted(maps.Keys(names)) {
		out.Org = append(out.Org, store.Option{Value: k, Label: firstNonEmpty(words[k], k)})
	}
	return out, nil
}

// starter knows what first values are taken from; it is read once for a form.
type starter struct {
	s    *Service
	ctx  context.Context
	by   Actor
	vars map[string]any // of the case
	user *store.UserProfile
	org  *store.Organization
	up   *store.Organization
	read bool
}

func (x *starter) load() {
	if x.read {
		return
	}
	x.read = true
	x.user, x.org, x.up = &store.UserProfile{}, &store.Organization{}, &store.Organization{}
	if x.by.web || isSystem(x.by) { // somebody from outside has no profile here
		return
	}
	x.user = &store.UserProfile{ID: x.by.ID, Name: x.by.Name}
	if u, err := x.s.S.GetUser(x.ctx, x.by.ID); err == nil && u != nil {
		x.user = u
	}
	if x.user.Organization == "" {
		return
	}
	if o, err := x.s.S.GetOrg(x.ctx, x.user.Organization); err == nil {
		x.org = o
		if p, err := x.s.S.GetOrg(x.ctx, o.Parent); o.Parent != "" && err == nil {
			x.up = p
		}
	}
}

func (x *starter) of(start string) string {
	kind, what, _ := strings.Cut(start, ".")
	if kind != "case" {
		x.load()
	}
	attr := strings.TrimPrefix(what, "attr:")
	switch kind {
	case "person":
		switch what {
		case "id":
			return x.user.ID
		case "name":
			return firstNonEmpty(x.user.Name, x.by.Name)
		case "email":
			return x.user.Email
		case "phone":
			return x.user.Phone
		case "position":
			return x.user.Position
		}
		if attr != what {
			return x.user.Attributes[attr]
		}
	case "org":
		switch what {
		case "code":
			return x.org.Code
		case "name":
			return x.org.Name
		case "type":
			return x.org.Type
		case "parent":
			return x.org.Parent
		case "parentName":
			return x.up.Name
		}
		if attr != what {
			return x.org.Attrs[attr]
		}
	case "case":
		switch what {
		case "number":
			n, _ := x.vars["caseNumber"].(string)
			return n
		case "fiscalYear": // as it is written on paper here: 2570
			y, ok := number(x.vars["fiscalYear"])
			if y = float64(commonYear(int(y))); ok && y > 0 {
				return strconv.Itoa(int(y) + 543)
			}
		}
	}
	return ""
}

// first is what a field starts with: what it is taken from, else its fixed
// first value.
func (x *starter) first(fd map[string]any) (any, bool) {
	if start, _ := fd["first"].(string); start != "" {
		if key, ok := strings.CutPrefix(start, "case.data:"); ok {
			switch v := x.vars[key].(type) {
			case string, float64, bool:
				return v, v != ""
			}
			return nil, false
		}
		v := x.of(start)
		if t := fd["type"]; v != "" && (t == "number" || t == "money") {
			n, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", ""), 64)
			return n, err == nil
		}
		return v, v != ""
	}
	return defaultOf(fd, x.s.today(x.ctx))
}

// FirstValues are the values about a person and their organisation the page
// starts with. Those about the case it has already.
func (s *Service) FirstValues(ctx context.Context, by Actor, starts []string) map[string]string {
	x, out := &starter{s: s, ctx: ctx, by: by}, map[string]string{}
	for _, st := range starts[:min(len(starts), 200)] {
		if v := x.of(st); v != "" {
			out[st] = v
		}
	}
	return out
}

var startKinds = map[string][]string{
	"person": {"id", "name", "email", "phone", "position"},
	"org":    {"code", "name", "type", "parent", "parentName"},
	"case":   {"number", "fiscalYear"},
}

// checkFirst refuses a place nothing can be taken from.
func checkFirst(fd map[string]any, depth int) error {
	start, _ := fd["first"].(string)
	if start == "" {
		return nil
	}
	kind, what, _ := strings.Cut(start, ".")
	if key, ok := strings.CutPrefix(what, "data:"); ok && kind == "case" && key != "" && depth == 0 {
		return nil // what the case holds under a key
	}
	if depth > 0 || !contains(startKinds[kind], what) && !(kind != "case" && strings.HasPrefix(what, "attr:")) {
		return invalid("%s: choose again where its first value comes from", fmt.Sprint(fd["label"]))
	}
	return nil
}

// dropWorkedOut takes out of what a person opens a case with the values the
// forms work out themselves: nobody hands them in.
func (s *Service) dropWorkedOut(ctx context.Context, versionID string, vars map[string]any) (map[string]any, error) {
	if len(vars) == 0 {
		return vars, nil
	}
	p, v, err := s.Process(ctx, versionID)
	if err != nil {
		return nil, err
	}
	out := maps.Clone(vars)
	for _, key := range s.formKeys(ctx, p, v) {
		f, err := s.FormOf(ctx, v.ID, key)
		if err != nil {
			continue
		}
		fs := fields(f)
		for _, fd := range fs {
			k, _ := fd["key"].(string)
			ro, _ := fd["readOnly"].(bool)
			if start, _ := fd["first"].(string); start != "" && ro {
				delete(out, k)
			}
			if c := choiceFrom(fd); c != nil {
				for _, to := range c.Fill {
					if t := fieldOf(fs, to); t != nil {
						if ro, _ := t["readOnly"].(bool); ro {
							delete(out, to)
						}
					}
				}
			}
		}
	}
	return out, nil
}
