package app

// Organisations (external agencies and internal units). Each person
// belongs to exactly one organisation, kept as its code on the profile.
// Cases record the requester's organisation, and an access entry can be
// limited to the person's own organisation. People with the organisation
// administrator right manage the accounts of their own organisation only.

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// RoleOrgAdmin manages the people of the holder's own organisation.
const RoleOrgAdmin = "cm:orgadmin"

var orgCode = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

func isAdmin(by Actor) bool { return contains(by.Roles, RoleAdmin) }

// orgOf returns the organisation code of a person.
func (s *Service) orgOf(ctx context.Context, userID string) string {
	if u := s.userOf(ctx, userID); u != nil {
		return u.Organization
	}
	return ""
}

func (s *Service) orgSettings(ctx context.Context) store.OrgSettings {
	if st, err := s.S.GetSettings(ctx); err == nil && st != nil && st.Organizations != nil {
		return *st.Organizations
	}
	return store.OrgSettings{}
}

func (s *Service) OrgSettings(ctx context.Context) store.OrgSettings { return s.orgSettings(ctx) }

func (s *Service) SaveOrgSettings(ctx context.Context, by Actor, in store.OrgSettings) (store.OrgSettings, error) {
	if !isAdmin(by) {
		return in, ErrForbidden
	}
	clean := []string{}
	for _, t := range in.Types {
		if t = strings.TrimSpace(t); t != "" && !contains(clean, t) {
			clean = append(clean, t)
		}
	}
	in.Types = clean
	var err error
	if in.Attributes, err = checkOrgAttributes(in.Attributes); err != nil {
		return in, err
	}
	if err := s.record(ctx, by, "org.settings", "settings", "organizations", map[string]any{"types": in.Types, "attributes": in.Attributes}, func(ctx context.Context) error {
		return s.S.UpdateSettings(ctx, func(st *store.Settings) error {
			st.Organizations = &in
			return nil
		})
	}); err != nil {
		return in, err
	}
	return in, nil
}

// Orgs lists organisations. Administrators get every record; others get
// the ones in effect today (code, name and type only).
func (s *Service) Orgs(ctx context.Context, by Actor, q string) ([]*store.Organization, error) {
	all, err := s.S.ListOrgs(ctx)
	if err != nil {
		return nil, err
	}
	out := filterOrgs(all, q, !isAdmin(by), s.Now())
	if !isAdmin(by) {
		for _, o := range out {
			o.Attrs = nil
		}
	}
	return out, nil
}

// PublicOrgs is the organisation search of the registration page.
func (s *Service) PublicOrgs(ctx context.Context, q string) ([]map[string]string, error) {
	if !s.SignUpOpen(ctx) {
		return nil, ErrForbidden
	}
	all, err := s.S.ListOrgs(ctx)
	if err != nil {
		return nil, err
	}
	out := []map[string]string{}
	for _, o := range filterOrgs(all, q, true, s.Now()) {
		out = append(out, map[string]string{"code": o.Code, "name": o.Name})
		if len(out) == 2000 {
			break
		}
	}
	return out, nil
}

func filterOrgs(all []*store.Organization, q string, inEffect bool, now time.Time) []*store.Organization {
	q = strings.ToLower(strings.TrimSpace(q))
	out := []*store.Organization{}
	for _, o := range all {
		if inEffect && !o.InEffect(now) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(o.Code), q) && !strings.Contains(strings.ToLower(o.Name), q) {
			continue
		}
		out = append(out, o)
	}
	return out
}

func (s *Service) validOrg(ctx context.Context, o *store.Organization) error {
	o.Code = strings.TrimSpace(o.Code)
	o.Name = strings.TrimSpace(o.Name)
	if !orgCode.MatchString(o.Code) {
		return invalid("%q is not a valid code (letters, digits, dot, dash, underscore)", o.Code)
	}
	if o.Name == "" {
		return invalid("organisation %s needs a name", o.Code)
	}
	if o.Type != "" {
		if ts := s.orgSettings(ctx).Types; len(ts) > 0 && !contains(ts, o.Type) {
			return invalid("Type: is not one of the choices: %s", o.Type)
		}
	}
	if o.EffectiveFrom != nil && o.EffectiveTo != nil && o.EffectiveTo.Before(*o.EffectiveFrom) {
		return invalid("organisation %s: the end date is before the start date", o.Code)
	}
	return nil
}

