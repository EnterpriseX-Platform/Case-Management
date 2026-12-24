package app

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// Case numbers with a form of their own: parts the builder puts in a row. A
// case type without one keeps its usual number (PREFIX-year-00001). A number
// with an answer of the start form in it is given when that form is sent in;
// until then the case has a number that says so.

const maxNumberParts = 12

var numberPart = regexp.MustCompile(`^[\p{L}\p{M}\p{N}/._()-]{1,20}$`)

// numberFields are the kinds of answers that can stand in a number.
var numberFields = map[string]bool{"text": true, "enum": true, "org": true, "select": true, "radio": true, "number": true}

func cleanNumberFormat(f *store.CaseNumberFormat) error {
	if len(f.Parts) == 0 || len(f.Parts) > maxNumberParts {
		return invalid("a case number has 1 to %d parts", maxNumberParts)
	}
	runs, seen := 0, map[string]bool{}
	year := slices.ContainsFunc(f.Parts, func(p store.NumberPart) bool { return p.Kind == "year" })
	for i := range f.Parts {
		p := &f.Parts[i]
		out := store.NumberPart{Kind: p.Kind}
		switch p.Kind {
		case "prefix":
		case "text":
			if !numberPart.MatchString(p.Text) {
				return invalid("a text in a case number has 1 to 20 letters, digits or the signs - / . _ ( )")
			}
			out.Text = p.Text
		case "year":
			out.BE, out.Digits, out.Restart = p.BE, 4, p.Restart
			if p.Digits == 2 {
				out.Digits = 2
			}
		case "month":
			if out.Restart = p.Restart; p.Restart && !year {
				return invalid("a count that starts again every month needs the year in the number")
			}
		case "org":
			out.Restart = p.Restart
		case "field":
			if p.Field == "" {
				return invalid("choose the question whose answer stands in the case number")
			}
			out.Field, out.Restart = p.Field, p.Restart
			for k, v := range p.Codes {
				if v == "" {
					continue
				}
				if !numberPart.MatchString(v) {
					return invalid("a text in a case number has 1 to 20 letters, digits or the signs - / . _ ( )")
				}
				if out.Codes == nil {
					out.Codes = map[string]string{}
				}
				out.Codes[k] = v
			}
		case "run":
			if runs++; p.Digits < 1 || p.Digits > 10 {
				return invalid("the running number has 1 to 10 digits")
			}
			out.Digits = p.Digits
		default:
			return invalid("unknown part %q of a case number", p.Kind)
		}
		if p.Kind != "text" && p.Kind != "field" {
			if seen[p.Kind] && p.Kind != "year" {
				return invalid("this part stands in the case number twice")
			}
			seen[p.Kind] = true
		}
		*p = out
	}
	if runs != 1 {
		return invalid("a case number needs a running number")
	}
	return nil
}

// NumberFormat sets the form of the case numbers of a case type (nil: the
// usual one). Cases that are open keep theirs.
func (s *Service) NumberFormat(ctx context.Context, by Actor, key string, f *store.CaseNumberFormat) (*store.ProcessDef, error) {
	if !by.Has(RoleDesigner) {
		return nil, ErrForbidden
	}
	p, err := s.S.GetProcess(ctx, key)
	if err != nil {
		return nil, err
	}
	if f != nil {
		if err := cleanNumberFormat(f); err != nil {
			return nil, err
		}
		if err := s.numberAsks(ctx, key, f); err != nil {
			return nil, err
		}
	}
	p.Number = f
	return p, s.record(ctx, by, "process.number", "process", key, map[string]any{"number": f}, func(ctx context.Context) error { return s.S.PutProcess(ctx, p) })
}

// numberAsks refuses an answer that not everybody who meets the case may
// know: a case number is seen everywhere.
func (s *Service) numberAsks(ctx context.Context, key string, f *store.CaseNumberFormat) error {
	vs, err := s.S.ListVersions(ctx, key)
	if err != nil {
		return err
	}
	for _, p := range f.Parts {
		if p.Kind != "field" {
			continue
		}
		for _, v := range vs {
			if d := modelField(v, p.Field); d != nil && (guarded(d) || !numberFields[d.Type]) {
				return invalid("the answer to %q cannot stand in a case number: it is protected, or not a short text", firstNonEmpty(d.Label, d.Key))
			}
		}
	}
	return nil
}

