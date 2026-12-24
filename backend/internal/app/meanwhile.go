package app

import (
	"fmt"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Two people may answer at different steps of one case at the same time, and
// both pages show what the case held when they were opened. A page therefore
// says with its answers what it began with. A question its reader left alone
// keeps what the case has by now; one that both of them changed is told, with
// what the other wrote, and nothing is lost without anybody knowing.

// beganKey is where a page puts what its questions held when it was opened.
// No field can have this name (keyRe).
const beganKey = "$began"

// Meanwhile is a question somebody else answered while this person did.
type Meanwhile struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value any    `json:"value"` // what the case holds now
}

// MeanwhileError refuses answers that would replace those of somebody else.
type MeanwhileError struct{ List []Meanwhile }

func (e *MeanwhileError) Error() string {
	out := make([]string, len(e.List))
	for i, x := range e.List {
		out[i] = x.Label + ": somebody else answered this in the meantime"
	}
	return ErrConflict.Error() + ": " + strings.Join(out, "; ")
}

func (e *MeanwhileError) Unwrap() error { return ErrConflict }

func ownValue(v any) any { return ownCopy(map[string]any{"v": v})["v"] }

func sameAnswer(a, b any) bool {
	return emptyValue(a) && emptyValue(b) || asJSON(a) == asJSON(b)
}

// leftAlone puts what the case holds now in the place of what the person only
// sent back as they had found it.
func leftAlone(data, held map[string]any) {
	began, _ := data[beganKey].(map[string]any)
	for k, was := range began {
		if mine, sent := data[k]; sent && sameAnswer(mine, was) && !emptyValue(held[k]) && !sameAnswer(mine, held[k]) {
			data[k] = ownValue(held[k])
		}
	}
}

// meanwhile looks at the questions of a form that were answered by somebody
// else since the page was opened. began is taken out of the data before. f is
// the form as this person has it, so nothing they may not see is told.
func meanwhile(f *store.Form, data, held, began map[string]any) error {
	if len(began) == 0 {
		return nil
	}
	all := layer(held, data)
	var list []Meanwhile
	for _, fd := range fields(f) {
		k := strOf(fd["key"])
		was, told := began[k]
		mine, sent := data[k]
		if !told || !sent || !askedHere(fd) || !visibleNow(fd, all) || locked(fd, all) {
			continue
		}
		now := held[k]
		if a, b := typedIn(fd, was, 0), typedIn(fd, now, 0); a == b {
			continue // nobody else was there
		} else if c := typedIn(fd, mine, 0); c == b {
			continue // both say the same
		} else if must, _ := fd["required"].(bool); c == a && !(must && emptyValue(now)) {
			data[k] = ownValue(now)
			continue
		}
		list = append(list, Meanwhile{Key: k, Label: fmt.Sprint(fd["label"]), Value: now})
	}
	if len(list) > 0 {
		return &MeanwhileError{list}
	}
	return nil
}

// askedHere: the person types it in, or chooses it.
func askedHere(fd map[string]any) bool {
	ro, _ := fd["readOnly"].(bool)
	return !ro && !shownOnly(fd) && fd["type"] != "display" && strings.TrimSpace(strOf(fd["calc"])) == ""
}

// typedIn is an answer as it can be compared: of a table only the cells the
// person fills in, since the others are not the same on a page that hides them.
func typedIn(fd map[string]any, v any, depth int) string {
	if emptyValue(v) {
		return ""
	}
	rows, ok := v.([]any)
	if fd["type"] != "table" || !ok || depth > 3 {
		return asJSON(v)
	}
	cols := subFields(fd, "columns")
	out := make([]map[string]string, len(rows))
	for i, r := range rows {
		row, _ := r.(map[string]any)
		out[i] = map[string]string{}
		for _, c := range cols {
			if k := strOf(c["key"]); askedHere(c) && !emptyValue(row[k]) {
				out[i][k] = typedIn(c, row[k], depth+1)
			}
		}
	}
	return asJSON(out)
}
