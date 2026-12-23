package app

// The description (OpenAPI 3.1) of an app for people who connect another
// system to it. It is made from what the app is: its case types, the forms of
// their steps, the messages its flows wait for and its data sets. Nothing
// here knows an app, a case type or a field by name.
//
// AppSpec writes the document from a SpecApp and looks at nothing else;
// speccollect.go fills the SpecApp for one reader.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// SpecApp is what is said about an app.
type SpecApp struct {
	Key, Name, About string
	Release          int  // 0 = a draft
	Draft            bool // not what people use now
	Server           string
	System           bool // for another system: only what its roles reach
	Types            []SpecType
	Lists            map[string][]store.Option // choices of the register, by list
	Datasets         []SpecSet
	MaxBytes         int64
	FileTypes        []string
}

// SpecType is one case type, on one version.
type SpecType struct {
	ID       string // its name among the schemas
	Key      string
	Name     string
	Version  int
	Create   bool
	Manage   bool
	Asks     *PickAsk // to be known before a case is opened
	First    string   // the step a new case begins with
	Open     []map[string]any
	Data     []store.DataField
	Masked   map[string]bool
	Stages   []store.Stage
	Steps    []SpecStep
	Messages []SpecMessage
	Titled   bool // an answer names the case
}

type SpecStep struct {
	Node, Name string
	Role       string // as people read it
	Fields     []map[string]any
	Pages      map[string]string // pages that can be skipped -> when
	Skips      map[string]string // the same pages -> the condition itself, for the example only
	Decision   string            // yes/no value that has to be given
	Panel      *engine.Panel     // of kind score
	Back       []BackStep        // where it can be sent back to
	Rules      []string          // what is checked across the answers, in the words of the builder
	Closed     string            // why the reader cannot answer it: people | confirm
}

type SpecMessage struct{ Name, Step string }

type SpecSet struct {
	store.Dataset
	Cols []DataCol
}

// ---- JSON that keeps its order: fields stand as they stand on the form

type specKV struct {
	k string
	v any
}
type specObj []specKV

func so(kv ...any) specObj {
	var o specObj
	for i := 0; i+1 < len(kv); i += 2 {
		o = append(o, specKV{kv[i].(string), kv[i+1]})
	}
	return o
}

func (o *specObj) set(k string, v any) {
	for i := range *o {
		if (*o)[i].k == k {
			(*o)[i].v = v
			return
		}
	}
	*o = append(*o, specKV{k, v})
}

func (o specObj) get(k string) any {
	for _, x := range o {
		if x.k == k {
			return x.v
		}
	}
	return nil
}

func (o specObj) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, x := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(x.k)
		v, err := json.Marshal(x.v)
		if err != nil {
			return nil, err
		}
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// ---- one question

const (
	specMostChoices = 200 // a longer list is told by its first choices
	specFewChoices  = 20
)

// specFileRef stands for a file in the examples: the real one is what sending it answers.
var specFileRef = so("id", "id-from-POST-files", "name", "document.pdf", "size", 1024)

var fileRefSchema = so("$ref", "#/components/schemas/FileRef")

// specWriter turns the questions of a form into schemas.
type specWriter struct {
	lists  map[string][]store.Option
	hidden func(key string) bool // may not even be named
	pages  map[string]string
}

func sentences(xs ...string) string {
	var out []string
	for _, x := range xs {
		if x = strings.TrimSpace(x); x != "" {
			if !strings.HasSuffix(x, ".") && !strings.HasSuffix(x, "\n") {
				x += "."
			}
			out = append(out, x)
		}
	}
	return strings.Join(out, " ")
}

// asks reports whether an answer to the question is taken from who sends the form.
func specAsks(fd map[string]any) bool {
	ro, _ := fd["readOnly"].(bool)
	return strOf(fd["key"]) != "" && !shownOnly(fd) && fd["type"] != "display" && !ro && strings.TrimSpace(strOf(fd["calc"])) == ""
}

func optionsOf(fd map[string]any) []store.Option {
	var out []store.Option
	for _, o := range listIn(fd["options"]) {
		switch x := o.(type) {
		case string:
			out = append(out, store.Option{Value: x, Label: x})
		case map[string]any:
			if v := x["value"]; v != nil {
				out = append(out, store.Option{Value: fmt.Sprint(v), Label: firstNonEmpty(strOf(x["label"]), fmt.Sprint(v))})
			}
		}
	}
	return out
}

func choiceWords(os []store.Option) string {
	var out []string
	for _, o := range os {
		if o.Label == "" || o.Label == o.Value {
			out = append(out, o.Value)
		} else {
			out = append(out, o.Value+" = "+o.Label)
		}
	}
	return strings.Join(out, "; ")
}

