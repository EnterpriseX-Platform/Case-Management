package app

// Taking cases out of the system: export, print and delete as rights of their
// own, per role and case type.
//
// Rules only say what is taken away ("without"), so every role keeps what it
// could do before these rights existed. With several roles, one that may is
// enough. Administrators, supervisors and owners of an app always may.

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/report"
)

const (
	RightExport = "export" // tables of cases and figures as Excel
	RightPrint  = "print"  // the same as PDF, and the letters of a case
	RightDelete = "delete" // files of a case
)

var caseRights = []string{RightExport, RightPrint, RightDelete}

// May reports whether one of the rights above is left to the person.
func (a CaseAccess) May(right string) bool { return !contains(a.Without, right) }

// needRight refuses with words that name the right.
func needRight(a CaseAccess, right string) error {
	if a.May(right) {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrForbidden, map[string]string{RightExport: "your role may not export these cases", RightPrint: "your role may not print these cases", RightDelete: "your role may not delete files of these cases"}[right])
}

func rightOf(format string) string {
	if format == "pdf" {
		return RightPrint
	}
	return RightExport
}

// takenAway is what none of the rules leaves.
func takenAway(lists [][]string) []string {
	var out []string
	for _, r := range caseRights {
		if len(lists) > 0 && !slices.ContainsFunc(lists, func(l []string) bool { return !contains(l, r) }) {
			out = append(out, r)
		}
	}
	return out
}

// entriesWithout: the entries that let the person at the case decide; if none
// does (they opened it, or took part), all the entries of their roles.
func entriesWithout(es []store.AccessEntry, ok func(store.AccessEntry) bool) []string {
	var hit, all [][]string
	for _, e := range es {
		if levelRank[e.Level] == 0 {
			continue
		}
		all = append(all, e.Without)
		if ok == nil || ok(e) {
			hit = append(hit, e.Without)
		}
	}
	if len(hit) > 0 {
		return takenAway(hit)
	}
	return takenAway(all)
}

// appWithout is the same for the cases of an app. What is set for a role of the
// app counts before what is set for everybody in it. c nil = any case.
func (s *Service) appWithout(ctx context.Context, by Actor, la *liveApp, processKey string, c *store.Case) []string {
	if la == nil || superuser(by) || by.duty(la.app, "owner") {
		return nil
	}
	var hit, own, every [][]string
	org := ""
	for _, r := range s.partRules(ctx, by, la, processKey) {
		if r.Role == "*" {
			every = append(every, r.Without)
			continue
		}
		own = append(own, r.Without)
		if c != nil && s.ruleSees(ctx, by, r, c, &org) {
			hit = append(hit, r.Without)
		}
	}
	for _, l := range [][][]string{hit, own, every} {
		if len(l) > 0 {
			return takenAway(l)
		}
	}
	return nil
}

// ruleSees reports whether a rule of an app reaches a case; org keeps the
// organisation of the person between calls.
func (s *Service) ruleSees(ctx context.Context, by Actor, r store.AppPartRule, c *store.Case, org *string) bool {
	if r.See == "all" || c.OpenedBy() == by.ID {
		return true
	}
	if r.See != "org" && r.See != "below" {
		return false
	}
	if *org == "" {
		*org = firstNonEmpty(s.orgOf(ctx, by.ID), "-")
	}
	return *org != "-" && s.orgReaches(ctx, *org, c.Organization, r.See == "below")
}

func checkWithout(l []string) error {
	for _, r := range l {
		if !contains(caseRights, r) {
			return invalid("unknown right %q", r)
		}
	}
	return nil
}

// needForFigures: a dashboard mixes cases, so the right must be there for every
// case type it counts and the person can see.
func (s *Service) needForFigures(ctx context.Context, by Actor, d *store.Dashboard, in DashExportInput, right string) error {
	keys := map[string]bool{}
	for _, w := range d.Widgets {
		if w.Type != "text" && (in.Panel == "" || in.Panel == w.ID) {
			keys[firstNonEmpty(w.Process, in.Process, d.Process)] = true
		}
	}
	return s.needForTypes(ctx, by, keys, right)
}