func (s *Service) SaveOrg(ctx context.Context, by Actor, o *store.Organization) (*store.Organization, error) {
	if !isAdmin(by) {
		return nil, ErrForbidden
	}
	if err := s.validOrg(ctx, o); err != nil {
		return nil, err
	}
	o.UpdatedAt = s.Now()
	defer s.orgsBelow.flush(s.tenantOf(ctx))
	defer s.flushIDs(ctx, store.KindOrg)
	if err := s.record(ctx, by, "org.save", "organization", o.Code, orgChange(o), func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "orgs"); err != nil { // two moves at once could make a loop
			return err
		}
		all, err := s.S.ListOrgs(ctx)
		if err != nil {
			return err
		}
		tree := parentsOf(all)
		tree[strings.ToUpper(o.Code)] = strings.ToUpper(strings.TrimSpace(o.Parent))
		var was *store.Organization
		if i := slices.IndexFunc(all, func(x *store.Organization) bool { return strings.EqualFold(x.Code, o.Code) }); i >= 0 {
			was = all[i]
		}
		if err := checkOrgPlace(o, tree, s.orgSettings(ctx).Attributes, was); err != nil {
			return err
		}
		return s.S.PutOrg(ctx, o)
	}); err != nil {
		return nil, err
	}
	return o, nil
}

func orgChange(o *store.Organization) map[string]any {
	return map[string]any{"name": o.Name, "type": o.Type, "active": o.Active, "parent": o.Parent, "attrs": o.Attrs}
}

func (s *Service) DeleteOrg(ctx context.Context, by Actor, code string) error {
	if !isAdmin(by) {
		return ErrForbidden
	}
	us, _ := s.S.ListUsers(ctx)
	for _, u := range us {
		if strings.EqualFold(u.Organization, code) {
			return invalid("people still belong to it, end its effective period instead: %s", u.ID)
		}
	}
	defer s.orgsBelow.flush(s.tenantOf(ctx))
	defer s.flushIDs(ctx, store.KindOrg)
	return s.record(ctx, by, "org.delete", "organization", code, nil, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "orgs"); err != nil {
			return err
		}
		all, err := s.S.ListOrgs(ctx)
		if err != nil {
			return err
		}
		for _, o := range all {
			if strings.EqualFold(o.Parent, code) {
				return invalid("other organisations belong to it, move them first: %s", o.Code)
			}
		}
		return s.S.DeleteOrg(ctx, code)
	})
}

// OrgImportResult reports a CSV import.
type OrgImportResult struct {
	Created int      `json:"created"`
	Updated int      `json:"updated"`
	Issues  []string `json:"issues,omitempty"`
	DryRun  bool     `json:"dryRun"`
}