// choice is the schema of one chosen value.
func (w *specWriter) choice(fd map[string]any, beside []map[string]any) (specObj, string) {
	os, about := optionsOf(fd), ""
	c := choiceFrom(fd)
	if c != nil {
		os = nil
		for _, o := range w.lists[c.List] {
			if len(c.Only) == 0 || contains(c.Only, o.Value) {
				os = append(os, o)
			}
		}
		about = "The code of an entry of a list the organisation looks after; what can be chosen changes with the list"
		if c.Within != "" && !w.hidden(c.Within) {
			about += ", and depends on " + w.name(c.Within, beside)
		}
	}
	s := so("type", "string")
	if len(os) == 0 {
		return s, about
	}
	s.set("examples", []any{os[0].Value})
	if takesOther(fd) {
		return s, sentences(about, "Choices: "+choiceWords(os[:min(len(os), specMostChoices)]), "Something else can be written too")
	}
	if len(os) > specMostChoices {
		return s, sentences(about, fmt.Sprintf("%d choices, for example: %s", len(os), choiceWords(os[:specFewChoices])))
	}
	vals := make([]any, len(os))
	for i, o := range os {
		vals[i] = o.Value
	}
	s = so("type", "string", "enum", vals, "x-choices", os)
	return s, sentences(about, "Choices: "+choiceWords(os))
}

// name is a question as people read it.
func (w *specWriter) name(key string, beside []map[string]any) string {
	if fd := fieldOf(beside, key); fd != nil {
		if l := strOf(fd["label"]); l != "" {
			return fmt.Sprintf("%q (%s)", l, key)
		}
	}
	return key
}

type specCond struct {
	Field string `json:"field"` // as people read it
	Op    string `json:"op"`
	Value string `json:"value,omitempty"`
}

// conds are the parts of a condition; ok is false when it cannot be told to
// this reader, because it rests on something they may not know of.
func (w *specWriter) conds(cond any, beside []map[string]any) (out []specCond, either, ok bool) {
	c, _ := cond.(map[string]any)
	either, _ = c["any"].(bool)
	for _, r := range subFields(c, "rules") {
		f := strOf(r["field"])
		if f == "" {
			continue
		}
		if w.unseen(f) || w.unseen(strOf(r["other"])) {
			return nil, false, false
		}
		v := ""
		if r["value"] != nil {
			v = fmt.Sprint(r["value"])
		}
		for _, o := range optionsOf(fieldOf(beside, f)) {
			if o.Value == v && o.Label != v {
				v = fmt.Sprintf("%s (%s)", v, o.Label)
			}
		}
		if o := strOf(r["other"]); o != "" {
			v = w.name(o, beside)
		}
		out = append(out, specCond{w.name(f, beside), strOf(r["op"]), v})
	}
	return out, either, true
}

var specOps = map[string]string{"eq": "is", "ne": "is not", "gt": "is more than", "gte": "is at least", "lt": "is less than", "lte": "is at most",
	"empty": "is empty", "filled": "is filled in", "has": "contains"}

// when says in words when a condition is met; "" when it cannot be said.
func (w *specWriter) when(cond any, expr string, beside []map[string]any) string {
	cs, either, ok := w.conds(cond, beside)
	if !ok {
		return ""
	}
	var out []string
	for _, c := range cs {
		out = append(out, strings.TrimSpace(c.Field+" "+firstNonEmpty(specOps[c.Op], c.Op)+" "+c.Value))
	}
	if len(out) > 0 {
		if either {
			return strings.Join(out, " or ")
		}
		return strings.Join(out, " and ")
	}
	if expr = strings.TrimSpace(expr); expr == "true" || w.unseen(expr) {
		return ""
	}
	return expr
}

var specWord = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)

func (w *specWriter) unseen(expr string) bool {
	return w.hidden != nil && slices.ContainsFunc(specWord.FindAllString(expr, -1), w.hidden)
}

