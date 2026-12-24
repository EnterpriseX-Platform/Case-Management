package app

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// Which version of a micro app a new case runs on, inside an app: a list of
// rules in the release (type of request, year, amount), the first that fits
// decides. The answers are asked before the case is opened, because the form
// itself depends on them.

// cleanPick checks the rules of a draft and names their versions.
func (s *Service) cleanPick(ctx context.Context, p *store.AppPart) error {
	k := p.Pick
	if k == nil {
		return nil
	}
	if len(k.Rules) > 50 {
		return invalid("at most 50 rules choose a version")
	}
	for i := range k.Rules {
		r := &k.Rules[i]
		v, err := s.S.GetVersion(ctx, r.VersionID)
		if err != nil || v.ProcessKey != p.Process {
			return invalid("choose a version of %s", p.Process)
		}
		r.VersionNo = v.No
		if r.Min != nil && r.Max != nil && *r.Min > *r.Max {
			return invalid("rule %d: the amount ends before it begins", i+1)
		}
	}
	return nil
}

// checkPick looks at the rules before a release.
func (s *Service) checkPick(ctx context.Context, p store.AppPart, name string, say func(level, code, tab string, kv ...string)) {
	k := p.Pick
	if k == nil || !k.On {
		return
	}
	kind, amount := false, false
	for i, r := range k.Rules {
		if r.Value == "" && r.Year == 0 && r.Min == nil && r.Max == nil {
			say("error", "pick-empty", "parts", "part", name, "no", strconv.Itoa(i+1))
		}
		kind, amount = kind || r.Value != "", amount || r.Min != nil || r.Max != nil
	}
	if kind && k.Kind == "" || amount && k.Amount == "" {
		say("error", "pick-question", "parts", "part", name)
	}
	if p.Public != nil && (kind || amount) {
		say("warning", "pick-public", "parts", "part", name)
	}
	for _, x := range p.Each() {
		v, err := s.S.GetVersion(ctx, x.VersionID)
		if err != nil {
			continue
		}
		fs := s.asked(ctx, v)
		for _, q := range []struct {
			key  string
			used bool
		}{{k.Kind, kind}, {k.Amount, amount}} {
			if q.used && q.key != "" && !slices.ContainsFunc(fs, func(d AskedField) bool { return d.Key == q.key && d.Start }) {
				say("warning", "pick-unasked", "parts", "part", name, "no", strconv.Itoa(v.No), "field", askLabel(s, ctx, p.VersionID, q.key))
			}
		}
	}
}

func askLabel(s *Service, ctx context.Context, versionID, key string) string {
	if v, err := s.S.GetVersion(ctx, versionID); err == nil {
		for _, d := range s.asked(ctx, v) {
			if d.Key == key {
				return firstNonEmpty(d.Label, key)
			}
		}
	}
	return key
}

func amountOf(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case string:
		n, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(x), ",", ""), 64)
		return n, err == nil
	}
	return 0, false
}

// pickYear is the budget year the rules ask about: that of the case, else that
// of today. The offset of case numbers has no part in it.
func (s *Service) pickYear(ctx context.Context, fy int) int {
	if fy != 0 {
		return fy
	}
	return budgetYear(s.today(ctx))
}

// picked is the version for these answers and this year.
func (s *Service) picked(ctx context.Context, p *store.AppPart, vars map[string]any, fy int) string {
	if p.Pick == nil || !p.Pick.On {
		return p.VersionID
	}
	year := s.pickYear(ctx, fy)
	kind := ""
	if v := vars[p.Pick.Kind]; v != nil {
		kind = fmt.Sprint(v)
	}
	amount, known := amountOf(vars[p.Pick.Amount])
	for _, r := range p.Pick.Rules {
		if r.Value != "" && r.Value != kind || r.Year != 0 && r.Year != year ||
			(r.Min != nil || r.Max != nil) && (!known || r.Min != nil && amount < *r.Min || r.Max != nil && amount > *r.Max) {
			continue
		}
		return r.VersionID
	}
	return p.VersionID
}

