package app

// Users from a file, and the same table out again. A person is recognised by
// what they sign in with, never by the address of their messages: everybody
// can change that one, and would get somebody else's roles with it.

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func init() { importKinds["users"] = (*Service).userTarget }

func (s *Service) userTarget(ctx context.Context, by Actor, _ string) (*ImportTarget, error) {
	if !isAdmin(by) {
		return nil, ErrForbidden
	}
	roles, err := s.KnownRoles(ctx)
	if err != nil {
		return nil, err
	}
	orgs, err := s.S.ListOrgs(ctx)
	if err != nil {
		return nil, err
	}
	var codes, kinds []store.Option
	for _, o := range orgs {
		codes = append(codes, store.Option{Value: o.Code, Label: o.Name})
	}
	for _, t := range s.signUpSettings(ctx).UserTypes {
		kinds = append(kinds, store.Option{Value: t.Key, Label: firstNonEmpty(t.Label, t.Key)})
	}
	t := &ImportTarget{Name: "Users", Always: true, Invites: s.mayInvite(), Keys: []string{"id"}, Fields: []ImportField{
		{Key: "id", Label: "Sign-in e-mail or user name", Th: "อีเมลหรือชื่อที่ใช้เข้าสู่ระบบ", Type: "text", Required: true, Names: []string{"อีเมล", "email", "e-mail", "username", "login"}},
		{Key: "name", Label: "Name", Th: "ชื่อ", Type: "text", Required: true, Names: []string{"ชื่อ-นามสกุล", "ชื่อ นามสกุล", "full name"}},
		{Key: "organization", Label: "Organisation", Th: "หน่วยงาน", Type: "choice", Options: codes, Names: []string{"รหัสหน่วยงาน", "organization"}},
		{Key: "roles", Label: "Roles", Th: "บทบาท", Type: "choices", Options: wordOptions(roles), Names: []string{"role", "สิทธิ์"}},
		{Key: "position", Label: "Position", Th: "ตำแหน่ง", Type: "text"},
		{Key: "phone", Label: "Phone", Th: "โทรศัพท์", Type: "text", Names: []string{"เบอร์โทร", "tel"}},
		{Key: "email", Label: "E-mail for messages", Th: "อีเมลรับข้อความ", Type: "text"},
		{Key: "skills", Label: "Skills", Th: "ทักษะ", Type: "text"},
		{Key: "capacity", Label: "Most open work at once", Th: "งานค้างพร้อมกันสูงสุด", Type: "number"},
		{Key: "active", Label: "Active", Th: "ใช้งาน", Type: "bool"},
		{Key: "until", Label: "Last day of the account", Th: "วันสุดท้ายของบัญชี", Type: "date", Names: []string{"วันหมดอายุ", "end date"}},
	}}
	if len(kinds) > 0 {
		t.Fields = append(t.Fields, ImportField{Key: "userType", Label: "User type", Th: "ประเภทผู้ใช้", Type: "choice", Options: kinds})
	}
	defs := s.UserAttributes(ctx)
	t.Fields = append(t.Fields, factFields(defs)...)
	t.Check = func(ctx context.Context, by Actor, j *ImportJob, rows []*ImportRow) error {
		return s.checkUserRows(ctx, by, t, j, rows)
	}
	t.Save = s.saveUserRows
	t.Export = func(ctx context.Context) ([][]any, error) {
		us, _, err := s.findPeople(ctx, PeopleFilter{})
		if err != nil {
			return nil, err
		}
		out := [][]any{}
		for _, u := range us {
			own := slices.DeleteFunc(slices.Clone(u.Roles), func(r string) bool { return strings.HasPrefix(r, "cm:") })
			capacity := ""
			if u.Capacity > 0 {
				capacity = strconv.Itoa(u.Capacity)
			}
			row := []any{u.ID, u.Name, u.Organization, strings.Join(own, ", "), u.Position, u.Phone, u.Email, strings.Join(u.Skills, ", "), capacity, yesOrNo(u.Active), u.Until}
			if len(kinds) > 0 {
				row = append(row, u.UserType)
			}
			for _, a := range defs {
				row = append(row, u.Attributes[a.Key])
			}
			out = append(out, row)
		}
		return out, nil
	}
	return t, nil
}