// field is the schema of one question. needed says that every answer has to
// have it; sometimes that it is needed only when it is asked.
func (w *specWriter) field(fd map[string]any, beside []map[string]any) (s specObj, needed bool) {
	req, _ := fd["required"].(bool)
	typ := strOf(fd["type"])
	var about []string
	say := func(x string) { about = append(about, x) }
	say(strOf(fd["help"]))
	switch typ {
	case "number", "money":
		s = so("type", "number")
		if v, ok := number(fd["min"]); ok {
			s.set("minimum", v)
		}
		if v, ok := number(fd["max"]); ok {
			s.set("maximum", v)
		}
		if u := strOf(fd["unit"]); u != "" {
			say("Unit: " + u)
		}
		if n, ok := decimalsOf(fd); ok {
			say(fmt.Sprintf("Rounded to %d decimals", n))
		}
	case "date":
		s = so("type", "string", "format", "date")
		for _, lim := range dateLimits {
			x := strOf(fd[lim])
			if k, ok := strings.CutPrefix(x, "="); ok {
				if w.hidden(k) {
					continue
				}
				x = w.name(k, beside)
			}
			if x != "" {
				say(map[string]string{"notBefore": "Not before ", "notAfter": "Not after "}[lim] + x)
			}
		}
	case "checkbox":
		s = so("type", "boolean")
	case "consent":
		s = so("type", "boolean")
		say("Consent of the person the case is about: true = given, false = not given; both are an answer")
	case "select", "radio":
		var words string
		s, words = w.choice(fd, beside)
		say(words)
	case "multiselect":
		one, words := w.choice(fd, beside)
		s = so("type", "array", "items", one)
		say(words)
	case "user":
		s = so("type", "string")
		s.set("examples", []any{"id-of-a-person"})
		say("The id of a person of the organisation")
	case "org":
		s = so("type", "string")
		say("The code of an organisation of the register")
	case "case":
		s = so("type", "string")
		s.set("examples", []any{"number-of-a-case"})
		say("The number of a case of the type " + strOf(fd["process"]))
	case "file":
		s = so("type", "array", "items", fileRefSchema)
		say("Send each file to POST /files first and put here what it answers")
		if n, _ := fd["max"].(float64); n > 0 {
			s.set("maxItems", int(n))
		}
		var kinds []string
		for _, k := range listIn(fd["accept"]) {
			kinds = append(kinds, fileKinds[strOf(k)]...)
		}
		if len(kinds) > 0 {
			say("Kinds of file: " + strings.Join(kinds, ", "))
		}
		if mb, _ := fd["maxMB"].(float64); mb > 0 {
			say(fmt.Sprintf("At most %v MB each", mb))
		}
	case "table":
		cols := subFields(fd, "columns")
		s = so("type", "array", "maxItems", MaxRows, "items", w.object(cols, append(slices.Clone(cols), beside...)))
		var fixed []string
		for i, r := range subFields(fd, "start") {
			if keep, _ := r["keep"].(bool); keep {
				fixed = append(fixed, fmt.Sprintf("%s = %s", strOf(r["id"]), startRowName(fd, r, i)))
			}
		}
		if len(fixed) > 0 {
			items := s.get("items").(specObj)
			props, _ := items.get("properties").(specObj)
			props.set(startMark, so("type", "string", "description", "Which of the rows that have to stay this is."))
			items.set("properties", props)
			s.set("items", items)
			say("These rows have to stay, each with its mark in " + startMark + ": " + strings.Join(fixed, "; "))
		}
	case "score":
		s = w.score(fd, req)
		say("The points are worked out by the server")
	default: // text, textarea
		s = so("type", "string")
		if n, ok := number(fd["minLen"]); ok && n > 0 {
			s.set("minLength", int(n))
		}
		if n, ok := number(fd["maxLen"]); ok {
			s.set("maxLength", int(n))
		}
		if p := strOf(fd["pattern"]); p != "" {
			if _, err := regexp.Compile("^(?:" + p + ")$"); err == nil {
				s.set("pattern", "^(?:"+p+")$")
			}
		}
	}
	needed = req
	page := strOf(fd["page"])
	skip, skips := w.pages[page]
	switch {
	case strOf(fd["visibleIf"]) != "" || skips:
		needed = false
		why := []string{}
		if strOf(fd["visibleIf"]) != "" {
			why = append(why, firstNonEmpty(w.when(fd["show"], strOf(fd["visibleIf"]), beside), "other answers ask for it"))
		}
		if skips {
			why = append(why, "not "+firstNonEmpty("("+skip+")", "skipped"))
		}
		if x := strings.Join(why, ", and "); req {
			say("Required, but only asked when " + x + "; otherwise what is sent here is not taken")
		} else {
			say("Only asked when " + x + "; otherwise what is sent here is not taken")
		}
	case len(subFields(asMap(fd["lock"]), "rules")) > 0:
		needed = false
		if x := w.when(fd["lock"], "", beside); x != "" {
			say("Cannot be changed when " + x)
		} else {
			say("Cannot be changed in some cases")
		}
		if req {
			say("Required otherwise")
		}
	}
	if typ == "table" && len(subFields(fd, "start")) > 0 && needed {
		needed = false
		say("Left out, the table begins with the rows of the form")
	}
	if needed { // an empty answer is none
		switch s.get("type") {
		case "string":
			if s.get("enum") == nil && s.get("format") == nil && s.get("minLength") == nil {
				s.set("minLength", 1)
			}
		case "array":
			if typ != "score" {
				s.set("minItems", 1)
			}
		}
	}
	if m := strOf(fd["message"]); m != "" {
		say("When it does not fit: " + m)
	}
	head := so("title", firstNonEmpty(strOf(fd["label"]), strOf(fd["key"])))
	if d := sentences(about...); d != "" {
		head.set("description", d)
	}
	s = append(head, s...)
	if strOf(fd["visibleIf"]) != "" || skips {
		s.set("x-asked", "sometimes")
	}
	// the same once more for programs that show it, such as our own page
	s.set("x-kind", typ)
	if h := strOf(fd["help"]); h != "" {
		s.set("x-help", h)
	}
	if u := strOf(fd["unit"]); u != "" {
		s.set("x-unit", u)
	}
	if req && !needed {
		s.set("x-required", "sometimes")
	}
	if cs, either, _ := w.conds(fd["show"], beside); len(cs) > 0 {
		s.set("x-when", so("any", either, "rules", cs))
	}
	return s, needed
}