// PickAsk is what has to be known before a case can be opened.
type PickAsk struct {
	Kind   *PickQuestion `json:"kind,omitempty"`
	Amount *PickQuestion `json:"amount,omitempty"`
	Years  []int         `json:"years,omitempty"`
	Titled bool          `json:"titled,omitempty"` // an answer names the case: no title is asked for
	Offers []OfferCard   `json:"offers,omitempty"` // the kinds of request to choose from
	Again  bool          `json:"again,omitempty"`  // a case can begin from an earlier one
	// Offered: there are kinds of request to choose from. With none in Offers
	// there is nothing this person may open.
	Offered bool `json:"offered,omitempty"`
}

type PickQuestion struct {
	Key     string         `json:"key"`
	Label   string         `json:"label"`
	Options []store.Option `json:"options,omitempty"`
}

// PickAsks tells the page of a new case what the rules of the app ask.
func (s *Service) PickAsks(ctx context.Context, by Actor, key string) (*PickAsk, error) {
	out := &PickAsk{}
	if a := s.TypeAccess(ctx, by, key); !a.Can("work") || !a.Allows("create") {
		return out, nil
	}
	if p := s.pinned(ctx, engine.AppOf(ctx), key); p != nil {
		out = s.pickAsks(ctx, p)
	}
	if v, err := s.versionFor(ctx, key, 0, nil); err == nil && v.Model != nil {
		out.Titled, out.Again = v.Model.TitleFrom != "", continueOf(v) != nil
		out.Offered = len(v.Model.Offers) > 0
		if out.Offers, err = s.offerCards(ctx, by, key, v); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) pickAsks(ctx context.Context, p *store.AppPart) *PickAsk {
	out := &PickAsk{}
	if p.Pick == nil || !p.Pick.On {
		return out
	}
	v, err := s.S.GetVersion(ctx, p.VersionID)
	if err != nil {
		return out
	}
	fs := s.asked(ctx, v)
	ask := func(k string) *PickQuestion {
		for _, d := range fs {
			if d.Key == k && k != "" {
				return &PickQuestion{Key: k, Label: firstNonEmpty(d.Label, k), Options: d.Options}
			}
		}
		return nil
	}
	for _, r := range p.Pick.Rules {
		if r.Value != "" && out.Kind == nil {
			out.Kind = ask(p.Pick.Kind)
		}
		if (r.Min != nil || r.Max != nil) && out.Amount == nil {
			out.Amount = ask(p.Pick.Amount)
		}
		if r.Year != 0 && !slices.Contains(out.Years, r.Year) {
			out.Years = append(out.Years, r.Year)
		}
	}
	if now := s.pickYear(ctx, 0); len(out.Years) > 0 && !slices.Contains(out.Years, now) {
		out.Years = append(out.Years, now)
	}
	slices.Sort(out.Years)
	return out
}

// answered: a person says what the rules ask before the case is opened.
func (s *Service) answered(ctx context.Context, p *store.AppPart, vars map[string]any) error {
	return s.pickAsks(ctx, p).answered(vars)
}

func (ask *PickAsk) answered(vars map[string]any) error {
	if q := ask.Kind; q != nil && (vars[q.Key] == nil || vars[q.Key] == "") {
		return invalid("answer this first: %s", q.Label)
	}
	if q := ask.Amount; q != nil {
		if _, ok := amountOf(vars[q.Key]); !ok {
			return invalid("answer this first: %s", q.Label)
		}
	}
	return nil
}

// stays refuses an answer on the start form that would have put the case on
// another version: that one has other questions and another way.
func (s *Service) stays(ctx context.Context, by Actor, c *store.Case, node string, data map[string]any) error {
	p := s.pinned(ctx, c.App, c.ProcessKey)
	if p == nil || p.Pick == nil || !p.Pick.On || c.Test || c.ParentID != "" || by.web || isSystem(by) || c.Instance == nil {
		return nil
	}
	x, _, err := s.Process(ctx, c.VersionID)
	if err != nil {
		return err
	}
	if n := firstStep(x); n == nil || n.ID != node {
		return nil
	}
	if s.picked(ctx, p, c.Instance.Vars, c.FiscalYear) != c.VersionID {
		return nil // opened under other rules
	}
	if s.picked(ctx, p, layer(c.Instance.Vars, data), c.FiscalYear) != c.VersionID {
		return invalid("with these answers the case needs another form: open a new case and give them there")
	}
	return nil
}

// eachVersion lists the parts once for every version their cases can run on.
func eachVersion(c *store.AppContent) []store.AppPart {
	var out []store.AppPart
	for _, p := range c.Parts {
		out = append(out, p.Each()...)
	}
	return out
}
