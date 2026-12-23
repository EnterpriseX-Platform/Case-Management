package engine

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
)

// A step can come back by the calendar: "every 3 months, 4 times". It stands
// on the step as cm:repeat (JSON). When the case gets there a table with one
// row per round is written, and the step is done once per row of it: each row
// keeps the answers of its round, with the day it opens and the day it is due.
// The rounds do not wait for each other: one that is late holds up nobody.
type Repeat struct {
	Every  int    `json:"every"`
	Unit   string `json:"unit"` // day | week | month
	Times  int    `json:"times"`
	First  string `json:"first,omitempty"`  // later: the first round opens after one period, else at once
	From   string `json:"from,omitempty"`   // date field the rounds are counted from; empty: the day the case gets here
	Within int    `json:"within,omitempty"` // days to answer; 0: until the day before the next round
}

// What the platform itself writes in the row of a round.
const (
	RoundNo    = "round"
	RoundOpens = "roundOpens"
	RoundDue   = "roundDue"
	RoundBy    = "roundBy"
	RoundAt    = "roundAt"
	RoundOf    = "roundOf" // how many there are, on the work only
)

// RoundVars are the names no form may use for an answer of a round.
var RoundVars = []string{RoundNo, RoundOpens, RoundDue, RoundBy, RoundAt, RoundOf}

// RepeatOf reads the rounds of a step; nil when it is done once.
func RepeatOf(n *bpmn.Node) (*Repeat, error) {
	if n == nil || strings.TrimSpace(n.Ext["repeat"]) == "" {
		return nil, nil
	}
	var x Repeat
	if err := json.Unmarshal([]byte(n.Ext["repeat"]), &x); err != nil {
		return nil, fmt.Errorf("the rounds of %q cannot be read: %w", firstNonEmpty(n.Name, n.ID), err)
	}
	return &x, nil
}

// Check says what is missing, in words for the builder.
func (x *Repeat) Check() error {
	switch {
	case x.Every < 1 || x.Every > 120:
		return fmt.Errorf("choose how much time lies between two rounds")
	case x.Unit != "day" && x.Unit != "week" && x.Unit != "month":
		return fmt.Errorf("choose days, weeks or months between the rounds")
	case x.Times < 1 || x.Times > 60:
		return fmt.Errorf("choose between 1 and 60 rounds")
	case x.Within < 0 || x.Within > 3660:
		return fmt.Errorf("choose how many days there are to answer a round")
	case x.First != "" && x.First != "now" && x.First != "later":
		return fmt.Errorf("choose when the first round opens")
	case x.From != "" && !identRe.MatchString(x.From):
		return fmt.Errorf("choose the date the rounds are counted from")
	}
	return nil
}

// at is the day n periods after base. The 31st is the last day of a shorter
// month, and the 31st again after it.
func (x *Repeat) at(base time.Time, n int) time.Time {
	n *= x.Every
	switch x.Unit {
	case "day":
		return base.AddDate(0, 0, n)
	case "week":
		return base.AddDate(0, 0, 7*n)
	}
	first := time.Date(base.Year(), base.Month()+time.Month(n), 1, 0, 0, 0, 0, base.Location())
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(base.Day(), last)-1)
}

// Rounds are the rows of the table, counted from a day.
func (x *Repeat) Rounds(base time.Time) []map[string]any {
	out := make([]map[string]any, x.Times)
	skip := 0
	if x.First == "later" {
		skip = 1
	}
	for i := range out {
		opens, due := x.at(base, i+skip), x.at(base, i+skip+1).AddDate(0, 0, -1)
		if x.Within > 0 {
			due = opens.AddDate(0, 0, x.Within)
		}
		out[i] = map[string]any{RoundNo: float64(i + 1), RoundOpens: opens.Format(time.DateOnly), RoundDue: due.Format(time.DateOnly)}
	}
	return out
}

func (r *run) zone() *time.Location {
	if r.e.Zone != nil {
		if z := r.e.Zone(r.ctx); z != nil {
			return z
		}
	}
	return r.e.Now().Location()
}

// dayIn is a day "2026-01-31" as it begins where the office is.
func (r *run) dayIn(v any) (time.Time, bool) {
	d, ok := day(v)
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, r.zone()), ok
}

func (r *run) enterRepeat(t *Token, n *bpmn.Node, x *Repeat) error {
	if err := x.Check(); err != nil {
		return fmt.Errorf("%s: %w", firstNonEmpty(n.Name, n.ID), err)
	}
	if n.MultiInstance == nil || RowField(n.MultiInstance.Collection) == "" {
		return fmt.Errorf("%s: no table for the rounds", firstNonEmpty(n.Name, n.ID))
	}
	now := r.e.Now().In(r.zone())
	base := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if x.From != "" {
		d, ok := r.dayIn(r.vars(t)[x.From])
		if !ok { // rounds on days nobody chose would be worse than a stop
			return fmt.Errorf("the date the rounds are counted from is not filled in")
		}
		base = d
	}
	var rows []any
	for _, row := range x.Rounds(base) {
		rows = append(rows, row)
	}
	r.in.Vars[RowField(n.MultiInstance.Collection)] = slices.Clone(rows)
	t.MIItems, t.MINext, t.MIOpen = rows, 0, 0
	r.addWaiting(t, WaitMulti)
	r.armBoundaries(t, n)
	for range rows {
		r.spawnInner(t, n)
	}
	return nil
}

// awaits parks one round until the day it opens; false: it is open now.
func (r *run) awaits(t *Token, n *bpmn.Node) bool {
	_, _, row := r.rowOf(t)
	opens, ok := r.dayIn(row[RoundOpens])
	if !ok || !r.e.Now().Before(opens) {
		return false
	}
	r.addWaiting(t, WaitTimer)
	r.fx.NewTimers = append(r.fx.NewTimers, Timer{InstanceID: r.in.ID, TokenID: t.ID, Node: n.ID, DueAt: opens})
	return true
}

// roundWork puts the day a round is due on its work.
func (r *run) roundWork(t *Token, w *WorkItem) {
	_, _, row := r.rowOf(t)
	if due, ok := r.dayIn(row[RoundDue]); ok {
		end := due.AddDate(0, 0, 1).Add(-time.Minute)
		w.SLA, w.DueAt = "", &end
	}
	if c := r.findToken(t.Scope); c != nil && w.Input != nil {
		w.Input[RoundOf] = len(c.MIItems)
	}
}

// keepRound stores the answers of one round. All of them: a figure that
// happens to be the same as one of the case was still reported.
func (r *run) keepRound(t *Token, by string, out map[string]any) {
	key, _, _ := r.rowOf(t)
	mine := map[string]any{}
	maps.Copy(mine, out)
	maps.DeleteFunc(mine, func(k string, _ any) bool {
		return k == key || k == r.elementVar(t) || SystemVars[k] || slices.Contains(RoundVars, k)
	})
	mine[RoundBy], mine[RoundAt] = by, r.e.Now().UTC().Format(time.RFC3339)
	r.put(t, mine)
}
