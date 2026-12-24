package app

// What a case type offers on the page that opens a case: one kind of request
// each, with a name, a word above it and what it is for. The case begins with
// the values of the offer, so nobody is asked for the kind again.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

const maxOffers = 24

func checkOffers(m *CaseModel) error {
	if len(m.Offers) > maxOffers {
		return invalid("at most %d offers", maxOffers)
	}
	seen := map[string]bool{}
	for i, o := range m.Offers {
		name := firstNonEmpty(o.Label.String(), fmt.Sprintf("#%d", i+1))
		if !keyPattern.MatchString(o.Key) || seen[o.Key] {
			return invalid("the offer %s needs a key of its own", name)
		}
		seen[o.Key] = true
		if o.Label.String() == "" {
			return invalid("the offer %s has no name", name)
		}
		for _, k := range slices.Sorted(maps.Keys(o.Vars)) {
			at := slices.IndexFunc(m.Data, func(f store.DataField) bool { return f.Key == k })
			if at < 0 {
				return invalid("the offer %s sets %q, which is not in the case data", name, k)
			}
			if err := checkStartValue(m.Data[at], o.Vars[k]); err != nil {
				return invalid("the offer %s: %v", name, err)
			}
		}
	}
	return nil
}

// checkStartValue refuses what the field of an offer cannot hold.
func checkStartValue(f store.DataField, v any) error {
	name, ok := firstNonEmpty(f.Label, f.Key), true
	if emptyValue(v) {
		return fmt.Errorf("%s has no value", name)
	}
	switch f.Type {
	case "number", "money":
		_, ok = number(v)
	case "boolean", "checkbox":
		_, ok = v.(bool)
	case "date":
		ok = oneDay.MatchString(strOf(v)) && dayOf(v) != ""
	case "text", "longtext", "textarea", "enum", "select", "radio", "user", "org":
		_, ok = v.(string)
	}
	if !ok {
		return fmt.Errorf("the value of %s does not fit its kind", name)
	}
	if f.From != nil || f.Other {
		return nil // a list is looked at by checkOfferLists
	}
	for _, x := range codesOf(v) {
		if len(f.Options) > 0 && !slices.ContainsFunc(f.Options, func(o store.Option) bool { return o.Value == x }) {
			return fmt.Errorf("%q is not a choice of %s", x, name)
		}
	}
	return nil
}

// checkOfferLists asks of every offer what its start will be asked: that the
// codes stand in their lists and can be chosen.
func (s *Service) checkOfferLists(ctx context.Context, m *CaseModel, bad func(offer string, err error)) error {
	if m == nil {
		return nil
	}
	for _, o := range m.Offers {
		if err := s.checkDataLists(ctx, m, maps.Clone(o.Vars), nil); errors.Is(err, ErrInvalid) {
			bad(o.Label.String(), err)
		} else if err != nil {
			return err
		}
	}
	return nil
}

// SaveOffers is part of a draft version, as the rest of its case model is.
func (s *Service) SaveOffers(ctx context.Context, by Actor, vid string, offers []store.Offer) (*store.Version, error) {
	if !by.Has(RoleDesigner) {
		return nil, ErrForbidden
	}
	v, err := s.S.GetVersion(ctx, vid)
	if err != nil {
		return nil, err
	}
	if v.Status != store.Draft {
		return nil, conflict("version %d is %s; clone it to change the case model", v.No, v.Status)
	}
	m := store.CaseModel{}
	if v.Model != nil {
		m = *v.Model
	}
	if m.Offers = offers; len(offers) == 0 {
		m.Offers = nil
	}
	if err := checkOffers(&m); err != nil {
		return nil, err
	}
	var wrong error
	if err := s.checkOfferLists(ctx, &m, func(offer string, err error) {
		if wrong == nil {
			wrong = invalid("the offer %s: %s", offer, why(err))
		}
	}); err != nil || wrong != nil {
		return nil, cmp.Or(err, wrong)
	}
	v.Model = &m
	return v, s.record(ctx, by, "model.offers", "version", vid, map[string]any{"offers": len(offers)}, func(ctx context.Context) error { return s.S.PutVersion(ctx, v) })
}

// roundOf is the open round an offer is bound to, named by its id or its name.
func roundOf(st *RoundState, want string) *OpenRound {
	if st == nil || want == "" {
		return nil
	}
	for i, r := range st.Open {
		if r.ID == want || r.Name == want {
			return &st.Open[i]
		}
	}
	return nil
}

// OfferCard is an offer as the page shows it to one person.
type OfferCard struct {
	Key   string         `json:"key"`
	Label store.Text     `json:"label"`
	Text  store.Text     `json:"text,omitzero"`
	Tag   store.Text     `json:"tag,omitzero"`
	Go    store.Text     `json:"go,omitzero"`
	Vars  map[string]any `json:"vars,omitzero"`   // without those the person may not see; the start sets them all the same
	Round string         `json:"round,omitempty"` // the round its cases are opened in
	Shut  bool           `json:"shut,omitempty"`  // that round is not open now
	Sent  int            `json:"sent"`            // cases their organisation sent in
}