// needForReport is the same for a written report: its tables, and the figures
// in its texts. The case type of the report itself limits neither.
func (s *Service) needForReport(ctx context.Context, by Actor, t *store.ReportTemplate, right string) error {
	keys := map[string]bool{}
	for _, b := range t.Blocks {
		if b.Data != nil {
			keys[b.Data.Process] = true
		}
	}
	if len(t.Values) > 0 {
		keys[""] = true
	}
	return s.needForTypes(ctx, by, keys, right)
}

// needForTypes asks for the right in every case type of keys ("" = all) of
// which the person sees cases.
func (s *Service) needForTypes(ctx context.Context, by Actor, keys map[string]bool, right string) error {
	if superuser(by) || len(keys) == 0 {
		return nil
	}
	ps, err := s.S.ListProcesses(ctx)
	if err != nil {
		return err
	}
	for _, p := range ps {
		if !keys[""] && !keys[p.Key] {
			continue
		}
		as := []CaseAccess{s.TypeAccess(ctx, by, p.Key)}
		if engine.AppOf(ctx) == "" { // outside apps the figures count the cases of apps too
			for k, la := range s.liveApps(ctx) {
				if la.parts[p.Key] != nil && s.member(by, la) {
					as = append(as, s.appTypeAccess(ctx, by, k, p.Key))
				}
			}
		}
		for _, a := range as {
			if a.Can("view") {
				if err := needRight(a, right); err != nil {
					return fmt.Errorf("%w: %s", err, firstNonEmpty(p.Name, p.Key))
				}
			}
		}
	}
	return nil
}

// ---- all roles side by side

// RoleCell is what one role may do in one line of the overview.
type RoleCell struct {
	Can     string   `json:"can"`             // view | work | manage | open (an app) | yes (a right of the system, a queue)
	Reach   string   `json:"reach,omitempty"` // own | some | org | below | all
	Opens   bool     `json:"opens,omitempty"`
	Without []string `json:"without,omitempty"`
}

// RoleRow is one thing that can be opened; Cells are by role.
type RoleRow struct {
	Kind  string              `json:"kind"` // as in AccessLine
	App   string              `json:"app,omitempty"`
	Name  string              `json:"name"`
	Cells map[string]RoleCell `json:"cells"`
}

type RoleTable struct {
	Roles  []string       `json:"roles"`
	People map[string]int `json:"people"`
	All    []string       `json:"all"` // roles that manage everything
	Rows   []*RoleRow     `json:"rows"`
}

// RoleTable shows what each role gives by itself, worked out by the same code
// that decides when somebody opens a page.
func (s *Service) RoleTable(ctx context.Context, by Actor) (*RoleTable, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	roles, err := s.KnownRoles(ctx)
	if err != nil {
		return nil, err
	}
	us, err := s.S.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	out := &RoleTable{Roles: roles, People: map[string]int{}, All: []string{}, Rows: []*RoleRow{}}
	for _, u := range us {
		for _, r := range u.Roles {
			if u.Works(s.Now()) {
				out.People[r]++
			}
		}
	}
	rows := map[[3]string]*RoleRow{}
	for _, role := range roles {
		x, err := s.accessOf(ctx, &store.UserProfile{ID: "-", Roles: []string{role}, Active: true})
		if err != nil {
			return nil, err
		}
		if x.All {
			out.All = append(out.All, role)
		}
		for _, l := range x.Lines {
			k := [3]string{l.Kind, l.App, l.Name}
			if rows[k] == nil {
				rows[k] = &RoleRow{Kind: l.Kind, App: l.App, Name: l.Name, Cells: map[string]RoleCell{}}
				out.Rows = append(out.Rows, rows[k])
			}
			c := RoleCell{Can: l.Can, Reach: l.Reach, Opens: l.Opens, Without: l.Without}
			if c.Can == "" {
				if c.Can = "yes"; l.Kind == "app" {
					c.Can = "open"
				}
			}
			rows[k].Cells[role] = c
		}
	}
	order := []string{"right", "area", "app", "cases", "queue"}
	sort.SliceStable(out.Rows, func(i, j int) bool {
		a, b := out.Rows[i], out.Rows[j]
		if x, y := slices.Index(order, a.Kind), slices.Index(order, b.Kind); x != y {
			return x < y
		}
		return a.App+"\x00"+a.Name < b.App+"\x00"+b.Name
	})
	return out, nil
}