func modelField(v *store.Version, key string) *store.DataField {
	if v == nil || v.Model == nil {
		return nil
	}
	for i := range v.Model.Data {
		if v.Model.Data[i].Key == key {
			return &v.Model.Data[i]
		}
	}
	return nil
}

// guarded: some of those who can open the case do not see the field in full.
func guarded(d *store.DataField) bool { return d.Mask || len(d.HiddenFor) > 0 || d.Personal != "" }

// numberAsk is what a number is made of.
type numberAsk struct {
	fy   int // of the case, 0: none
	test bool
	org  string
	vars map[string]any
	sent bool // the start form was sent in: an answer that is missing stays missing
}

func (s *Service) numberAsk(ctx context.Context, by Actor, in StartInput, versionID string, fy int) numberAsk {
	ask := numberAsk{fy: fy, test: in.Test || in.testParent, vars: s.openVars(ctx, versionID, in.Vars)}
	if p, _, err := s.Process(ctx, versionID); err == nil {
		ask.sent = firstStep(p) == nil // nothing to wait for
	}
	if !isSystem(by) && !by.web {
		ask.org = s.orgOf(ctx, by.ID)
	}
	if in.org != "" {
		ask.org = in.org
	}
	if in.ParentID != "" && ask.org == "" {
		if p, err := s.S.GetCase(ctx, in.ParentID); err == nil {
			ask.org = p.Organization
		}
	}
	return ask
}

// openVars are the values that may be seen by everybody who meets the case;
// a field can be protected later than the form of the number was made.
func (s *Service) openVars(ctx context.Context, versionID string, vars map[string]any) map[string]any {
	v, err := s.S.GetVersion(ctx, versionID)
	out := map[string]any{}
	for k, x := range vars {
		if d := modelField(v, k); err == nil && (d == nil || !guarded(d)) {
			out[k] = x
		}
	}
	return out
}

// caseNumber gives out the next number of a case type. Trials count for
// themselves, so they never use up a real number. The second result says that
// it only stands in until the start form is sent in.
func (s *Service) caseNumber(ctx context.Context, key string, ask numberAsk) (string, bool, error) {
	p, err := s.S.GetProcess(ctx, key)
	if err != nil {
		p = &store.ProcessDef{Key: key}
	}
	prefix := firstNonEmpty(p.NumberPrefix, strings.ToUpper(key))
	if part := s.pinned(ctx, engine.AppOf(ctx), key); part != nil && part.Prefix != "" {
		prefix = part.Prefix
	}
	year := s.numberYear(ctx, ask.fy)
	seq, form := fmt.Sprintf("%s-%d", key, year), func(n int) string { return fmt.Sprintf("%s-%d-%05d", prefix, year, n) }
	wait := false
	if p.Number != nil {
		seq, form, wait = s.formatted(ctx, p, prefix, year, ask)
	}
	if ask.test {
		was := form
		seq, form = "test:"+seq, func(n int) string { return "TEST-" + was(n) }
	}
	no, err := s.nextFree(ctx, seq, form)
	return no, wait, err
}

// nextFree counts on until a number was never given: two case types can end
// up with the same beginning.
func (s *Service) nextFree(ctx context.Context, seq string, form func(int) string) (string, error) {
	for {
		n, err := s.S.NextCaseNumber(ctx, seq)
		if err != nil {
			return "", err
		}
		no := form(n)
		if cs, err := s.S.FindCases(ctx, store.CaseFilter{Number: no, Limit: 1}); err != nil {
			return "", err
		} else if len(cs) == 0 {
			return no, nil
		}
	}
}

