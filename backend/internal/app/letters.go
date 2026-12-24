package app

// Letters: documents written from a template of the case type with the data
// of a case put in. An issued letter does not change any more when the case
// does. Each carries a code that anybody can check on the public page, which
// tells the number, the date, whether it still counts and the values the
// template names for it, so that a changed copy is found out.

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/report"
)

// Issued is a letter as it was issued.
type Issued struct {
	ID     string                 `json:"id"`
	Case   string                 `json:"case"`
	Key    string                 `json:"key"`
	No     string                 `json:"no"`
	Name   string                 `json:"name"`
	Body   string                 `json:"body"`
	Values map[string]string      `json:"values"`
	Tables map[string]LetterTable `json:"tables,omitempty"`
	Shows  []LetterValue          `json:"shows,omitempty"`  // what the check of the code tells
	Uses   []string               `json:"uses,omitempty"`   // fields of the case in it
	Office string                 `json:"office,omitempty"` // the heading: the organisation, and the app it comes from
	App    string                 `json:"app,omitempty"`
	Public bool                   `json:"public,omitempty"`
	Auto   bool                   `json:"auto,omitempty"`   // went out when a step ended
	Step   string                 `json:"step,omitempty"`   // that step
	Reason string                 `json:"reason,omitempty"` // why it was issued once more
	Test   bool                   `json:"test,omitempty"`
	Code   string                 `json:"code,omitempty"`
	By     string                 `json:"by"`
	ByName string                 `json:"byName,omitempty"`
	At     time.Time              `json:"at"`
	Ended  *time.Time             `json:"ended,omitempty"`
	Why    string                 `json:"why,omitempty"`
	MayEnd bool                   `json:"mayEnd,omitempty"` // whoever asked may withdraw it; not stored
	Check  string                 `json:"check,omitempty"`  // address of the page that checks the code; not stored
}

// checkedAt says where a letter can be checked: at the domain of the site of
// its app, if there is one. Empty: the address is not set up here.
func (s *Service) checkedAt(ctx context.Context, app string, l *Issued) *Issued {
	if u := s.siteURL(ctx, app, "/verify"); l.Code != "" && strings.HasPrefix(u, "http") {
		l.Check = u
	}
	return l
}

// line is a letter without what stands in it.
func (l *Issued) line() *Issued {
	return &Issued{ID: l.ID, Case: l.Case, Key: l.Key, No: l.No, Name: l.Name, Public: l.Public, Auto: l.Auto, Reason: l.Reason, By: l.By, ByName: l.ByName, At: l.At, Ended: l.Ended, Why: l.Why}
}

type LetterTable struct {
	Head  []string   `json:"head"`
	Num   []bool     `json:"num"`
	Rows  [][]string `json:"rows"`
	Keys  []string   `json:"keys,omitempty"`  // the question of each column
	Units []string   `json:"units,omitempty"` // of each column; in the table it stands in the heading
	Sum   bool       `json:"sum,omitempty"`   // the last row adds up the others
}

type LetterValue struct {
	Key   string `json:"key,omitempty"`
	Label string `json:"label"`
	Value string `json:"value"`
}

// LetterOffer is a template that can be issued now.
type LetterOffer struct {
	Key     string   `json:"key"`
	Name    string   `json:"name"`
	Missing []string `json:"missing,omitempty"` // labels of what is not filled in yet
	Again   bool     `json:"again,omitempty"`   // one that counts was issued already: say why there is another
}

type CaseLetters struct {
	Issued []*Issued     `json:"issued"`
	Offer  []LetterOffer `json:"offer"`
	Sealed bool          `json:"sealed,omitempty"` // the person may not open or print them
}

var letterSlot = regexp.MustCompile(`\{\{\s*([\w.-]+)\s*\}\}`)

// letterOwn are the slots every template may use besides the case data.
var letterOwn = []string{"case.number", "case.title", "case.created", "letter.no", "letter.date", "letter.by", "org.name"}

const maxLetters = 200 // per case

func letterKeys(body string) []string {
	var out []string
	for _, m := range letterSlot.FindAllStringSubmatch(body, -1) {
		if !contains(out, m[1]) {
			out = append(out, m[1])
		}
	}
	return out
}

