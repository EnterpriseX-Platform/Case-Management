package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// ParseSearch reads a query: words are ANDed, "quoted phrases" stay whole,
// OR between terms makes alternatives, -term excludes.
func ParseSearch(q string) store.SearchQuery {
	var toks []string
	var neg []bool
	rs := []rune(q)
	for i := 0; i < len(rs); {
		if unicode.IsSpace(rs[i]) {
			i++
			continue
		}
		minus := false
		if rs[i] == '-' && i+1 < len(rs) && !unicode.IsSpace(rs[i+1]) {
			minus = true
			i++
		}
		var tok string
		if rs[i] == '"' {
			j := i + 1
			for j < len(rs) && rs[j] != '"' {
				j++
			}
			tok = strings.TrimSpace(string(rs[i+1 : j]))
			i = j + 1
		} else {
			j := i
			for j < len(rs) && !unicode.IsSpace(rs[j]) {
				j++
			}
			tok = string(rs[i:j])
			i = j
		}
		if tok != "" {
			toks, neg = append(toks, tok), append(neg, minus)
		}
	}
	var out store.SearchQuery
	var pos []string
	joinNext := false
	for i, t := range toks {
		if t == "OR" && !neg[i] {
			joinNext = len(out.Groups) > 0
			continue
		}
		if neg[i] {
			out.Not = append(out.Not, t)
			joinNext = false
			continue
		}
		pos = append(pos, t)
		if joinNext {
			g := &out.Groups[len(out.Groups)-1]
			*g = append(*g, t)
		} else {
			out.Groups = append(out.Groups, []string{t})
		}
		joinNext = false
	}
	out.Raw = strings.Join(pos, " ")
	return out
}

func (s *Service) searcher() (store.Searcher, error) {
	x, ok := s.S.(store.Searcher)
	if !ok {
		return nil, errors.New("search is not available")
	}
	return x, nil
}

func (s *Service) markStale(ctx context.Context, caseID string) {
	if x, err := s.searcher(); err == nil {
		_ = x.MarkSearchStale(ctx, caseID)
	}
}

