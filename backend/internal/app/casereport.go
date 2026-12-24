package app

// The document of one case: a report written as a document (reportdoc.go) that
// a case type names for its cases. Its texts may hold what the case says,
// {{case.number}} or {{data.<field>}}; a text that is nothing but a table of
// the case becomes that table, and every part with figures counts this case
// alone. It says what the reader may see and nothing else. Because the case
// type names it, whoever may print a case may have it made.

import (
	"context"
	"regexp"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// caseSlots are the places for what every case has.
var caseSlots = []string{"case.number", "case.title", "case.created", "case.by", "case.organisation", "case.stage", "case.status"}

var onlySlot = regexp.MustCompile(`^\s*\{\{\s*data\.([\w-]+)\s*\}\}\s*$`)

func ofCaseSlot(k string) bool {
	f, data := strings.CutPrefix(k, "data.")
	return contains(caseSlots, k) || data && fieldPattern.MatchString(f)
}

// reportCase is a case in words, for a document about it.
type reportCase struct {
	number string
	values map[string]string
	tables map[string]*DocBlock
}

// table is what a text stands for that only names a table; nil for any other.
func (r *reportCase) table(text string) *DocBlock {
	if r == nil {
		return nil
	}
	if m := onlySlot.FindStringSubmatch(text); m != nil {
		return r.tables[m[1]]
	}
	return nil
}

func (s *Service) reportCase(ctx context.Context, by Actor, c *store.Case, lang string) (*reportCase, error) {
	v, err := s.S.GetVersion(ctx, c.VersionID)
	if err != nil {
		return nil, err
	}
	l, err := s.oneCase(ctx, by, c)
	if err != nil {
		return nil, err
	}
	words, loc := s.docWords(ctx, lang), s.localZone(ctx)
	say := func(k string) string { return strOf(l.shown(ctx, c, k)) }
	out := &reportCase{number: c.Number, tables: map[string]*DocBlock{}, values: map[string]string{"case.number": c.Number, "case.title": c.Title, "case.created": words.date(c.CreatedAt),
		"case.by": s.People(ctx, c.CreatedBy)[c.CreatedBy], "case.organisation": say("organisation"), "case.stage": say("stage"), "case.status": words.say(c.Status)}}
	vars, fv := s.RedactVars(ctx, by, c, c.Instance.Vars, "")
	for _, f := range s.NamedFields(ctx, c, vars, s.ShownFields(ctx, v, vars)) {
		val := vars[f.Key]
		if fv.Hidden[f.Key] || emptyValue(val) {
			continue
		}
		rows, many := val.([]any)
		if many && len(f.Columns) > 0 {
			t := s.letterTable(ctx, f, val, loc)
			out.tables[f.Key] = &DocBlock{Type: "table", Title: firstNonEmpty(f.Label, f.Key), Table: &DocTable{LetterTable: t}}
		}
		text := ""
		if f.Type == "file" {
			var names []string
			for _, x := range rows {
				if m, ok := x.(map[string]any); ok {
					names = append(names, strOf(m["name"]))
				}
			}
			text = strings.Join(names, ", ")
		} else if d, ok := dateOf(strOf(val)); ok && f.Type == "date" {
			text = words.date(d)
		} else {
			text = s.letterText(ctx, f, val, loc)
		}
		out.values["data."+f.Key] = text
	}
	return out, nil
}

type theCaseKey struct{}

// theCase is the one case all figures are about, with all its data; the person
// was let in to it already. nil: they are about every case the person may see.
func theCase(ctx context.Context) *store.Case {
	c, _ := ctx.Value(theCaseKey{}).(*store.Case)
	return c
}

// caseDoc works out the document of a case the person may see. Its figures
// come from this case as it is, without looking for it among all the others.
func (s *Service) caseDoc(ctx context.Context, by Actor, t *store.ReportTemplate, c *store.Case) (*ReportDoc, error) {
	of, err := s.reportCase(ctx, by, c, t.Lang)
	if err != nil {
		return nil, err
	}
	return s.runReportDoc(context.WithValue(ctx, theCaseKey{}, c), by, t, nil, of)
}

// CaseReport makes the document of a case as a PDF.
func (s *Service) CaseReport(ctx context.Context, by Actor, caseID string) (*File, error) {
	c, err := s.viewCase(ctx, by, caseID)
	if err != nil {
		return nil, err
	}
	if err := needRight(s.Access(ctx, by, c), RightPrint); err != nil {
		return nil, err
	}
	v, err := s.S.GetVersion(ctx, c.VersionID)
	if err != nil {
		return nil, err
	}
	if c.Instance == nil || v.Model == nil || v.Model.Head == nil || v.Model.Head.Print == nil {
		return nil, store.ErrNotFound
	}
	t, err := s.findReport(ctx, v.Model.Head.Print.Report)
	if err != nil {
		return nil, err
	}
	if t.Kind != documentKind || t.Live == 0 {
		return nil, invalid("the document of this case type is not published yet")
	}
	if err := s.Viewed(ctx, by, c); err != nil {
		return nil, err
	}
	x := *t
	x.Ask, x.From, x.To = nil, "", "" // it is about one case: nobody is asked for a year
	d, err := s.caseDoc(ctx, by, &x, c)
	if err != nil {
		return nil, err
	}
	if err := s.audit(ctx, by, "case.print", "case", c.ID, map[string]any{"report": t.Name}); err != nil {
		return nil, err
	}
	f, err := s.reportDocFile(ctx, d, "pdf")
	if err == nil {
		f.Name = fileName(t.Name+" "+c.Number, "pdf", s.Now())
	}
	return f, err
}
