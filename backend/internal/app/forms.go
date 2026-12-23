package app

import (
	"context"
	"encoding/base64"
	"fmt"
	"regexp"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/engine"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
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
// values "copy" brings along), display.
var fieldTypes = map[string]bool{"text": true, "textarea": true, "number": true, "money": true, "date": true,
	"select": true, "multiselect": true, "checkbox": true, "radio": true, "file": true, "table": true,
	"user": true, "org": true, "display": true, "section": true, "consent": true, "case": true}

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

func CheckFormSchema(f *store.Form) error { return checkFields(fields(f), 0) }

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
		if !fieldTypes[t] {
			return invalid("field %s: unknown type %q", k, t)
		}
		if t == "consent" {
			if p, _ := fd["purpose"].(string); p == "" || depth > 0 {
				return invalid("field %s: a question for consent needs a purpose of the register, and stands outside tables", k)
			}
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
		}
	}
	return nil
}

// ValidateForm checks submitted data against required / type rules.
func ValidateForm(f *store.Form, data map[string]any) error { return validateForm(f, data, nil) }

// validateForm checks the answers; conditions may also ask for what the case holds.
func validateForm(f *store.Form, data, held map[string]any) error {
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
		if !visibleNow(fd, all) {
			continue
		}
		if req, _ := fd["required"].(bool); req && t != "display" {
			if !present || emptyValue(v) {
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
				if re, err := regexp.Compile("^(?:" + pat + ")$"); err == nil && !re.MatchString(sv) {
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
				errs = append(errs, label+": "+e)
			}
		case "select", "radio":
			if !allowedOption(fd, v) {
				errs = append(errs, label+": not an allowed option")
			}
		case "table":
			errs = append(errs, checkTable(fd, label, v, 0)...)
		}
	}
	if len(errs) > 0 {
		return invalid("%s", strings.Join(errs, "; "))
	}
	return nil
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

func evalVisible(cond string, data map[string]any) (bool, error) {
	return engine.EvalBool(cond, data)
}

func (s *Service) PutForm(ctx context.Context, by Actor, f store.Form) (*store.Form, error) {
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
	old, err := s.S.GetForm(ctx, f.Key)
	if err == nil {
		f.ID, f.Version = old.ID, old.Version+1
	} else {
		f.ID, f.Version = id.New(), 1
	}
	f.UpdatedAt = s.Now()
	return &f, s.record(ctx, by, "form.save", "form", f.Key, map[string]any{"version": f.Version}, func(ctx context.Context) error { return s.S.PutForm(ctx, &f) })
}

// Screen layout (stored in Screen.Layout):
//
//	{ "rows": [ { "cols": [ { "width":8, "widget":"form" },
//	                         { "width":4, "widget":"caseInfo" } ] },
//	            { "cols": [ { "width":12, "widget":"history" } ] } ] }
//
// Widgets of a work page: form, caseInfo, history, attachments, relatedCases,
// subCases, flow; of other pages: worklist, myCases, newCase, kpi, news,
// dashboard(ref), image(image, text), links(items), faq(items),
// contact(items), heading(text); of both: markdown(text), iframe(url).
// comments and chart are of old layouts and show nothing useful any more.
var widgets = map[string]bool{"form": true, "caseInfo": true, "history": true, "attachments": true,
	"relatedCases": true, "subCases": true, "comments": true, "iframe": true, "markdown": true,
	"kpi": true, "worklist": true, "chart": true, "flow": true, "myCases": true, "newCase": true,
	"news": true, "dashboard": true, "image": true, "links": true, "faq": true, "contact": true, "heading": true}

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
	var pictures []store.FileRef
	rows, _ := sc.Layout["rows"].([]any)
	for _, r := range rows {
		rm, _ := r.(map[string]any)
		cols, _ := rm["cols"].([]any)
		for _, c := range cols {
			cm, _ := c.(map[string]any)
			if w, _ := cm["widget"].(string); !widgets[w] {
				return nil, invalid("unknown widget %q", w)
			}
			links := []any{cm["url"]}
			items, _ := cm["items"].([]any)
			for _, it := range items {
				if m, ok := it.(map[string]any); ok {
					links = append(links, m["url"])
				}
			}
			for _, l := range links {
				if l, _ := l.(string); !safeLink(l) {
					return nil, invalid("the address %q must start with https:// or /", l)
				}
			}
			if m, ok := cm["image"].(map[string]any); ok {
				r := store.FileRef{}
				if b64, ok := m["data"].(string); ok { // from a pack: the picture itself
					name, _ := m["name"].(string)
					data, err := base64.StdEncoding.DecodeString(b64)
					if err != nil {
						return nil, invalid("the picture %q cannot be read", name)
					}
					f, err := s.UploadFile(ctx, by, "", name, data)
					if err != nil {
						return nil, err
					}
					m = map[string]any{"id": f.ID, "name": f.Name, "size": f.Size}
					cm["image"] = m
				}
				r.ID, _ = m["id"].(string)
				r.Name, _ = m["name"].(string)
				pictures = append(pictures, r)
			}
		}
	}
	old, err := s.S.GetScreen(ctx, sc.Key)
	if err == nil {
		sc.ID = old.ID
	} else {
		sc.ID = id.New()
	}
	sc.UpdatedAt = s.Now()
	return &sc, s.record(ctx, by, "screen.save", "screen", sc.Key, nil, func(ctx context.Context) error {
		if err := s.ownFiles(ctx, by, "page:"+sc.Key, pictures); err != nil {
			return err
		}
		return s.S.PutScreen(ctx, &sc)
	})
}