// formatted is the count and the look of a number with parts; wait: an answer
// is still missing, so the number only stands in for the real one.
func (s *Service) formatted(ctx context.Context, p *store.ProcessDef, prefix string, seqYear int, ask numberAsk) (string, func(int) string, bool) {
	now := s.Now().In(s.localZone(ctx))
	y := ask.fy
	if y == 0 {
		y = now.Year()
	}
	seq, restarts := p.Key, false
	parts := p.Number.Parts
	again := func(kind string) bool {
		return slices.ContainsFunc(parts, func(x store.NumberPart) bool { return x.Kind == kind && x.Restart })
	}
	if again("year") || again("month") { // the count of the usual numbers goes on
		seq, restarts = fmt.Sprintf("%s-%d", seq, seqYear), true
	}
	if again("month") {
		seq += now.Format("-m01")
	}
	words := make([]string, len(parts))
	for i, x := range parts {
		switch x.Kind {
		case "prefix":
			words[i] = prefix
		case "text":
			words[i] = x.Text
		case "year":
			n := y
			if x.BE {
				n += 543
			}
			if words[i] = fmt.Sprint(n); x.Digits == 2 {
				words[i] = fmt.Sprintf("%02d", n%100)
			}
		case "month":
			words[i] = now.Format("01")
		case "org":
			words[i] = numberWord(ask.org)
			if x.Restart {
				seq, restarts = seq+"|o:"+words[i], true
			}
		case "field":
			v, ok := ask.vars[x.Field]
			if (!ok || v == nil || v == "") && !ask.sent {
				return "wait:" + p.Key, func(n int) string { return fmt.Sprintf("NEW-%s-%05d", prefix, n) }, true
			}
			if words[i] = x.Codes[fmt.Sprint(v)]; words[i] == "" {
				words[i] = numberWord(v)
			}
			if x.Restart {
				seq, restarts = seq+"|f:"+x.Field+"="+words[i], true
			}
		}
	}
	if !restarts {
		seq += "-all"
	}
	return seq, func(n int) string {
		var b strings.Builder
		for i, x := range parts {
			if x.Kind == "run" {
				fmt.Fprintf(&b, "%0*d", x.Digits, n)
			} else {
				b.WriteString(words[i])
			}
		}
		return b.String()
	}, false
}

// numberWord makes an answer fit into a number ("0": there is none).
func numberWord(v any) string {
	if v == nil {
		return "0"
	}
	var out []rune
	for _, r := range strings.ToUpper(strings.TrimSpace(fmt.Sprint(v))) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '-' || r == '.' {
			out = append(out, r)
		}
		if len(out) == 20 {
			break
		}
	}
	if len(out) == 0 {
		return "0"
	}
	return string(out)
}

// claimNumber makes sure, inside the transaction that stores the case, that
// nobody took the number since it was given out: another case type counts for
// itself and may arrive at the same one.
func (s *Service) claimNumber(ctx context.Context, no string, next func() (string, error)) (string, error) {
	for {
		if err := s.S.Lock(ctx, "case number "+strings.ToUpper(no)); err != nil {
			return "", err
		}
		cs, err := s.S.FindCases(ctx, store.CaseFilter{Number: no, Limit: 1})
		if err != nil || len(cs) == 0 {
			return no, err
		}
		if no, err = next(); err != nil {
			return "", err
		}
	}
}

// numbered gives a case its real number once the start form is sent in.
func (s *Service) numbered(ctx context.Context, by Actor, c *store.Case, w *store.Work, data map[string]any) error {
	if !c.Unnumbered {
		return nil
	}
	vars := map[string]any{}
	for _, m := range []map[string]any{c.Instance.Vars, data} {
		maps.Copy(vars, s.openVars(ctx, c.VersionID, m))
	}
	ctx = engine.WithApp(ctx, c.App)
	next := func() (string, error) {
		no, _, err := s.caseNumber(ctx, c.ProcessKey, numberAsk{fy: c.FiscalYear, test: c.Test, org: c.Organization, vars: vars, sent: true})
		return no, err
	}
	no, err := next()
	if err == nil {
		no, err = s.claimNumber(ctx, no, next)
	}
	if err != nil {
		return err
	}
	was := c.Number
	c.Number, c.Unnumbered, c.Instance.Vars["caseNumber"], w.CaseNumber = no, false, no, no
	ws, err := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID})
	if err != nil {
		return err
	}
	sortByID(ws)
	for _, x := range ws {
		if x.ID != w.ID {
			if x, err = s.S.HoldWork(ctx, x.ID); err != nil { // somebody may have taken it since
				return err
			}
			x.CaseNumber = no
			if err := s.S.PutWork(ctx, x); err != nil {
				return err
			}
		}
	}
	return s.auditCase(ctx, by, "case.number", c, map[string]any{"number": no, "before": was})
}