func asMap(v any) map[string]any { m, _ := v.(map[string]any); return m }

func (w *specWriter) score(fd map[string]any, req bool) specObj {
	var ks []any
	var words []string
	for _, q := range subFields(fd, "questions") {
		ks = append(ks, strOf(q["key"]))
		var os []string
		for _, o := range subFields(q, "options") {
			x := strOf(o["value"]) + " = " + firstNonEmpty(strOf(o["label"]), strOf(o["value"]))
			if need, _ := o["detail"].(bool); need {
				x += " (needs a detail)"
			}
			if need, _ := o["file"].(bool); need {
				x += " (needs a file)"
			}
			os = append(os, x)
		}
		words = append(words, fmt.Sprintf("%s: %s (%s)", strOf(q["key"]), strOf(q["label"]), strings.Join(os, "; ")))
	}
	q := so("type", "string", "description", "The question. "+strings.Join(words, " / "))
	if len(ks) > 0 {
		q.set("enum", ks)
	}
	s := so("type", "array", "items", so("type", "object", "properties", so("q", q, "a", so("type", "string", "description", "The answer chosen."),
		"detail", so("type", "string", "maxLength", maxDetail), "files", so("type", "array", "items", fileRefSchema)), "required", []string{"q", "a"}))
	if req {
		s.set("minItems", len(ks))
	}
	s.set("examples", []any{specScore(fd)})
	return s
}

// specScore answers every question, with the option that asks the least more.
func specScore(fd map[string]any) []any {
	out := []any{}
	for _, q := range subFields(fd, "questions") {
		var best specObj
		least := 9
		for _, o := range subFields(q, "options") {
			row, more := so("q", strOf(q["key"]), "a", strOf(o["value"])), 0
			if need, _ := o["detail"].(bool); need {
				row.set("detail", "text")
				more++
			}
			if need, _ := o["file"].(bool); need {
				row.set("files", []any{specFileRef})
				more += 2
			}
			if more < least {
				best, least = row, more
			}
		}
		if best != nil {
			out = append(out, best)
		}
	}
	return out
}

// object is the schema of a set of questions answered together.
func (w *specWriter) object(fs, beside []map[string]any) specObj {
	props, need := specObj{}, []string{}
	for _, fd := range fs {
		if !specAsks(fd) {
			continue
		}
		s, needed := w.field(fd, beside)
		k := strOf(fd["key"])
		props.set(k, s)
		if needed {
			need = append(need, k)
		}
	}
	out := so("type", "object", "properties", props)
	if len(need) > 0 {
		out.set("required", need)
	}
	return out
}

// ---- the data of a case, as it is read

var specDataTypes = map[string]specObj{
	"number": so("type", "number"), "money": so("type", "number"), "date": so("type", "string", "format", "date"),
	"boolean": so("type", "boolean"), "checkbox": so("type", "boolean"), "consent": so("type", "boolean"),
}