func validLetters(m *CaseModel, stages map[string]bool, p *bpmn.Process) error {
	fields, seen := map[string]store.DataField{}, map[string]bool{}
	for _, f := range m.Data {
		fields[f.Key] = f
	}
	for i, l := range m.Letters {
		if !keyPattern.MatchString(l.Key) {
			return invalid("letter #%d: key %q must be lowercase", i+1, l.Key)
		}
		if seen[l.Key] {
			return invalid("letter %q is duplicated", l.Key)
		}
		seen[l.Key] = true
		if strings.TrimSpace(l.Name) == "" {
			return invalid("letter %s needs a name", l.Key)
		}
		if len(l.Body) > 100_000 {
			return invalid("letter %s is too long", l.Key)
		}
		for _, x := range l.Stages {
			if !stages[x] {
				return invalid("letter %s: unknown stage %q", l.Key, x)
			}
		}
		if err := validAuto(l, p); err != nil {
			return err
		}
		if len(m.Data) == 0 {
			continue // the fields are those of the forms: told when it is issued
		}
		for _, k := range append(letterKeys(l.Body), l.Shows...) {
			f, ok := fields[k]
			if !ok && !contains(letterOwn, k) {
				return invalid("letter %s: the case has no field %q", l.Key, k)
			}
			if f.Type == "file" {
				return invalid("letter %s: %s is a file and cannot stand in a text", l.Key, f.Label)
			}
		}
	}
	return nil
}

func letterID(caseID, lid string) string { return caseID + "/" + lid }

// letterCase is a case the caller may see, with the templates of its version.
func (s *Service) letterCase(ctx context.Context, by Actor, caseID string) (*store.Case, *store.Version, CaseAccess, error) {
	c, err := s.S.GetCase(ctx, caseID)
	if err != nil {
		return nil, nil, CaseAccess{}, err
	}
	acc := s.Access(ctx, by, c)
	if !acc.Can("view") {
		return nil, nil, acc, ErrForbidden
	}
	v, err := s.S.GetVersion(ctx, c.VersionID)
	return c, v, acc, err
}

func (s *Service) mayIssue(ctx context.Context, by Actor, acc CaseAccess, c *store.Case, l store.Letter) bool {
	if !acc.Can("work") || c.Erased != nil || c.Status == "cancelled" || (len(l.Stages) > 0 && !contains(l.Stages, c.Stage)) {
		return false
	}
	if len(l.Roles) == 0 {
		return s.handles(ctx, by, acc, c)
	}
	return superuser(by) || intersects(l.Roles, s.inApp(ctx, by, c.App).Roles)
}

// handles: the person deals with the case as staff. Who asked for something
// does not write their own letter about it, unless the letter names a role for
// that.
func (s *Service) handles(ctx context.Context, by Actor, acc CaseAccess, c *store.Case) bool {
	if c.Test {
		return true
	}
	if by.ID == "" || by.External() || strings.HasPrefix(by.ID, webPrefix) || by.ID == c.OpenedBy() || by.ID == requesterOf(c) {
		return false
	}
	if acc.Can("manage") {
		return true
	}
	ws, err := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID})
	ws = steps(ws) // an answer to an added task gives no right to a letter
	return err == nil && (slices.ContainsFunc(ws, func(w *store.Work) bool { return w.CompletedBy == by.ID }) || len(s.WorkableBy(ctx, by, ws)) > 0)
}

// counting is the letter of a template that still counts, if there is one.
func counting(all []*Issued, key string) *Issued {
	for _, x := range all {
		if x.Key == key && x.Ended == nil {
			return x
		}
	}
	return nil
}

// LetterAgain: the letter was issued already, and somebody has to say that
// they want another one, and why.
type LetterAgain struct{ No string }

func (e *LetterAgain) Error() string {
	return "this letter was issued already; say why there is another one"
}
func (e *LetterAgain) Is(err error) bool { return err == ErrConflict }

// Reissue is the answer to it.
type Reissue struct {
	Again  bool   `json:"again"`
	Reason string `json:"reason"`
}

