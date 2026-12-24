package app

import (
	"context"
	"encoding/base64"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// Low-code form schema (stored in Form.Schema):
//
//	{ "fields": [ { "key":"amount", "label":"Amount", "type":"number", "required":true,
//	                "min":0, "max":1e12, "options":[{"value":"a","label":"A"}],
//	                "visibleIf":"type == 'x'", "readOnly":false, "width":6 } ],
//	  "sections": [ { "title":"...", "fields":["amount", ...] } ] }
//
// Field types: text, textarea, number, money, date, select, multiselect,
// checkbox, radio, file, table (rows of sub-fields), user, org, consent (yes or
// no to a purpose of the register), case (one of another case type, whose
// values "copy" brings along), display, note (a text between the questions),
// score (questions whose answers give points).
var fieldTypes = map[string]bool{"text": true, "textarea": true, "number": true, "money": true, "date": true,
	"select": true, "multiselect": true, "checkbox": true, "radio": true, "file": true, "table": true,
	"user": true, "org": true, "display": true, "section": true, "consent": true, "case": true,
	"note": true, "score": true}

// shownOnly are the parts of a form that ask nothing: a heading, and a text with
// a picture or files between the questions.
func shownOnly(fd map[string]any) bool { return fd["type"] == "section" || fd["type"] == "note" }

var keyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func fields(f *store.Form) []map[string]any {
	raw, _ := f.Schema["fields"].([]any)
	var out []map[string]any
	for _, r := range raw {
		if m, ok := r.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func CheckFormSchema(f *store.Form) error {
	switch l := f.Schema["layout"]; l {
	case nil, "", "sections", "steps", "aside":
	default:
		return invalid("a form cannot be laid out as %v", l)
	}
	if err := checkFields(fields(f), 0); err != nil {
		return err
	}
	if err := checkCircle(fields(f)); err != nil {
		return err
	}
	return checkSigns(f)
}

func checkFields(fs []map[string]any, depth int) error {
	seen := map[string]bool{}
	for i, fd := range fs {
		k, _ := fd["key"].(string)
		t, _ := fd["type"].(string)
		if !keyRe.MatchString(k) {
			return invalid("field #%d: key %q must be an identifier", i+1, k)
		}
		if seen[k] {
			return invalid("field key %q is duplicated", k)
		}
		seen[k] = true
		if t == "score" {
			if err := checkScore(fd, depth); err != nil {
				return err
			}
			for _, x := range []string{k + scoreSum, k + scorePassed} {
				if seen[x] || slices.ContainsFunc(fs, func(o map[string]any) bool { return o["key"] == x }) {
					return invalid("field key %q is the result of %q: choose another", x, fmt.Sprint(fd["label"]))
				}
				seen[x] = true
			}
		}
		if !fieldTypes[t] {
			return invalid("field %s: unknown type %q", k, t)
		}
		if _, err := wholePattern(strOf(fd["pattern"])); err != nil {
			return invalid("%v: the format %q cannot be checked here; write it in another way", fd["label"], strOf(fd["pattern"]))
		}
		if err := checkDecimals(fd); err != nil {
			return invalid("field %s: %v", k, err)
		}
		if t == "note" {
			if err := checkNote(fd, depth); err != nil {
				return err
			}
		}
		if t == "file" {
			if err := checkFileField(fd); err != nil {
				return err
			}
		}
		if err := checkDateLimits(fd); err != nil {
			return err
		}
		if err := checkFirst(fd, depth); err != nil {
			return err
		}
		if t == "consent" {
			if p, _ := fd["purpose"].(string); p == "" || depth > 0 {
				return invalid("field %s: a question for consent needs a purpose of the register, and stands outside tables", k)
			}
		}
		if err := checkSimilar(fd, depth); err != nil {
			return err
		}
		if t == "case" {
			if p, _ := fd["process"].(string); p == "" || depth > 0 {
				return invalid("field %s: choose the case type to pick from; it stands outside tables", k)
			}
		}
		if t == "table" {
			if depth >= 2 {
				return invalid("field %s: a table inside a table inside a table is too deep", k)
			}
			if err := checkFields(subFields(fd, "columns"), depth+1); err != nil {
				return fmt.Errorf("%v: %w", fd["label"], err)
			}
			if err := checkRows(fd, depth); err != nil {
				return err
			}
		}
	}
	return nil
}

// ValidateForm checks submitted data against required / type rules.
func ValidateForm(f *store.Form, data map[string]any) error { return validateForm(f, data, nil, nil) }

// validateForm checks the answers; conditions may also ask for what the case holds.
// The fields in shown came from the case, not from the person who answers.
func validateForm(f *store.Form, data, held map[string]any, shown []string) error {
	all := layer(held, data)
	var errs []string
	// pages skipped by their condition are not filled in, so not checked
	skipped := skippedPages(f, all)
	for _, fd := range fields(f) {
		k, _ := fd["key"].(string)
		t, _ := fd["type"].(string)
		label := fmt.Sprint(fd["label"])
		v, present := data[k]
		if pg, _ := fd["page"].(string); pg != "" && skipped[pg] {
			continue
		}
		if shownOnly(fd) || !visibleNow(fd, all) || slices.Contains(shown, k) {
			continue
		}
		if req, _ := fd["required"].(bool); req && t != "display" {
			if !present || saysNothing(v) {
				if locked(fd, all) { // nobody can type anything there
					continue
				}
				errs = append(errs, label+": required")
				continue
			}
		}
		if !present || v == nil {
			continue
		}
		msg := func(def string) string {
			if m, _ := fd["message"].(string); m != "" {
				return label + ": " + m
			}
			return label + ": " + def
		}
		if sv, ok := v.(string); ok && (t == "text" || t == "textarea") {
			n := len([]rune(sv))
			if mn, ok := fd["minLen"].(float64); ok && sv != "" && n < int(mn) {
				errs = append(errs, msg(fmt.Sprintf("at least %d characters", int(mn))))
			}
			if mx, ok := fd["maxLen"].(float64); ok && n > int(mx) {
				errs = append(errs, msg(fmt.Sprintf("at most %d characters", int(mx))))
			}
			if pat, _ := fd["pattern"].(string); pat != "" && sv != "" {
				if re, err := wholePattern(pat); err == nil && !re.MatchString(sv) {
					errs = append(errs, msg("wrong format"))
				}
			}
		}
		switch t {
		case "consent": // yes and no are both an answer
			if _, ok := v.(bool); !ok {
				errs = append(errs, label+": must be yes or no")
			}
		case "number", "money":
			n, ok := v.(float64)
			if !ok {
				errs = append(errs, label+": must be a number")
				continue
			}
			if e := outsideLimits(fd, n); e != "" {
				if calc := strOf(fd["calc"]); strings.TrimSpace(calc) != "" {
					if asJSON(held[k]) == asJSON(v) { // it was so before, and nothing here has changed it
						continue
					}
					if of := calcParts(f, k, calc); of != "" {
						e += ", worked out from " + of
					}
				}
				errs = append(errs, label+": "+e)
			}
		case "select", "radio", "multiselect":
			if !allowedOption(fd, v) {
				errs = append(errs, label+": not an allowed option")
			}
		case "score":
			errs = append(errs, scoreErrors(fd, label, v)...)
		case "table":
			errs = append(errs, checkTable(fd, label, v, 0, shown != nil)...)
		}
	}
	if len(errs) > 0 {
		return invalid("%s", strings.Join(errs, "; "))
	}
	return nil
}

// calcParts are the labels of the questions a result is made of: whoever cannot
// type in the result has to know where to look.
func calcParts(f *store.Form, key, calc string) string {
	words := wordsRe.FindAllString(calc, -1)
	var out []string
	for _, fd := range fields(f) {
		if k := strOf(fd["key"]); k != key && contains(words, k) && !shownOnly(fd) {
			out = append(out, firstNonEmpty(strOf(fd["label"]), k))
		}
	}
	return strings.Join(out, ", ")
}

// outsideLimits says when a number is under the least or over the most allowed.
func outsideLimits(fd map[string]any, n float64) string {
	if mn, ok := fd["min"].(float64); ok && n < mn {
		return fmt.Sprintf("must be ≥ %v", mn)
	}
	if mx, ok := fd["max"].(float64); ok && n > mx {
		return fmt.Sprintf("must be ≤ %v", mx)
	}
	return ""
}

var pageLetter = regexp.MustCompile(`\\u([0-9A-Fa-f]{4})`)

// wholePattern reads the format of a text: all of it has to fit. The page has
// another way to write a letter by its number, \u0E01.
func wholePattern(p string) (*regexp.Regexp, error) {
	return regexp.Compile("^(?:" + pageLetter.ReplaceAllString(p, `\x{$1}`) + ")$")
}

func evalVisible(cond string, data map[string]any) (bool, error) {
	return engine.EvalBool(cond, data)
}

func (s *Service) PutForm(ctx context.Context, by Actor, f store.Form) (*store.Form, error) {
	return s.putForm(ctx, by, f, "")
}

// putForm saves a form and keeps it among its versions (worded.go).
func (s *Service) putForm(ctx context.Context, by Actor, f store.Form, note string) (*store.Form, error) {
	if !by.Has(RoleDesigner) {
		return nil, ErrForbidden
	}
	if f.Key == "" || f.Name == "" {
		return nil, invalid("key and name are required")
	}
	if strings.Contains(f.Key, revMark) {
		return nil, invalid("key %q must not contain %s", f.Key, revMark)
	}
	if f.Schema == nil {
		f.Schema = map[string]any{"fields": []any{}}
	}
	if err := CheckFormSchema(&f); err != nil {
		return nil, err
	}
	if err := s.checkSources(ctx, formFieldDefs(&f)); err != nil {
		return nil, err
	}
	files, err := s.formFiles(ctx, by, "form:"+f.Key, f.Schema)
	if err != nil {
		return nil, err
	}
	old, err := s.S.GetForm(ctx, f.Key)
	if err == nil {
		f.ID, f.Version = old.ID, old.Version+1
	} else {
		f.ID, f.Version = "", 1 // the store gives it one
		old = nil
	}
	if err := checkWords(&f, old); err != nil {
		return nil, err
	}
	f.UpdatedAt = s.Now()
	there := err == nil
	err = s.record(ctx, by, "form.save", "form", f.Key, map[string]any{"version": f.Version}, func(ctx context.Context) error {
		var was *store.Kept
		if there {
			was = keptForm(old, "", "")
		}
		if err := s.keep(ctx, was, keptForm(&f, by.ID, note)); err != nil {
			return err
		}
		if err := s.ownFiles(ctx, by, "form:"+f.Key, files); err != nil {
			return err
		}
		return s.S.PutForm(ctx, &f)
	})
	s.flushIDs(ctx, store.KindForm)
	return &f, err
}

// Screen layout (stored in Screen.Layout):
//
//	{ "rows": [ { "cols": [ { "width":8, "widget":"form" },
//	                         { "width":4, "widget":"caseInfo" } ] },
//	            { "cols": [ { "width":12, "widget":"history" } ] } ] }
//
// Widgets of a work page and of the page of a case: form, caseInfo, history(count),
// attachments(fields), relatedCases, subCases, flow, talk (the discussion), fields(fields, look),
// parts(step), amount(field, parts, top), series(groups, series: a chart of a table or of
// fields; checkCaseBlock); of other pages: worklist, myCases, newCase, kpi, news,
// dashboard(ref), documents(docs), activities(ref, count), image(image, text), links(items), faq(items),
// contact(items), heading(text), list(ref), tile(source, ref), banner(tone),
// button(url), steps(items), greeting(text), hero(buttons, search), services(items: which, with
// which icon), figures(items: which figure of which service), beside(image, text), logos(items),
// files(items with a file), codebox(text); of pages of an app only: records, record, action (data: records
// of other systems, linked.go); of both: markdown(text), iframe(url).
// A row of a page may say how it is drawn: ground, width, space, motif, image (checkSections).
// comments and chart are of old layouts and show nothing useful any more.
var widgets = map[string]bool{"form": true, "caseInfo": true, "history": true, "attachments": true,
	"relatedCases": true, "subCases": true, "comments": true, "talk": true, "iframe": true, "markdown": true,
	"kpi": true, "worklist": true, "chart": true, "flow": true, "myCases": true, "newCase": true,
	"news": true, "dashboard": true, "image": true, "links": true, "faq": true, "contact": true, "heading": true,
	"similar": true, "chain": true, "fields": true, "parts": true, "amount": true, "series": true, "list": true, "tile": true, "banner": true, "button": true, "steps": true, "greeting": true,
	"documents": true, "activities": true,
	"hero": true, "services": true, "figures": true, "beside": true, "logos": true, "files": true, "codebox": true,
	"records": true, "record": true, "action": true}

func (s *Service) PutScreen(ctx context.Context, by Actor, sc store.Screen) (*store.Screen, error) {
	if !by.Has(RoleDesigner) {
		return nil, ErrForbidden
	}
	if sc.Key == "" || sc.Name == "" {
		return nil, invalid("key and name are required")
	}
	if sc.Kind == "" {
		sc.Kind = "task"
	}
	if err := checkLayout(sc.Kind, sc.Layout); err != nil {
		return nil, err
	}
	var pictures []store.FileRef
	if err := eachPicture(sc.Layout, func(cm, m map[string]any, at string) error {
		r := store.FileRef{}
		if b64, ok := m["data"].(string); ok { // from a pack: the picture itself
			name, _ := m["name"].(string)
			data, err := base64.StdEncoding.DecodeString(b64)
			if err != nil {
				return invalid("the picture %q cannot be read", name)
			}
			f, err := s.UploadFile(ctx, by, "", name, data)
			if err != nil {
				return err
			}
			m = map[string]any{"id": f.ID, "name": f.Name, "size": f.Size}
			cm[at] = m
		}
		r.ID, _ = m["id"].(string)
		r.Name, _ = m["name"].(string)
		pictures = append(pictures, r)
		return nil
	}); err != nil {
		return nil, err
	}
	sc.UpdatedAt = s.Now()
	err := s.record(ctx, by, "screen.save", "screen", sc.Key, nil, func(ctx context.Context) error {
		if err := s.ownFiles(ctx, by, "page:"+sc.Key, pictures); err != nil {
			return err
		}
		return s.S.PutScreen(ctx, &sc) // the id is the store's, whatever came with the page
	})
	s.flushIDs(ctx, store.KindScreen)
	return &sc, err
}
