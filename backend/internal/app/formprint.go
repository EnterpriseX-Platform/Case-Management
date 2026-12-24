package app

import (
	"context"
	"slices"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// The forms of a case for paper: each in the version the case runs on, without
// what the person may not see, and whether it was sent. The page prints them
// like letters, through the browser.

type PrintForm struct {
	Key    string         `json:"key"`
	Name   string         `json:"name"`
	Schema map[string]any `json:"schema"`
	SentAt *time.Time     `json:"sentAt,omitempty"` // empty: a draft still
	SentBy string         `json:"sentBy,omitempty"`
	Lost   bool           `json:"lost,omitempty"` // it was sent, and its form is not there any more
	Step   string         `json:"step,omitempty"` // the step that sent it
	// Own are the words of this step where the case holds those of a later one.
	Own        map[string]any `json:"own,omitempty"`
	form, node string
}

type CasePrint struct {
	Number string         `json:"number"`
	Title  string         `json:"title"`
	Forms  []PrintForm    `json:"forms"`
	Vars   map[string]any `json:"vars"`
	Scores []*GroupState  `json:"scores,omitempty"` // the points a committee gave
}

const (
	maxSigns    = 12
	maxSignText = 200
)

// checkSigns checks the signature lines of a form: "sign":[{"label":"Requester","field":"name"}].
func checkSigns(f *store.Form) error {
	raw, there := f.Schema["sign"]
	signs := subFields(f.Schema, "sign")
	if there && raw != nil && len(signs) != len(listIn(raw)) {
		return invalid("the signature lines cannot be read")
	}
	if len(signs) > maxSigns {
		return invalid("at most %d signature lines", maxSigns)
	}
	for _, x := range signs {
		if len([]rune(strOf(x["label"]))) > maxSignText {
			return invalid("the text of a signature line is too long")
		}
		if k := strOf(x["field"]); k != "" && fieldOf(fields(f), k) == nil {
			return invalid("a signature line takes its name from a field that is not on the form")
		}
	}
	return nil
}

// CasePrint gives the forms of the steps a case went through or stands at.
func (s *Service) CasePrint(ctx context.Context, by Actor, caseID string) (*CasePrint, error) {
	c, err := s.viewCase(ctx, by, caseID)
	if err != nil {
		return nil, err
	}
	if c.Instance == nil {
		return nil, store.ErrNotFound
	}
	if err := needRight(s.Access(ctx, by, c), RightPrint); err != nil {
		return nil, err
	}
	if err := s.Viewed(ctx, by, c); err != nil {
		return nil, err
	}
	forms, vars, all, err := s.formsSent(ctx, by, c)
	if err != nil {
		return nil, err
	}
	vars, all = s.PointsAway(ctx, by, c, vars, all)
	out := &CasePrint{Number: c.Number, Title: c.Title, Forms: []PrintForm{}, Vars: vars, Scores: s.CaseScores(ctx, by, c, all)}
	forms = slices.DeleteFunc(forms, func(f PrintForm) bool { return f.Lost }) // nothing to print
	out.Scores = slices.DeleteFunc(out.Scores, func(g *GroupState) bool { return !g.Done })
	out.Forms = append(out.Forms, forms...)
	return out, s.audit(ctx, by, "case.print", "case", c.ID, map[string]any{"forms": len(out.Forms)})
}