func words(s string) []string {
	out := []string{}
	for _, x := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		if x = strings.TrimSpace(x); x != "" && !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

// personIn is what a row says about a person.
func (r *ImportRow) personIn() PersonChange {
	text := func(k string) *string {
		if !r.Has(k) {
			return nil
		}
		v := r.Text(k)
		return &v
	}
	ch := PersonChange{Name: text("name"), Email: text("email"), Phone: text("phone"), Position: text("position"), UserType: text("userType"),
		Organization: text("organization"), Until: text("until")}
	if v, ok := r.Values["roles"].([]string); ok {
		ch.Roles = &v
	}
	if r.Has("skills") {
		v := words(r.Text("skills"))
		ch.Skills = &v
	}
	if v, ok := r.Values["capacity"].(float64); ok {
		n := int(v)
		ch.Capacity = &n
	}
	if v, ok := r.Values["active"].(bool); ok {
		ch.Active = &v
	}
	for k := range r.Values {
		if a, ok := strings.CutPrefix(k, factField); ok {
			if ch.Attributes == nil {
				ch.Attributes = map[string]string{}
			}
			ch.Attributes[a] = r.Text(k)
		}
	}
	return ch
}

type userRow struct {
	was, now *store.UserProfile
	change   PersonChange
}

func (s *Service) checkUserRows(ctx context.Context, by Actor, t *ImportTarget, j *ImportJob, rows []*ImportRow) error {
	us, err := s.S.ListUsers(ctx)
	if err != nil {
		return err
	}
	have := map[string]*store.UserProfile{}
	for _, u := range us {
		if u.Login != "" {
			have[strings.ToLower(u.Login)] = u
		}
	}
	for _, u := range us { // the name of an account counts before an address
		have[strings.ToLower(u.ID)] = u
	}
	taken := map[string]int{}
	for _, r := range rows {
		if len(r.Problems) > 0 {
			continue
		}
		id := r.Text("id")
		was := have[strings.ToLower(id)]
		if r.Does = "add"; was != nil {
			r.Does = "update"
			if l := taken[was.ID]; l > 0 { // once by its name and once by its address
				r.Refuse("%s: %s: %d", t.Fields[0].Label, "the same as in line", l)
				continue
			}
			taken[was.ID] = r.Line
		} else {
			if s.BuiltIn { // people sign in here with an e-mail address
				if id, err = normEmail(id); err != nil {
					r.Refuse("%s: %s: %s", t.Fields[0].Label, "is not an e-mail address", r.Text("id"))
					continue
				}
			}
			if Reserved(id) || strings.ContainsAny(id, " /?#%") {
				r.Refuse("%s: %s: %s", t.Fields[0].Label, "cannot be used", id)
				continue
			}
			j.fillDefaults(t, r)
			was = &store.UserProfile{ID: id, Name: id, Active: true, Roles: []string{}}
			if e, err := normEmail(id); err == nil {
				was.Email = e
			}
		}
		x, ch := *was, r.personIn()
		r.Name = firstNonEmpty(r.Text("name"), was.Name)
		if err := s.applyChange(&x, ch); err != nil {
			r.refuseErr(err)
			continue
		}
		if ch.Roles != nil { // rights of the system held directly stay
			x.Roles = slices.DeleteFunc(slices.Clone(was.Roles), func(role string) bool { return !strings.HasPrefix(role, "cm:") })
			for _, role := range *ch.Roles {
				if !contains(x.Roles, role) {
					x.Roles = append(x.Roles, role)
				}
			}
		}
		if r.Does == "update" && sameJSON(was, x) {
			r.Does = "same"
			continue
		}
		r.Ref = &userRow{was, &x, ch}
	}
	// the last administrator: every row that takes the right away is refused
	var all []*store.UserProfile
	for _, r := range rows {
		if x, ok := r.Ref.(*userRow); ok && len(r.Problems) == 0 {
			all = append(all, x.now)
		}
	}
	return s.S.Tx(ctx, func(ctx context.Context) error {
		err := s.keepAnAdmin(ctx, all...)
		if err == nil {
			return nil
		}
		for _, r := range rows {
			if x, ok := r.Ref.(*userRow); ok && len(r.Problems) == 0 && s.adminRole(ctx, x.was.Roles) && (!s.adminRole(ctx, x.now.Roles) || !x.now.Active || x.now.Until != "") {
				r.refuseErr(err)
			}
		}
		return nil
	})
}

// saveUserRows saves person by person the way the page does, so that an
// address, a reserved role and the last administrator are treated the same.
func (s *Service) saveUserRows(ctx context.Context, by Actor, j *ImportJob, rows []*ImportRow) error {
	for _, r := range rows {
		x := r.Ref.(*userRow)
		err := s.S.Tx(ctx, func(ctx context.Context) error {
			if r.Does == "add" {
				if _, err := s.S.GetUser(ctx, x.now.ID); err == nil {
					return invalid("somebody added this person meanwhile")
				}
			}
			until := x.now.Until
			u, err := s.saveProfile(ctx, by, x.now, &until)
			if err != nil || !j.Invite || r.Does != "add" || !u.Works(s.Now()) || !s.mayInvite() {
				return err
			}
			return s.invite(ctx, u)
		})
		if err != nil {
			r.refuseErr(err)
		}
	}
	return nil
}