// words of the file, English and Thai
var roleWords = map[string][2]string{
	"right": {"System right", "สิทธิ์ของระบบ"}, "area": {"Area", "ส่วนของระบบ"}, "app": {"App", "แอป"}, "cases": {"Cases", "เรื่อง"}, "queue": {"Work queue", "คิวงาน"},
	"view": {"reads", "อ่าน"}, "work": {"works", "ทำงาน"}, "manage": {"manages", "จัดการ"}, "open": {"opens", "เปิดได้"}, "yes": {"yes", "มี"},
	"own": {"own", "ของตนเอง"}, "some": {"some", "ตามเงื่อนไข"}, "org": {"own organisation", "หน่วยงานของตน"}, "below": {"own organisation and below", "หน่วยงานของตนและในสังกัด"}, "all": {"all", "ทั้งหมด"},
	"new": {"opens new ones", "เปิดเรื่องใหม่"}, RightExport: {"no export", "ห้ามส่งออก"}, RightPrint: {"no printing", "ห้ามพิมพ์"}, RightDelete: {"no deleting", "ห้ามลบ"},
	"everything": {"everything", "ทุกอย่าง"}, "title": {"Roles and rights", "บทบาทและสิทธิ์"}, "kind": {"Kind", "ประเภท"}, "name": {"Name", "ชื่อ"},
	"Administrator": {"Administrator", "ผู้ดูแลระบบ"}, "Supervisor": {"Supervisor", "หัวหน้างาน"}, "App designer": {"App designer", "ผู้ออกแบบแอป"}, "Version approver": {"Version approver", "ผู้อนุมัติเวอร์ชัน"},
	"Organisation administrator": {"Organisation administrator", "ผู้ดูแลหน่วยงาน"}, "Auditor": {"Auditor", "ผู้ตรวจสอบ"},
	"Operations": {"Operations", "ดูแลงาน"}, "Studio": {"Studio", "สตูดิโอ"}, "Dashboards": {"Dashboards", "แดชบอร์ด"},
}

func (s *Service) ExportRoleTable(ctx context.Context, by Actor, lang string) (*File, error) {
	x, err := s.RoleTable(ctx, by)
	if err != nil {
		return nil, err
	}
	w := func(k string) string {
		v, ok := roleWords[k]
		if !ok {
			return k
		}
		if lang == "en" {
			return v[0]
		}
		return v[1]
	}
	t := report.Table{Title: w("title"), Columns: []string{w("kind"), w("app"), w("name")}}
	for _, r := range x.Roles {
		t.Columns = append(t.Columns, s.roleName(ctx, r))
	}
	for _, r := range x.Rows {
		name := r.Name
		if r.Kind == "right" || r.Kind == "area" {
			name = w(name)
		}
		row := []any{w(r.Kind), r.App, name}
		for _, role := range x.Roles {
			c, ok := r.Cells[role]
			switch {
			case ok:
				var p []string
				for _, k := range append([]string{c.Can, c.Reach}, c.Without...) {
					if k != "" {
						p = append(p, w(k))
					}
				}
				if c.Opens {
					p = append(p, w("new"))
				}
				row = append(row, strings.Join(p, ", "))
			case contains(x.All, role) && r.Kind != "right" && r.Kind != "queue":
				row = append(row, w("everything"))
			default:
				row = append(row, "")
			}
		}
		t.Rows = append(t.Rows, row)
	}
	if err := s.audit(ctx, by, "export.roles", "export", "roles", map[string]any{"roles": len(x.Roles)}); err != nil {
		return nil, err
	}
	b, err := report.XLSX(t)
	if err != nil {
		return nil, err
	}
	return &File{Name: fileName(t.Title, "xlsx", s.Now()), Type: TypeXLSX, Data: b}, nil
}