// Letters are those issued in a case and those that can be issued now.
func (s *Service) Letters(ctx context.Context, by Actor, caseID string) (*CaseLetters, error) {
	c, v, acc, err := s.letterCase(ctx, by, caseID)
	if err != nil {
		return nil, err
	}
	out := &CaseLetters{Issued: []*Issued{}, Offer: []LetterOffer{}, Sealed: !acc.May(RightPrint)}
	all, err := docs[Issued](ctx, s, "letter", c.ID+"/")
	if err != nil {
		return nil, err
	}
	for _, l := range all { // the text is read by opening it
		x := l.line()
		x.MayEnd = l.Ended == nil && mayEnd(by, acc, l)
		out.Issued = append(out.Issued, x)
	}
	slices.SortFunc(out.Issued, func(a, b *Issued) int { return b.At.Compare(a.At) })
	if v.Model == nil {
		return out, nil
	}
	for _, l := range v.Model.Letters {
		if s.mayIssue(ctx, by, acc, c, l) {
			_, missing := s.fillLetter(ctx, c, v, l, "", s.Now(), "")
			out.Offer = append(out.Offer, LetterOffer{Key: l.Key, Name: l.Name, Missing: missing, Again: counting(all, l.Key) != nil})
		}
	}
	return out, nil
}

// fillLetter puts the data of the case into a template.
func (s *Service) fillLetter(ctx context.Context, c *store.Case, v *store.Version, l store.Letter, no string, now time.Time, byName string) (*Issued, []string) {
	x := &Issued{ID: id.New(), Case: c.ID, Key: l.Key, No: no, Name: l.Name, Body: l.Body, Public: l.Public, Test: c.Test, At: now,
		Office: s.officeName(ctx), App: s.appName(ctx, c.App),
		Values: map[string]string{}, Tables: map[string]LetterTable{}}
	fields := map[string]store.DataField{}
	defs := s.ShownFields(ctx, v, nil)
	for _, f := range defs {
		fields[f.Key] = f
	}
	if c.Instance != nil {
		for _, f := range s.NamedFields(ctx, c, c.Instance.Vars, defs) {
			fields[f.Key] = f
		}
	}
	loc := s.localZone(ctx)
	own := map[string]string{"case.number": c.Number, "case.title": c.Title, "case.created": thaiDate(c.CreatedAt.In(loc)), "letter.no": no,
		"letter.date": thaiDate(now.In(loc)), "letter.by": byName, "org.name": firstNonEmpty(x.Office, x.App)}
	vars := map[string]any{}
	if c.Instance != nil {
		var hidden FieldView
		secret := s.openVotes(ctx, c, &hidden) // the result of a vote that is still open
		for k, val := range c.Instance.Vars {
			if !contains(secret, k) {
				vars[k] = val
			}
		}
	}
	var missing []string
	need := func(k string) (string, bool) {
		if val, ok := own[k]; ok {
			return val, true
		}
		f, ok := fields[k]
		if !contains(x.Uses, k) {
			x.Uses = append(x.Uses, k)
		}
		label := firstNonEmpty(f.Label, k)
		if !ok || emptyValue(vars[k]) || f.Type == "file" {
			if !contains(missing, label) {
				missing = append(missing, label)
			}
			return "", false
		}
		text := s.letterText(ctx, f, vars[k], loc)
		if strings.TrimSpace(text) == "" { // rows of a table nobody described
			if !contains(missing, label) {
				missing = append(missing, label)
			}
			return "", false
		}
		if (f.Type == "list" || f.Type == "table") && len(f.Columns) > 0 {
			x.Tables[k] = s.letterTable(ctx, f, vars[k], loc)
			text = x.Tables[k].text() // always made of the table, so that a column can go out of both
		}
		return text, true
	}
	for _, k := range letterKeys(l.Body) {
		if val, ok := need(k); ok {
			x.Values[k] = val
		}
	}
	for _, k := range l.Shows {
		if val, ok := need(k); ok {
			x.Shows = append(x.Shows, LetterValue{Key: k, Label: letterLabel(fields, k), Value: val})
		}
	}
	return x, missing
}

func letterLabel(fields map[string]store.DataField, k string) string {
	if f, ok := fields[k]; ok {
		return firstNonEmpty(f.Label, k)
	}
	return k
}

var thaiMonths = [...]string{"มกราคม", "กุมภาพันธ์", "มีนาคม", "เมษายน", "พฤษภาคม", "มิถุนายน", "กรกฎาคม", "สิงหาคม", "กันยายน", "ตุลาคม", "พฤศจิกายน", "ธันวาคม"}