// RefreshIndex (re)indexes cases changed since they were last indexed.
// Search calls it first, so the index follows the cases without hooks.
func (s *Service) RefreshIndex(ctx context.Context, limit int) (int, error) {
	x, err := s.searcher()
	if err != nil {
		return 0, err
	}
	ids, err := x.StaleSearch(ctx, limit)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, cid := range ids {
		c, err := s.S.GetCase(ctx, cid)
		if err != nil {
			continue
		}
		if fs, err := s.files(); err == nil {
			s.claimFiles(ctx, fs, c)
		}
		body := s.caseText(ctx, c, nil)
		if err := x.PutSearchDoc(ctx, &store.SearchDoc{CaseID: c.ID, ProcessKey: c.ProcessKey, Status: c.Status,
			CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt, Revision: c.Revision, Body: body}); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// skipAuditKeys are audit details that are not case content.
var skipAuditKeys = map[string]bool{"ip": true, "sha256": true, "file": true, "work": true, "token": true, "size": true,
	"node": true, "step": true, "to": true, "from": true, "stage": true, "version": true, "process": true, "role": true}

// caseText is the searchable text of a case. With a viewer, fields hidden
// from that person are left out.
func (s *Service) caseText(ctx context.Context, c *store.Case, by *Actor) string {
	var parts []string
	add := func(x string) {
		if x = strings.TrimSpace(x); x != "" {
			parts = append(parts, x)
		}
	}
	add(c.Number)
	add(c.Title)
	vars := map[string]any{}
	if c.Instance != nil && c.Instance.Vars != nil {
		vars = c.Instance.Vars
	}
	audit, _ := s.S.ListAudit(ctx, c.ID, 500)
	if by != nil {
		var fv FieldView
		vars, fv = s.RedactVars(ctx, *by, c, vars, "")
		audit = s.aboutKnown(ctx, *by, c, audit)
		audit = RedactAudit(audit, fv)
	}
	keys := make([]string, 0, len(vars))
	for k := range vars {
		if !systemVars[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		textOf(vars[k], add)
	}
	if c.Instance != nil { // people look for the name of a choice, the case holds its code
		fed := s.fedBy(ctx, c.VersionID)
		for _, path := range slices.Sorted(maps.Keys(fed)) {
			for _, o := range s.namesAt(ctx, c, vars, path, fed[path]) {
				add(o.Label)
			}
		}
	}
	for _, a := range audit {
		if strings.HasPrefix(a.Action, "extra.") {
			continue // what was asked and answered is closed there
		}
		for k, v := range a.Data {
			if !skipAuditKeys[k] && k != "name" {
				textOf(v, add)
			}
		}
	}
	if fs, err := s.files(); err == nil {
		files, _ := fs.ListFiles(ctx, c.ID)
		var hidden map[string]bool
		if by != nil {
			hidden = s.hiddenFiles(ctx, *by, c)
		}
		for _, f := range files {
			if !f.Deleted && (!hidden[f.ID] || f.UploadedBy == by.ID) {
				add(f.Name)
				if f.Class != "confidential" {
					add(f.Text)
				}
			}
		}
	}
	return strings.Join(dedupe(parts), "\n")
}

func textOf(v any, add func(string)) {
	switch x := v.(type) {
	case string:
		add(x)
	case []any:
		for _, e := range x {
			textOf(e, add)
		}
	case map[string]any:
		if n, ok := x["name"].(string); ok && x["id"] != nil && x["size"] != nil {
			add(n) // file reference
			return
		}
		for _, e := range x {
			textOf(e, add)
		}
	}
}

func dedupe(xs []string) []string {
	seen := map[string]bool{}
	out := xs[:0]
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

type SearchInput struct {
	Q, CaseType, Status string
	From, To            string // yyyy-mm-dd, To inclusive
	Limit               int
}

type SnippetPart struct {
	Text string `json:"text"`
	Hit  bool   `json:"hit,omitempty"`
}

type SearchResult struct {
	ID           string        `json:"id"`
	Number       string        `json:"number"`
	Title        string        `json:"title"`
	ProcessKey   string        `json:"processKey"`
	ProcessID    string        `json:"processId,omitempty"`
	CaseTypeName string        `json:"caseTypeName"`
	Status       string        `json:"status"`
	Stage        string        `json:"stage,omitempty"`
	CreatedAt    time.Time     `json:"createdAt"`
	UpdatedAt    time.Time     `json:"updatedAt"`
	Snippet      []SnippetPart `json:"snippet"`
}

// Search finds cases the caller may view. Matching runs on the index, then
// each hit is checked against the person's access and hidden fields.
func (s *Service) Search(ctx context.Context, by Actor, in SearchInput) ([]SearchResult, error) {
	x, err := s.searcher()
	if err != nil {
		return nil, err
	}
	q := ParseSearch(in.Q)
	if len(q.Groups) == 0 && len(q.Not) == 0 && in.CaseType == "" && in.Status == "" && in.From == "" && in.To == "" {
		return []SearchResult{}, nil
	}
	q.ProcessKey, q.Status = in.CaseType, in.Status
	if in.From != "" {
		t, err := time.ParseInLocation("2006-01-02", in.From, time.Local)
		if err != nil {
			return nil, fmt.Errorf("%w: from date", ErrInvalid)
		}
		q.From = &t
	}
	if in.To != "" {
		t, err := time.ParseInLocation("2006-01-02", in.To, time.Local)
		if err != nil {
			return nil, fmt.Errorf("%w: to date", ErrInvalid)
		}
		t = t.AddDate(0, 0, 1)
		q.To = &t
	}
	if _, err := s.RefreshIndex(ctx, 2000); err != nil {
		return nil, err
	}
	limit := in.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q.Limit = limit * 4
	docs, err := x.SearchCases(ctx, q)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	out := []SearchResult{}
	for _, d := range docs {
		if len(out) >= limit {
			break
		}
		c, err := s.S.GetCase(ctx, d.CaseID)
		if app := engine.AppOf(ctx); err != nil || (app != "" && c.App != app) || c.Test || !s.Access(ctx, by, c).Can("view") {
			continue
		}
		text := s.caseText(ctx, c, &by)
		if ok, _ := q.Match(text); !ok {
			continue // matched only in fields this person may not see
		}
		if _, ok := names[c.ProcessKey]; !ok {
			names[c.ProcessKey] = c.ProcessKey
			if p, err := s.S.GetProcess(ctx, c.ProcessKey); err == nil && p.Name != "" {
				names[c.ProcessKey] = p.Name
			}
		}
		out = append(out, SearchResult{ID: c.ID, Number: c.Number, Title: c.Title, ProcessKey: c.ProcessKey, ProcessID: s.ID(ctx, store.KindProcess, c.ProcessKey), CaseTypeName: names[c.ProcessKey],
			Status: c.Status, Stage: c.Stage, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt, Snippet: Snippet(text, q, 70)})
	}
	return out, nil
}

// Snippet cuts the text around the first match and marks every match in it.
func Snippet(text string, q store.SearchQuery, radius int) []SnippetPart {
	rs := []rune(strings.Join(strings.Fields(text), " "))
	low := []rune(strings.ToLower(string(rs)))
	if len(low) != len(rs) {
		low = rs // lower-casing changed the length: match as is
	}
	var terms [][]rune
	for _, g := range q.Groups {
		for _, t := range g {
			terms = append(terms, []rune(strings.ToLower(t)))
		}
	}
	hit := make([]bool, len(rs))
	first := -1
	for _, t := range terms {
		if len(t) == 0 {
			continue
		}
		for i := 0; i+len(t) <= len(low); i++ {
			if string(low[i:i+len(t)]) == string(t) {
				for j := i; j < i+len(t); j++ {
					hit[j] = true
				}
				if first < 0 || i < first {
					first = i
				}
			}
		}
	}
	if first < 0 {
		first = 0
	}
	from, to := max(0, first-radius), min(len(rs), first+radius*2)
	var out []SnippetPart
	if from > 0 {
		out = append(out, SnippetPart{Text: "..."})
	}
	for i := from; i < to; {
		j := i
		for j < to && hit[j] == hit[i] {
			j++
		}
		out = append(out, SnippetPart{Text: string(rs[i:j]), Hit: hit[i]})
		i = j
	}
	if to < len(rs) {
		out = append(out, SnippetPart{Text: "..."})
	}
	return out
}