// offerCards are those the person may take, with how many their organisation,
// or they themselves without one, sent in. Only the number is told.
func (s *Service) offerCards(ctx context.Context, by Actor, key string, v *store.Version) ([]OfferCard, error) {
	m := v.Model
	var out []OfferCard
	sets := map[string]map[string]any{} // by offer: all it sets
	see, rules := s.Viewer(by), map[string]*fieldRule{}
	if len(m.Offers) > 0 {
		rules = see.of(ctx, v.ID)
	}
	roles, keys := s.inApp(ctx, by, engine.AppOf(ctx)), []string{}
	for _, o := range m.Offers {
		if len(o.Roles) == 0 || anyOf(roles, o.Roles) {
			vars := maps.Clone(o.Vars)
			for k, x := range o.Vars {
				keys = append(keys, k)
				if r := rules[k]; r != nil && (r.mask || see.show(roles, r, x) == nil) {
					delete(vars, k)
				}
			}
			sets[o.Key] = o.Vars
			out = append(out, OfferCard{Key: o.Key, Label: o.Label, Text: o.Text, Tag: o.Tag, Go: o.Go, Vars: vars, Round: o.Round})
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	org := s.orgOf(ctx, by.ID)
	if slices.ContainsFunc(out, func(o OfferCard) bool { return o.Round != "" }) {
		plan, err := s.roundPlan(ctx, key)
		if err != nil {
			return nil, err
		}
		st := plan.state(s.Now(), by.ID, org)
		for i, o := range out {
			if o.Round == "" {
				continue
			}
			if r := roundOf(st, o.Round); r != nil {
				out[i].Round = r.ID
			} else {
				out[i].Shut = true
			}
		}
	}
	q := store.HeadQuery{Processes: []string{key}, App: engine.AppOf(ctx), Vars: keys, Limit: MaxListCases}
	if org == "" {
		q.CreatedBy = by.ID
	}
	cs, err := s.S.CaseHeads(ctx, q)
	if err != nil {
		return nil, err
	}
	for _, c := range cs {
		if c.Organization != org || c.Status == string(engine.Cancelled) || c.Instance == nil || !s.sentIn(ctx, c) {
			continue
		}
		for i, o := range out {
			if set := sets[o.Key]; len(set) > 0 && !slices.ContainsFunc(slices.Collect(maps.Keys(set)), func(k string) bool { return asJSON(c.Instance.Vars[k]) != asJSON(set[k]) }) {
				out[i].Sent++
				break
			}
		}
	}
	return out, nil
}

// sentIn: the case has left the step everybody begins with.
func (s *Service) sentIn(ctx context.Context, c *store.Case) bool {
	p, _, err := s.Process(ctx, c.VersionID)
	if err != nil {
		return false
	}
	n := firstStep(p)
	return n == nil || !slices.ContainsFunc(c.Instance.Tokens, func(t *engine.Token) bool { return t.Node == n.ID })
}

// offerFor is the offer that values belong to when none was named, as in a row
// of an import: the one that says most about them. Whoever leaves the name out
// gets round no limit.
func offerFor(offers []store.Offer, vars map[string]any, may func(store.Offer) bool) int {
	at := -1
	for i, o := range offers {
		if slices.ContainsFunc(slices.Collect(maps.Keys(o.Vars)), func(k string) bool { return asJSON(vars[k]) != asJSON(o.Vars[k]) }) {
			continue
		}
		if at < 0 || len(o.Vars) > len(offers[at].Vars) || len(o.Vars) == len(offers[at].Vars) && !may(offers[at]) && may(o) {
			at = i
		}
	}
	return at
}

// takeOffer puts the values and the round of the offer a person chose into
// what opens the case: they are those of the case type, not what was sent.
func (s *Service) takeOffer(ctx context.Context, by Actor, app string, in *StartInput) error {
	free := in.Test || in.testParent || in.fromParent || in.Loaded || by.web || isSystem(by) // no person who chooses
	if in.Offer == "" && free {
		return nil
	}
	v, err := s.versionFor(ctx, in.ProcessKey, in.FiscalYear, nil)
	if in.VersionID != "" {
		v, err = s.S.GetVersion(ctx, in.VersionID)
	}
	if err != nil {
		if in.Offer == "" {
			return nil // said where the case is opened
		}
		return err
	}
	var offers []store.Offer
	if v.Model != nil {
		offers = v.Model.Offers
	}
	if in.Offer == "" && len(offers) == 0 {
		return nil
	}
	who := s.inApp(ctx, by, app)
	may := func(o store.Offer) bool { return len(o.Roles) == 0 || anyOf(who, o.Roles) || isSystem(by) }
	at := slices.IndexFunc(offers, func(o store.Offer) bool { return o.Key == in.Offer })
	switch {
	case in.Offer == "":
		if at = offerFor(offers, in.Vars, may); at < 0 {
			return invalid("choose the kind of request first")
		}
	case at < 0:
		return invalid("this kind of request is not offered any more: choose again")
	}
	o := offers[at]
	if !may(o) {
		return fmt.Errorf("%w: you cannot open this kind of request", ErrForbidden)
	}
	if o.Round != "" && !free {
		plan, err := s.roundPlan(ctx, v.ProcessKey)
		if err != nil {
			return err
		}
		r := roundOf(plan.state(s.Now(), by.ID, s.orgOf(ctx, by.ID)), o.Round)
		if r == nil {
			return conflict("the round of this kind of request is not open")
		}
		in.Round = r.ID
	}
	vars := maps.Clone(in.Vars)
	if vars == nil {
		vars = map[string]any{}
	}
	maps.Copy(vars, o.Vars)
	in.Vars = vars
	return nil
}