func (w *specWriter) data(fs []store.DataField, masked map[string]bool) specObj {
	props := specObj{}
	for _, f := range fs {
		if w.hidden(f.Key) {
			continue
		}
		s, ok := specDataTypes[f.Type]
		switch {
		case masked[f.Key]:
			s = so("type", "string", "description", "Only the last four characters are shown.")
		case ok:
			s = slices.Clone(s)
		case len(f.Columns) > 0:
			s = so("type", "array", "items", w.data(f.Columns, nil))
		case f.Type == "file":
			s = so("type", "array", "items", fileRefSchema)
		case f.Type == "list" || f.Type == "table" || f.Type == "multiselect":
			s = so("type", "array", "items", so())
		default:
			s = so("type", "string")
		}
		var about []string
		if f.Unit != "" {
			about = append(about, "Unit: "+f.Unit)
		}
		if len(f.Options) > 0 && len(f.Options) <= specMostChoices {
			about = append(about, "Choices: "+choiceWords(f.Options))
		}
		if f.Calc != "" {
			about = append(about, "Worked out by the server")
		}
		if d := sentences(append(about, strOf(s.get("description")))...); d != "" {
			s.set("description", d)
		}
		props.set(f.Key, append(so("title", firstNonEmpty(f.Label, f.Key)), s...))
	}
	return so("type", "object", "properties", props)
}

// ---- an example that fits a schema

var specSamples = []string{"text", "name@example.com", "0812345678", "1234567890123", "10200", "1", "A", "AB-123", "12345678", "https://example.com"}

// plainAnswer: a question that is always asked and needs nothing made before.
func plainAnswer(s any) bool {
	o, _ := s.(specObj)
	return o.get("x-asked") == nil && o.get("x-kind") != "file" && o.get("x-kind") != "case" && o.get("x-kind") != "user"
}

// SpecSample is a value that fits a schema made here; ok is false when none
// can be thought of.
func SpecSample(s any) (v any, ok bool) {
	o, _ := s.(specObj)
	if e, _ := o.get("examples").([]any); len(e) > 0 {
		return e[0], true
	}
	if e, _ := o.get("enum").([]any); len(e) > 0 {
		return e[0], true
	}
	switch o.get("type") {
	case "boolean":
		return true, true
	case "number", "integer":
		n := 1.0
		if x, ok := o.get("minimum").(float64); ok {
			n = math.Max(n, x)
		}
		if x, ok := o.get("maximum").(float64); ok {
			n = math.Min(n, x)
		}
		return n, true
	case "array":
		least, _ := o.get("minItems").(int)
		out := []any{}
		x, ok := SpecSample(o.get("items"))
		if !ok {
			return out, least == 0
		}
		for range max(least, 1) {
			out = append(out, x)
		}
		return out, true
	case "object":
		out := specObj{}
		need, _ := o.get("required").([]string)
		props, _ := o.get("properties").(specObj)
		for _, p := range props {
			x, ok := SpecSample(p.v)
			if must := contains(need, p.k); !ok && must {
				return out, false
			} else if ok && (must || len(need) == 0 && plainAnswer(p.v)) {
				out = append(out, specKV{p.k, x})
			}
		}
		return out, true
	case "string":
		if o.get("format") == "date" {
			return "2027-01-15", true
		}
		least, _ := o.get("minLength").(int)
		most, capped := o.get("maxLength").(int)
		re, _ := regexp.Compile(strOf(o.get("pattern")))
		for _, x := range specSamples {
			for len(x) < least && o.get("pattern") == nil {
				x += " " + x
			}
			if capped && len(x) > most && o.get("pattern") == nil && most > 0 {
				x = x[:most]
			}
			if len(x) >= least && (!capped || len(x) <= most) && (re == nil || re.MatchString(x)) {
				return x, true
			}
		}
	}
	if o.get("$ref") == "#/components/schemas/FileRef" {
		return specFileRef, true
	}
	return nil, false
}

// sample is an answer to a whole step that fits, with what the chosen answers
// ask for beside.
func (w *specWriter) sample(st SpecStep, body specObj) (any, bool) {
	v, ok := SpecSample(body)
	out, _ := v.(specObj)
	if !ok || out == nil {
		return v, ok
	}
	props, _ := body.get("properties").(specObj)
	for changed, round := true, 0; changed && round < 9; round++ {
		changed = false
		b, _ := json.Marshal(out)
		var now map[string]any
		if json.Unmarshal(b, &now) != nil {
			return out, true
		}
		for _, fd := range st.Fields {
			k := strOf(fd["key"])
			s, _ := props.get(k).(specObj)
			if out.get(k) != nil || s.get("x-required") == nil || !visibleNow(fd, now) {
				continue
			}
			if e := st.Skips[strOf(fd["page"])]; e != "" {
				if off, err := engine.EvalBool(e, now); err == nil && off {
					continue
				}
			}
			x, ok := SpecSample(s)
			if !ok {
				return out, false
			}
			out.set(k, x)
			changed = true
		}
	}
	return out, true
}