func thaiDate(t time.Time) string {
	return fmt.Sprintf("%d %s %d", t.Day(), thaiMonths[t.Month()-1], t.Year()+543)
}

// localZone is where the office is.
func (s *Service) localZone(ctx context.Context) *time.Location {
	if l := s.calendar(ctx).loc; l != time.Local {
		return l
	}
	return time.FixedZone("+07", 7*3600)
}

// withCommas writes a number with commas; dec < 0 keeps the decimals it has.
func withCommas(v float64, dec int) string { return report.Commas(v, dec) }

// letterText is a value as people write it in a letter.
func (s *Service) letterText(ctx context.Context, f store.DataField, v any, loc *time.Location) string {
	if f.Type == "money" {
		v = asAmount(v)
	}
	switch f.Type {
	case "number", "money":
		if n, ok := toFloat(v); ok {
			if f.Unit != "" {
				return numberText(f, n) + " " + f.Unit
			}
			return numberText(f, n)
		}
	case "date":
		t := fmt.Sprint(v)
		if d, err := time.Parse("2006-01-02", t); err == nil {
			return thaiDate(d)
		} else if d, err := time.Parse(time.RFC3339, t); err == nil {
			return thaiDate(d.In(loc))
		}
	case "user":
		return s.nameOf(ctx, fmt.Sprint(v))
	case "org":
		if all, err := s.S.ListOrgs(ctx); err == nil {
			for _, o := range all {
				if strings.EqualFold(o.Code, fmt.Sprint(v)) {
					return firstNonEmpty(o.Name, o.Code)
				}
			}
		}
	}
	for _, o := range f.Options {
		if o.Value == fmt.Sprint(v) {
			return firstNonEmpty(o.Label, o.Value)
		}
	}
	switch x := v.(type) {
	case bool:
		return map[bool]string{true: "ใช่", false: "ไม่ใช่"}[x]
	case float64:
		return withCommas(x, -1)
	case []any:
		var out []string
		sep := ", "
		one := f
		if one.Type == "list" || one.Type == "table" {
			one.Type = ""
		}
		for _, y := range x {
			if m, ok := y.(map[string]any); ok && len(f.Columns) > 0 {
				var cells []string
				for _, c := range f.Columns {
					if !emptyValue(m[c.Key]) {
						cells = append(cells, s.letterText(ctx, c, m[c.Key], loc))
					}
				}
				out, sep = append(out, strings.Join(cells, " · ")), "\n"
				continue
			}
			out = append(out, s.letterText(ctx, one, y, loc))
		}
		return strings.Join(out, sep)
	case map[string]any:
		return firstNonEmpty(strOf(x["label"]), strOf(x["name"]), strOf(x["number"]), strOf(x["title"]))
	}
	return fmt.Sprint(v)
}

func strOf(v any) string { t, _ := v.(string); return t }

func (s *Service) letterTable(ctx context.Context, f store.DataField, v any, loc *time.Location) LetterTable {
	t := LetterTable{Head: []string{}, Rows: [][]string{}}
	rows, _ := v.([]any)
	sums, some, any1 := make([]float64, len(f.Columns)), make([]bool, len(f.Columns)), false
	f.Columns = slices.Clone(f.Columns)
	t.Keys, t.Units = columnKeys(f.Columns)
	for i, c := range f.Columns {
		f.Columns[i].Unit = "" // stands once, in the heading
		t.Head, t.Num = append(t.Head, labelUnit(c)), append(t.Num, c.Type == "number" || c.Type == "money")
		any1 = any1 || c.Total
	}
	for _, r := range rows {
		m, _ := r.(map[string]any)
		cells := make([]string, len(f.Columns))
		for i, c := range f.Columns {
			if emptyValue(m[c.Key]) {
				continue
			}
			cells[i] = s.letterText(ctx, c, m[c.Key], loc)
			v := m[c.Key]
			if c.Type == "money" {
				v = asAmount(v)
			}
			if n, ok := toFloat(v); ok && c.Total {
				sums[i], some[i] = sums[i]+n, true
			}
		}
		t.Rows = append(t.Rows, cells)
	}
	if any1 && len(rows) > 0 {
		cells := make([]string, len(f.Columns))
		for i, c := range f.Columns {
			if some[i] { // no answer at all, such as one taken back, is not nought
				cells[i] = s.letterText(ctx, c, sums[i], loc)
			} else if i == 0 && !c.Total {
				cells[i] = sumWord
			}
		}
		t.Rows, t.Sum = append(t.Rows, cells), true
	}
	return t
}