// ImportOrgs reads CSV with a header row: code, name, type, active,
// effectiveFrom, effectiveTo (dates as YYYY-MM-DD; only code and name are
// required). Nothing is written when any row has a problem or dryRun is set.
func (s *Service) ImportOrgs(ctx context.Context, by Actor, r io.Reader, dryRun bool) (*OrgImportResult, error) {
	if !isAdmin(by) {
		return nil, ErrForbidden
	}
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	head, err := cr.Read()
	if err != nil {
		return nil, invalid("the file has no header row")
	}
	col := map[string]int{}
	for i, h := range head {
		col[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))] = i
	}
	if _, ok := col["code"]; !ok {
		return nil, invalid("the header needs a code column")
	}
	if _, ok := col["name"]; !ok {
		return nil, invalid("the header needs a name column")
	}
	get := func(rec []string, k string) string {
		if i, ok := col[strings.ToLower(k)]; ok && i < len(rec) {
			return strings.TrimSpace(rec[i])
		}
		return ""
	}
	date := func(v string) (*time.Time, error) {
		if v == "" {
			return nil, nil
		}
		t, err := time.Parse("2006-01-02", v)
		return &t, err
	}
	res := &OrgImportResult{DryRun: dryRun}
	var rows []*store.Organization
	seen := map[string]bool{}
	line := 1
	for {
		rec, err := cr.Read()
		line++
		if err == io.EOF {
			break
		}
		if err != nil {
			res.Issues = append(res.Issues, fmt.Sprintf("line %d: %v", line, err))
			continue
		}
		o := &store.Organization{Code: get(rec, "code"), Name: get(rec, "name"), Type: get(rec, "type"), Active: true}
		if a := strings.ToLower(get(rec, "active")); a == "false" || a == "no" || a == "0" || a == "n" {
			o.Active = false
		}
		var e1, e2 error
		o.EffectiveFrom, e1 = date(get(rec, "effectiveFrom"))
		o.EffectiveTo, e2 = date(get(rec, "effectiveTo"))
		if e1 != nil || e2 != nil {
			res.Issues = append(res.Issues, fmt.Sprintf("line %d: dates must be YYYY-MM-DD", line))
			continue
		}
		if err := s.validOrg(ctx, o); err != nil {
			res.Issues = append(res.Issues, fmt.Sprintf("line %d: %s", line, strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": ")))
			continue
		}
		k := strings.ToUpper(o.Code)
		if seen[k] {
			res.Issues = append(res.Issues, fmt.Sprintf("line %d: %s is listed twice", line, o.Code))
			continue
		}
		seen[k] = true
		rows = append(rows, o)
	}
	for _, o := range rows {
		if was, err := s.S.GetOrg(ctx, o.Code); err == nil {
			o.Parent, o.Attrs = was.Parent, was.Attrs // not in this file
			res.Updated++
		} else {
			res.Created++
		}
	}
	if dryRun || len(res.Issues) > 0 {
		return res, nil
	}
	now := s.Now()
	defer s.orgsBelow.flush(s.tenantOf(ctx))
	defer s.flushIDs(ctx, store.KindOrg)
	if err := s.record(ctx, by, "org.import", "organization", "", map[string]any{"created": res.Created, "updated": res.Updated}, func(ctx context.Context) error {
		for _, o := range rows {
			o.UpdatedAt = now
			if err := s.S.PutOrg(ctx, o); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return res, nil
}

// ---- organisation administrators

// manageable reports whether by may manage person u: administrators
// anyone, organisation administrators people of their own organisation
// who hold no system right.
func (s *Service) manageable(ctx context.Context, by Actor, u *store.UserProfile) bool {
	if isAdmin(by) {
		return true
	}
	if !contains(by.Roles, RoleOrgAdmin) || u == nil {
		return false
	}
	mine := s.orgOf(ctx, by.ID)
	if mine == "" || !strings.EqualFold(mine, u.Organization) {
		return false
	}
	x := s.ExpandActor(ctx, Actor{ID: u.ID, Roles: u.Roles})
	for _, r := range SystemRights {
		if r.Internal != RoleOrgAdmin && contains(x.Roles, r.Internal) {
			return false
		}
	}
	return true
}

// OrgUsers lists the people an organisation administrator manages.
func (s *Service) OrgUsers(ctx context.Context, by Actor) ([]*store.UserProfile, error) {
	if !isAdmin(by) && !contains(by.Roles, RoleOrgAdmin) {
		return nil, ErrForbidden
	}
	us, err := s.S.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	out := []*store.UserProfile{}
	mine := s.orgOf(ctx, by.ID)
	for _, u := range us {
		if u.Organization == "" || (!isAdmin(by) && !strings.EqualFold(u.Organization, mine)) {
			continue
		}
		if s.manageable(ctx, by, u) || u.ID == by.ID {
			out = append(out, u)
		}
	}
	return out, nil
}

// OrgUserChange is what an organisation administrator may change.
type OrgUserChange struct {
	Name     *string `json:"name,omitempty"`
	Phone    *string `json:"phone,omitempty"`
	Position *string `json:"position,omitempty"`
	Active   *bool   `json:"active,omitempty"`
	UserType *string `json:"userType,omitempty"` // roles follow the user type
}

func (s *Service) SaveOrgUser(ctx context.Context, by Actor, userID string, in OrgUserChange) (*store.UserProfile, error) {
	u, err := s.S.GetUser(ctx, userID)
	if err != nil || u == nil {
		return nil, store.ErrNotFound
	}
	if !s.manageable(ctx, by, u) || u.ID == by.ID {
		return nil, ErrForbidden
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		u.Name = strings.TrimSpace(*in.Name)
	}
	if in.Phone != nil {
		u.Phone = strings.TrimSpace(*in.Phone)
	}
	if in.Position != nil {
		u.Position = strings.TrimSpace(*in.Position)
	}
	if in.Active != nil {
		u.Active = *in.Active
	}
	if in.UserType != nil && *in.UserType != u.UserType {
		ut, ok := s.userType(ctx, *in.UserType)
		if !ok {
			return nil, invalid("unknown user type %q", *in.UserType)
		}
		old, _ := s.userType(ctx, u.UserType)
		roles := []string{}
		for _, r := range u.Roles {
			if !contains(old.Roles, r) {
				roles = append(roles, r)
			}
		}
		for _, r := range ut.Roles {
			if !contains(roles, r) {
				roles = append(roles, r)
			}
		}
		u.UserType, u.Roles = ut.Key, roles
	}
	if err := s.record(ctx, by, "orguser.update", "user", u.ID, map[string]any{"active": u.Active, "userType": u.UserType, "organization": u.Organization}, func(ctx context.Context) error {
		if err := s.keepAnAdmin(ctx, u); err != nil {
			return err
		}
		return s.S.PutUser(ctx, u)
	}); err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Service) userType(ctx context.Context, key string) (store.UserType, bool) {
	for _, t := range s.signUpSettings(ctx).UserTypes {
		if t.Key == key {
			return t, true
		}
	}
	return store.UserType{}, false
}

// approvers are the people told about a registration waiting for approval.
func (s *Service) approvers(ctx context.Context, org string) []string {
	us, _ := s.S.ListUsers(ctx)
	var out []string
	for _, u := range us {
		if !u.Works(s.Now()) {
			continue
		}
		x := s.ExpandActor(ctx, Actor{ID: u.ID, Roles: u.Roles})
		if contains(x.Roles, RoleAdmin) || (org != "" && contains(x.Roles, RoleOrgAdmin) && strings.EqualFold(u.Organization, org)) {
			out = append(out, u.ID)
		}
	}
	sort.Strings(out)
	return out
}
