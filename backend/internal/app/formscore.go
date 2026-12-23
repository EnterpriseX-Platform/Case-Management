package app

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Scored questions: a list of questions whose answers give points.
//
//	{ "key":"check", "type":"score", "passTotal":8, "advice":"…",
//	  "questions":[ { "key":"q1", "label":"…", "pass":2, "advice":"…",
//	    "options":[ { "value":"yes", "label":"Yes", "points":3, "detail":true, "file":true }, … ] } ] }
//
// An answer is kept as a row, readable without the form: q, question, a,
// answer, points, detail, files. The sum is <key>_score, and <key>_passed
// says whether the pass marks are reached; conditions and rules use both. The
// page shows the same numbers (frontend/src/lib/score.ts); only these count.
// An answer that asks for a detail or a file gives its points once it is there.

const (
	scoreSum     = "_score"
	scorePassed  = "_passed"
	maxQuestions = 200
	maxDetail    = 5000
)

// The names of the parts of scored questions: beside the questions themselves,
// which an office writes in Thai, also in files and letters.
var scoreColumns = []map[string]any{
	{"key": "question", "label": "คำถาม", "type": "text"},
	{"key": "answer", "label": "คำตอบ", "type": "text"},
	{"key": "points", "label": "คะแนน", "type": "number", "total": true},
	{"key": "detail", "label": "รายละเอียด", "type": "textarea"},
	{"key": "files", "label": "ไฟล์", "type": "file"},
}

func checkScore(fd map[string]any, depth int) error {
	name := fd["label"]
	if depth > 0 {
		return invalid("%v: scored questions stand outside tables", name)
	}
	qs := subFields(fd, "questions")
	if len(qs) > maxQuestions {
		return invalid("%v: at most %d questions", name, maxQuestions)
	}
	if v, ok := fd["passTotal"]; ok && v != nil {
		if _, ok := v.(float64); !ok {
			return invalid("%v: the pass mark must be a number", name)
		}
	}
	seen := map[string]bool{}
	for i, q := range qs {
		k := strOf(q["key"])
		if !keyRe.MatchString(k) || seen[k] {
			return invalid("%v: question %d needs a key of its own", name, i+1)
		}
		seen[k] = true
		if strings.TrimSpace(strOf(q["label"])) == "" {
			return invalid("%v: question %d has no text", name, i+1)
		}
		if v, ok := q["pass"]; ok && v != nil {
			if _, ok := v.(float64); !ok {
				return invalid("%v, question %d: the pass mark must be a number", name, i+1)
			}
		}
		values := map[string]bool{}
		opts := subFields(q, "options")
		if len(opts) == 0 {
			return invalid("%v: question %d has no answers", name, i+1)
		}
		for _, o := range opts {
			v := strOf(o["value"])
			if _, ok := o["points"].(float64); !ok || v == "" || values[v] {
				return invalid("%v, question %d: every answer needs its points and a value of its own", name, i+1)
			}
			values[v] = true
		}
	}
	return nil
}

// scoreFields works out the points of the scored questions in the data.
func scoreFields(fs []map[string]any, data map[string]any) {
	for _, fd := range fs {
		if fd["type"] != "score" {
			continue
		}
		k := strOf(fd["key"])
		delete(data, k+scoreSum)
		delete(data, k+scorePassed)
		v, there := data[k]
		if !there {
			continue
		}
		rows, sum, passed := scored(fd, listIn(v))
		if _, ok := v.([]any); ok || v == nil { // anything else is refused by the checks
			data[k] = rows
		}
		data[k+scoreSum], data[k+scorePassed] = sum, passed
	}
}

func scored(fd map[string]any, sent []any) (rows []any, sum float64, passed bool) {
	rows, passed = []any{}, true
	for _, q := range subFields(fd, "questions") {
		row, points := answerTo(q, sent)
		if row != nil {
			rows = append(rows, row)
			sum += points
		}
		if p, ok := q["pass"].(float64); ok && (row == nil || points < p) {
			passed = false
		}
	}
	sum = roundTo(sum, 6)
	if p, ok := fd["passTotal"].(float64); ok && sum < p {
		passed = false
	}
	return rows, sum, passed && len(rows) > 0
}

// answerTo is the row of a question, in the words and with the points of the
// form whatever was sent; nil when it was not answered.
func answerTo(q map[string]any, sent []any) (map[string]any, float64) {
	for _, r := range sent {
		m, _ := r.(map[string]any)
		if m == nil || m["q"] != q["key"] {
			continue
		}
		for _, o := range subFields(q, "options") {
			if o["value"] != m["a"] {
				continue
			}
			row := map[string]any{"q": q["key"], "question": q["label"], "a": m["a"], "answer": firstNonEmpty(strOf(o["label"]), strOf(m["a"]))}
			if x := strOf(m["detail"]); x != "" {
				row["detail"] = x
			}
			if fs := listIn(m["files"]); len(fileRefs(fs)) > 0 {
				row["files"] = fs
			}
			points, _ := o["points"].(float64)
			if lacks(o, row) != "" {
				points = 0
			}
			row["points"] = points
			return row, points
		}
	}
	return nil, 0
}

// lacks says what an answer still asks for.
func lacks(o, row map[string]any) string {
	if need, _ := o["detail"].(bool); need && strings.TrimSpace(strOf(row["detail"])) == "" {
		return "a detail"
	}
	if need, _ := o["file"].(bool); need && row["files"] == nil {
		return "a file"
	}
	return ""
}

// scoreErrors are what is missing in the answers: every question when the
// field is required, and what a given answer asks for in any case.
func scoreErrors(fd map[string]any, label string, v any) (errs []string) {
	rows, ok := v.([]any)
	if !ok {
		return []string{label + ": must be a list of answers"}
	}
	required, _ := fd["required"].(bool)
	for i, q := range subFields(fd, "questions") {
		at := fmt.Sprintf("%s, question %d", label, i+1)
		n := slices.IndexFunc(rows, func(r any) bool { m, _ := r.(map[string]any); return m != nil && m["q"] == q["key"] })
		if n < 0 {
			if required {
				errs = append(errs, at+": required")
			}
			continue
		}
		row := rows[n].(map[string]any)
		if len([]rune(strOf(row["detail"]))) > maxDetail {
			errs = append(errs, fmt.Sprintf("%s: at most %d characters", at, maxDetail))
		}
		for _, o := range subFields(q, "options") {
			if o["value"] == row["a"] {
				if what := lacks(o, row); what != "" {
					errs = append(errs, at+": this answer needs "+what)
				}
			}
		}
	}
	return errs
}

// scoreRules gives the sum and the result of scored questions the secrecy of the questions.
func scoreRules(rules map[string]*fieldRule) {
	for _, k := range slices.Collect(maps.Keys(rules)) {
		r := rules[k]
		if len(r.hidden) == 0 && !r.mask {
			continue
		}
		for _, x := range []string{k + scoreSum, k + scorePassed} {
			if rules[x] == nil {
				rules[x] = &fieldRule{hidden: r.hidden, mask: r.mask, unmask: r.unmask}
			}
		}
	}
}