// letterSeen refuses who may not see a field that stands in the letter, and
// writes down the look at fields whose viewing is logged.
func (s *Service) letterSeen(ctx context.Context, by Actor, c *store.Case, uses []string) error {
	vars := map[string]any{}
	for _, k := range uses {
		if c.Instance != nil && c.Instance.Vars[k] != nil {
			vars[k] = c.Instance.Vars[k]
		}
	}
	_, fv := s.RedactVars(ctx, by, c, vars, "")
	for _, k := range uses {
		if fv.Hidden[k] || fv.Masked[k] {
			return fmt.Errorf("%w: the letter holds something you may not see", ErrForbidden)
		}
	}
	return nil
}

func letterCode() (string, error) {
	b := make([]byte, 15)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b), nil
}

// IssueLetter writes a letter from a template. Everything it names must be
// filled in.
func (s *Service) IssueLetter(ctx context.Context, by Actor, caseID, key string, again ...Reissue) (*Issued, error) {
	var out *Issued
	err := s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "letter "+caseID); err != nil {
			return err
		}
		c, v, acc, err := s.letterCase(ctx, by, caseID)
		if err != nil {
			return err
		}
		var l *store.Letter
		if v.Model != nil {
			for i := range v.Model.Letters {
				if v.Model.Letters[i].Key == key {
					l = &v.Model.Letters[i]
				}
			}
		}
		if l == nil {
			return store.ErrNotFound
		}
		if !s.mayIssue(ctx, by, acc, c, *l) {
			return ErrForbidden
		}
		old, err := docs[Issued](ctx, s, "letter", c.ID+"/")
		if err != nil {
			return err
		}
		var why string
		if x := counting(old, key); x != nil {
			if len(again) == 0 || !again[0].Again {
				return &LetterAgain{No: x.No}
			}
			if why = strings.TrimSpace(again[0].Reason); why == "" || len([]rune(why)) > 1000 {
				return invalid("say why there is another one")
			}
		}
		x, err := s.writeLetter(ctx, c, v, *l, old, by.ID)
		if err != nil {
			return err
		}
		if err := s.letterSeen(ctx, by, c, x.Uses); err != nil {
			return err
		}
		x.Reason = why
		if err := s.keepLetter(ctx, c, x); err != nil {
			return err
		}
		if out = s.checkedAt(ctx, c.App, x); !acc.May(RightPrint) { // it is issued, but not theirs to open
			out = x.line()
		}
		told := map[string]any{"no": x.No, "name": x.Name}
		if why != "" {
			told["reason"] = why
		}
		return s.auditCase(ctx, by, "letter.issue", c, told)
	})
	return out, err
}

// writeLetter fills in the next letter of a case, in the name of somebody.
func (s *Service) writeLetter(ctx context.Context, c *store.Case, v *store.Version, l store.Letter, old []*Issued, signer string) (*Issued, error) {
	if len(old) >= maxLetters {
		return nil, invalid("the case has %d letters already", len(old))
	}
	name := s.nameOf(ctx, signer)
	x, missing := s.fillLetter(ctx, c, v, l, fmt.Sprintf("%s/%d", c.Number, len(old)+1), s.Now(), name)
	if len(missing) > 0 {
		return nil, invalid("not filled in yet: %s", strings.Join(missing, ", "))
	}
	x.By, x.ByName = signer, name
	return x, nil
}

func (s *Service) keepLetter(ctx context.Context, c *store.Case, x *Issued) (err error) {
	if !c.Test { // a trial has no code anybody could trust
		if x.Code, err = letterCode(); err != nil {
			return err
		}
		if err := s.S.PutDoc(ctx, "lettercode", codeKey(x.Code), letterID(c.ID, x.ID)); err != nil {
			return err
		}
	}
	return s.S.PutDoc(ctx, "letter", letterID(c.ID, x.ID), x)
}

func (s *Service) letter(ctx context.Context, caseID, lid string) (*Issued, error) {
	var x Issued
	return &x, s.S.GetDoc(ctx, "letter", letterID(caseID, lid), &x)
}

// Letter opens an issued letter.
func (s *Service) Letter(ctx context.Context, by Actor, caseID, lid string) (*Issued, error) {
	c, _, acc, err := s.letterCase(ctx, by, caseID)
	if err == nil { // on the screen a letter is the sheet that is printed
		err = needRight(acc, RightPrint)
	}
	if err != nil {
		return nil, err
	}
	x, err := s.letter(ctx, caseID, lid)
	if err != nil {
		return nil, err
	}
	if err := s.letterSeen(ctx, by, c, x.Uses); err != nil {
		return nil, err
	}
	return s.checkedAt(ctx, c.App, x), s.auditCase(ctx, by, "letter.open", c, map[string]any{"no": x.No, "name": x.Name})
}

func mayEnd(by Actor, acc CaseAccess, x *Issued) bool {
	return acc.Can("manage") || (x.By == by.ID && acc.Can("work"))
}

// EndLetter says that a letter does not count any more. It stays, and the
// check of its code says so.
func (s *Service) EndLetter(ctx context.Context, by Actor, caseID, lid, why string) error {
	if why = strings.TrimSpace(why); why == "" {
		return invalid("say why")
	}
	return s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "letter "+caseID); err != nil {
			return err
		}
		c, _, acc, err := s.letterCase(ctx, by, caseID)
		if err != nil {
			return err
		}
		x, err := s.letter(ctx, caseID, lid)
		if err != nil {
			return err
		}
		if !mayEnd(by, acc, x) {
			return ErrForbidden
		}
		if x.Ended != nil {
			return invalid("it was withdrawn already")
		}
		now := s.Now()
		x.Ended, x.Why = &now, why
		if err := s.S.PutDoc(ctx, "letter", letterID(caseID, lid), x); err != nil {
			return err
		}
		return s.auditCase(ctx, by, "letter.end", c, map[string]any{"no": x.No, "name": x.Name, "reason": why})
	})
}

// eraseLetters removes what the letters of a case say. The number, the date
// and the code stay: a copy somebody holds can still be checked.
func (s *Service) eraseLetters(ctx context.Context, caseID string) error {
	all, err := docs[Issued](ctx, s, "letter", caseID+"/")
	if err != nil {
		return err
	}
	for _, x := range all {
		x.Body, x.Values, x.Tables, x.Shows, x.Why = "", map[string]string{}, nil, nil, ""
		if err := s.S.PutDoc(ctx, "letter", letterID(caseID, x.ID), x); err != nil {
			return err
		}
	}
	return nil
}

// letterAway is what a letter said before a consent was taken back.
type letterAway struct {
	Values map[string]string      `json:"values,omitempty"`
	Tables map[string]LetterTable `json:"tables,omitempty"`
	Shows  map[string]string      `json:"shows,omitempty"`
	// columns of the tables of rounds: table -> question
	Columns map[string]map[string]awayColumn `json:"columns,omitempty"`
}

func (a letterAway) with(b letterAway) letterAway {
	out := letterAway{map[string]string{}, map[string]LetterTable{}, map[string]string{}, map[string]map[string]awayColumn{}}
	for _, x := range []letterAway{a, b} {
		maps.Copy(out.Values, x.Values)
		maps.Copy(out.Tables, x.Tables)
		maps.Copy(out.Shows, x.Shows)
		for t, cols := range x.Columns {
			if out.Columns[t] == nil {
				out.Columns[t] = map[string]awayColumn{}
			}
			maps.Copy(out.Columns[t], cols)
		}
	}
	return out
}

const awayText = "(ไม่แสดง: เจ้าของข้อมูลถอนความยินยอม)"

// stripLetters takes fields out of the letters of a case: the paper is out of
// our hands, but nobody reads them here or over the code any more. It returns
// what was taken, by letter, and the numbers of all letters that changed.
func (s *Service) stripLetters(ctx context.Context, c *store.Case, keys []string) (map[string]letterAway, []string, error) {
	caseID := c.ID
	if err := s.S.Lock(ctx, "letter "+caseID); err != nil {
		return nil, nil, err
	}
	all, err := docs[Issued](ctx, s, "letter", caseID+"/")
	if err != nil {
		return nil, nil, err
	}
	out, nos := map[string]letterAway{}, []string{}
	for _, x := range all {
		a := letterAway{Values: map[string]string{}, Tables: map[string]LetterTable{}, Shows: map[string]string{}}
		var lost bool
		a.Columns, lost = s.stripRounds(ctx, c, x, keys)
		for _, k := range keys {
			if v, ok := x.Values[k]; ok && v != awayText {
				a.Values[k], x.Values[k] = v, awayText
			}
			if t, ok := x.Tables[k]; ok {
				a.Tables[k] = t
				delete(x.Tables, k)
			}
		}
		for i, v := range x.Shows {
			if contains(keys, v.Key) && v.Value != awayText {
				a.Shows[v.Key], x.Shows[i].Value = v.Value, awayText
			}
		}
		if len(a.Values)+len(a.Tables)+len(a.Shows)+len(a.Columns) > 0 {
			out[x.ID] = a
		} else if !lost {
			continue
		}
		nos = append(nos, x.No)
		if err := s.S.PutDoc(ctx, "letter", letterID(caseID, x.ID), x); err != nil {
			return nil, nil, err
		}
	}
	return out, nos, nil
}

// refillLetters puts back what stripLetters took, and gives the numbers of
// these letters. wait: columns whose table is away itself.
func (s *Service) refillLetters(ctx context.Context, caseID string, back map[string]letterAway) (nos []string, wait map[string]letterAway, err error) {
	if len(back) == 0 {
		return nil, nil, nil
	}
	if err := s.S.Lock(ctx, "letter "+caseID); err != nil {
		return nil, nil, err
	}
	wait = map[string]letterAway{}
	for lid, a := range back {
		x, err := s.letter(ctx, caseID, lid)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, nil, err
		}
		if left := x.refillRounds(a.Columns); len(left) > 0 {
			wait[lid] = letterAway{Columns: left}
			if len(left) == len(a.Columns) && len(a.Values)+len(a.Tables)+len(a.Shows) == 0 {
				continue
			}
		}
		nos = append(nos, x.No)
		for k, v := range a.Values {
			x.Values[k] = v
		}
		for k, t := range a.Tables {
			if x.Tables == nil {
				x.Tables = map[string]LetterTable{}
			}
			x.Tables[k] = t
		}
		for i, v := range x.Shows {
			if old, ok := a.Shows[v.Key]; ok {
				x.Shows[i].Value = old
			}
		}
		if err := s.S.PutDoc(ctx, "letter", letterID(caseID, lid), x); err != nil {
			return nil, nil, err
		}
	}
	slices.Sort(nos)
	return nos, wait, nil
}

// LetterCheck is what anybody with the code learns.
type LetterCheck struct {
	No     string        `json:"no"`
	Name   string        `json:"name"`
	Office string        `json:"office"`
	At     time.Time     `json:"at"`
	Ended  *time.Time    `json:"ended,omitempty"`
	Shows  []LetterValue `json:"shows"`
}

func (s *Service) CheckLetter(ctx context.Context, code string) (*LetterCheck, error) {
	var ref string
	if err := s.S.GetDoc(ctx, "lettercode", codeKey(code), &ref); errors.Is(err, store.ErrNotFound) {
		return nil, ErrCode
	} else if err != nil {
		return nil, err
	}
	var x Issued
	if err := s.S.GetDoc(ctx, "letter", ref, &x); err != nil {
		return nil, err
	}
	out := &LetterCheck{No: x.No, Name: x.Name, Office: firstNonEmpty(x.Office, s.officeName(ctx), x.App), At: x.At, Ended: x.Ended, Shows: x.Shows}
	if out.Shows == nil {
		out.Shows = []LetterValue{}
	}
	return out, nil
}

// webLetters are the letters meant for who sent the case in.
func (s *Service) webLetters(ctx context.Context, app, caseID string) ([]*Issued, error) {
	all, err := docs[Issued](ctx, s, "letter", caseID+"/")
	out := []*Issued{}
	for _, x := range all {
		if x.Public && x.Ended == nil {
			x.By, x.ByName, x.Uses = "", "", nil
			out = append(out, s.checkedAt(ctx, app, x))
		}
	}
	slices.SortFunc(out, func(a, b *Issued) int { return a.At.Compare(b.At) })
	return out, err
}
