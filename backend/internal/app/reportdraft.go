package app

// Building reports written as documents. What the builder changes is a draft;
// people see what was published last, and every published version is kept to
// go back to. A report can be copied, stand in the menu of an app and travel
// in the pack of one.

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// reportOwn are the places every text of a report may have besides its figures.
var reportOwn = []string{"period", "year", "organisation", "status", "today", "by", "office"}

var valueID = regexp.MustCompile(`^v[a-z0-9]{1,20}$`)

func (s *Service) findReport(ctx context.Context, tid string) (*store.ReportTemplate, error) {
	ts, err := s.S.ListReportTemplates(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range ts {
		if t.ID == tid {
			return t, nil
		}
	}
	return nil, store.ErrNotFound
}

// readerCopy leaves out what only those who build the report may see.
func readerCopy(t *store.ReportTemplate, by Actor) *store.ReportTemplate {
	if t.Owner != by.ID && !by.Has(RoleAdmin) {
		t.Draft, t.Schedule = nil, nil // the addresses it goes to are no business of its readers
	}
	return t
}

func keptReport(t *store.ReportTemplate, note string) *store.Kept {
	c := *t
	c.Draft, c.UID = nil, ""
	raw, _ := json.Marshal(c)
	return &store.Kept{Kind: "report", Key: t.ID, Rev: t.Rev, Name: t.Name, By: firstNonEmpty(t.UpdatedBy, t.Owner), At: t.UpdatedAt, Note: note, Data: raw}
}

// content is what a draft may change; the rest belongs to the report itself.
func content(t *store.ReportTemplate) *store.ReportTemplate {
	return &store.ReportTemplate{Name: strings.TrimSpace(t.Name), Description: t.Description, Roles: t.Roles, Kind: documentKind, Blocks: t.Blocks, Values: t.Values, Ask: t.Ask,
		Head: t.Head, Lang: t.Lang, Wide: t.Wide, From: t.From, To: t.To, Schedule: t.Schedule}
}

// checkReportDraft refuses what could not be stored or shown at all.
func checkReportDraft(t *store.ReportTemplate) error {
	if strings.TrimSpace(t.Name) == "" {
		return invalid("give the report a name")
	}
	if len(t.Blocks) > reportBlocks {
		return invalid("a report has at most %d parts", reportBlocks)
	}
	if len(t.Values) > 100 {
		return invalid("a report has at most 100 figures in its texts")
	}
	size := 0
	for i := range t.Blocks {
		b := &t.Blocks[i]
		if b.ID == "" {
			b.ID = id.New()
		}
		if !contains([]string{"heading", "text", "data", "break", "sign"}, b.Type) {
			return invalid("unknown part %q", b.Type)
		}
		if (b.Type == "data") != (b.Data != nil) {
			return invalid("part %d has no data", i+1)
		}
		if b.Data != nil && !contains([]string{"figures", "chart", "pivot", "cases"}, b.Data.Type) {
			return invalid("unknown part %q", b.Data.Type)
		}
		size += len(b.Text)
	}
	if size > maxReportText {
		return invalid("the texts of the report are too long")
	}
	seen := map[string]bool{}
	for _, v := range t.Values {
		if !valueID.MatchString(v.ID) || seen[v.ID] {
			return invalid("%q cannot be the name of a figure", v.ID)
		}
		seen[v.ID] = true
	}
	asked := map[string]bool{}
	for _, a := range t.Ask {
		if !contains([]string{"year", "org", "status"}, a.Kind) || asked[a.Kind] {
			return invalid("unknown question %q", a.Kind)
		}
		asked[a.Kind] = true
	}
	if h := t.Head; h != nil && h.Picture != "" {
		if _, data, ok := mailLogo(h.Picture); !ok || len(data) > 500_000 {
			return invalid("the picture of the letterhead must be PNG or JPEG of at most 500 KB")
		}
	}
	return validReport(t.Schedule)
}

// reportPanels is a report as a dashboard, so that what is asked of the parts
// of one is asked of the other.
func reportPanels(t *store.ReportTemplate) *store.Dashboard {
	d := &store.Dashboard{Name: t.Name}
	for i, b := range t.Blocks {
		if b.Data != nil {
			w := *b.Data
			w.Title = firstNonEmpty(w.Title, fmt.Sprintf("part %d", i+1))
			d.Widgets = append(d.Widgets, w)
		}
	}
	if len(t.Values) > 0 {
		w := store.Widget{Type: "figures", Title: "figures in the texts"}
		for _, v := range t.Values {
			w.Measures = append(w.Measures, v.Measure)
		}
		d.Widgets = append(d.Widgets, w)
	}
	return d
}

// checkReportLive refuses to publish a report with parts that cannot be shown.
func (s *Service) checkReportLive(ctx context.Context, t, was *store.ReportTemplate) error {
	if len(t.Blocks) == 0 {
		return invalid("put something in the report first")
	}
	d := reportPanels(t)
	for i := range d.Widgets {
		if err := checkMeasures(&d.Widgets[i]); err != nil {
			return err
		}
	}
	var old *store.Dashboard
	if was != nil {
		old = reportPanels(was)
	}
	if err := s.checkRefs(ctx, d, old); err != nil {
		return err
	}
	for i, b := range t.Blocks {
		for _, k := range letterKeys(b.Text) {
			if !contains(reportOwn, k) && !ofCaseSlot(k) && !slices.ContainsFunc(t.Values, func(v store.ReportValue) bool { return v.ID == k }) {
				return invalid("part %d: there is no value {{%s}}", i+1, k)
			}
		}
	}
	return nil
}

// ReportDraft is the draft as the builder sends it; Rev is the one it was
// made from.
type ReportDraft struct {
	Rev     int                  `json:"rev"`
	Content store.ReportTemplate `json:"content"`
	Note    string               `json:"note,omitempty"`
}

// changeReport loads a document one may change, hands it to do and stores it.
func (s *Service) changeReport(ctx context.Context, by Actor, tid string, rev int, do func(ctx context.Context, x *store.ReportTemplate) (string, error)) (*store.ReportTemplate, error) {
	if err := s.ownReport(ctx, by, tid); err != nil {
		return nil, err
	}
	var out *store.ReportTemplate
	err := s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.LockDoc(ctx, "report_template", tid); err != nil {
			return err
		}
		x, err := s.findReport(ctx, tid)
		if err != nil {
			return err
		}
		if x.Kind != documentKind {
			return conflict("this report is a table of cases, not a document")
		}
		if rev != x.Rev {
			return s.staleErr(ctx, firstNonEmpty(x.UpdatedBy, x.Owner))
		}
		x.Rev++
		action, err := do(ctx, x)
		if err != nil {
			return err
		}
		x.UpdatedAt, x.UpdatedBy = s.Now(), by.ID
		if err := s.S.PutReportTemplate(ctx, x); err != nil {
			return err
		}
		out = x
		return s.audit(ctx, by, action, "report", tid, map[string]any{"name": x.Name, "live": x.Live})
	})
	return out, err
}

// SaveReportDraft keeps what the builder made, "" as a new report.
func (s *Service) SaveReportDraft(ctx context.Context, by Actor, tid string, in ReportDraft) (*store.ReportTemplate, error) {
	c := content(&in.Content)
	if err := checkReportDraft(c); err != nil {
		return nil, err
	}
	if tid != "" {
		return s.changeReport(ctx, by, tid, in.Rev, func(_ context.Context, x *store.ReportTemplate) (string, error) {
			x.Draft = c
			if x.Live == 0 {
				x.Name, x.Description = c.Name, c.Description // what the list shows until it is published
			}
			return "report.draft", nil
		})
	}
	if !s.MayBuildReports(ctx, by) {
		return nil, ErrForbidden
	}
	t := &store.ReportTemplate{ID: id.New(), Owner: by.ID, Name: c.Name, Description: c.Description, Kind: documentKind, Rev: 1, Draft: c, UpdatedAt: s.Now(), UpdatedBy: by.ID}
	defer s.flushIDs(ctx, store.KindReport)
	return t, s.record(ctx, by, "report.draft", "report", t.ID, map[string]any{"name": t.Name}, func(ctx context.Context) error { return s.S.PutReportTemplate(ctx, t) })
}

// PublishReport gives people the draft.
func (s *Service) PublishReport(ctx context.Context, by Actor, tid string, rev int, note string) (*store.ReportTemplate, error) {
	return s.changeReport(ctx, by, tid, rev, func(ctx context.Context, x *store.ReportTemplate) (string, error) {
		if x.Draft == nil {
			return "", conflict("there is no draft to publish")
		}
		if err := checkReportDraft(x.Draft); err != nil {
			return "", err
		}
		var was *store.ReportTemplate
		if x.Live > 0 {
			was = content(x)
		}
		if err := s.checkReportLive(ctx, x.Draft, was); err != nil {
			return "", err
		}
		s.takeDraft(ctx, x)
		x.UpdatedAt, x.UpdatedBy = s.Now(), by.ID
		return "report.publish", s.keep(ctx, nil, keptReport(x, strings.TrimSpace(note)))
	})
}

// takeDraft puts the draft in the place of what people see.
func (s *Service) takeDraft(ctx context.Context, x *store.ReportTemplate) {
	c, old := content(x.Draft), x.Schedule
	c.ID, c.Owner, c.Rev, c.Live = x.ID, x.Owner, x.Rev, x.Live+1
	if c.Schedule != nil {
		c.Schedule.LastSent, c.Schedule.App = nil, engine.AppOf(ctx)
		if old != nil {
			c.Schedule.LastSent, c.Schedule.App = old.LastSent, firstNonEmpty(old.App, c.Schedule.App)
		}
	}
	*x = *c
}

// DropReportDraft goes back to what people see.
func (s *Service) DropReportDraft(ctx context.Context, by Actor, tid string, rev int) (*store.ReportTemplate, error) {
	return s.changeReport(ctx, by, tid, rev, func(_ context.Context, x *store.ReportTemplate) (string, error) {
		if x.Live == 0 {
			return "", conflict("the report was never published: delete it instead")
		}
		x.Draft = nil
		return "report.drop", nil
	})
}

// BackReport brings an earlier version back: of a document as its draft, of a
// table of cases at once.
func (s *Service) BackReport(ctx context.Context, by Actor, tid string, rev, to int) (*store.ReportTemplate, error) {
	old := &store.ReportTemplate{}
	k, err := s.keptVersion(ctx, by, "report", tid, to, old)
	if err != nil {
		return nil, err
	}
	x, err := s.findReport(ctx, tid)
	if err != nil {
		return nil, err
	}
	if x.Kind == documentKind {
		return s.changeReport(ctx, by, tid, rev, func(_ context.Context, x *store.ReportTemplate) (string, error) {
			c := content(old)
			c.Roles, c.Schedule = x.Roles, x.Schedule // who gets it stays as it is now
			x.Draft = c
			return "report.draft", nil
		})
	}
	if err := s.ownReport(ctx, by, tid); err != nil {
		return nil, err
	}
	old.ID, old.Rev, old.Roles, old.Schedule = tid, rev, x.Roles, x.Schedule
	return old, s.S.Tx(ctx, func(ctx context.Context) error { return s.putTable(ctx, by, old, backNote(k)) })
}

// CopyReport starts a new report from another one that the person can see.
func (s *Service) CopyReport(ctx context.Context, by Actor, tid, name string) (*store.ReportTemplate, error) {
	if !s.MayBuildReports(ctx, by) {
		return nil, ErrForbidden
	}
	t, err := s.ReportTemplate(ctx, by, tid)
	if err != nil {
		return nil, err
	}
	name = firstNonEmpty(strings.TrimSpace(name), t.Name)
	if t.Kind == documentKind {
		c := content(t)
		if t.Draft != nil {
			c = content(t.Draft)
		}
		c.Name, c.Roles, c.Schedule = name, nil, nil
		return s.SaveReportDraft(ctx, by, "", ReportDraft{Content: *c})
	}
	c := *t
	c.ID, c.Rev, c.Name, c.Roles, c.Schedule = "", 0, name, nil, nil
	return s.SaveReportTemplate(ctx, by, &c)
}

// ---- in an app

// appReports are the reports the person's menu leads to: in a release the
// copies published with it, in the preview those of now.
func (s *Service) appReports(ctx context.Context, by Actor) ([]*store.ReportTemplate, error) {
	la := s.appContent(ctx)
	if la == nil || !slices.ContainsFunc(la.content.Menu, func(m store.AppMenu) bool { return m.Kind == "report" }) {
		return nil, nil
	}
	v, err := s.App(ctx, by, nil)
	if err != nil {
		return nil, err
	}
	refs := map[string]bool{}
	for _, m := range v.Menu {
		refs[m.Ref] = refs[m.Ref] || m.Kind == "report"
	}
	all := la.content.Reports
	if v.Preview {
		ts, err := s.S.ListReportTemplates(ctx)
		if err != nil {
			return nil, err
		}
		all = nil
		for _, t := range ts {
			all = append(all, *t)
		}
	}
	var out []*store.ReportTemplate
	for _, t := range all {
		if refs[t.ID] && (t.Kind != documentKind || t.Live > 0) {
			t.Draft, t.Schedule = nil, nil
			out = append(out, &t)
		}
	}
	return out, nil
}

// frozenReports are the copies that go into a release: those of the menu, and
// the documents its cases are made into.
func (s *Service) frozenReports(ctx context.Context, menu []store.AppMenu, parts []store.AppPart) ([]store.ReportTemplate, error) {
	refs := map[string]bool{}
	for _, k := range s.headReports(ctx, parts) {
		refs[k] = true
	}
	for _, m := range menu {
		refs[m.Ref] = refs[m.Ref] || m.Kind == "report"
	}
	ts, err := s.S.ListReportTemplates(ctx)
	var out []store.ReportTemplate
	for _, t := range ts {
		if refs[t.ID] && (t.Kind != documentKind || t.Live > 0) {
			t.Draft, t.Schedule = nil, nil
			out = append(out, *t)
		}
	}
	return out, err
}

// ImportReport saves a report that comes in a file. One that is there already
// gets the new content; whose it is, who sees it and where it is sent stay.
func (s *Service) ImportReport(ctx context.Context, by Actor, t *store.ReportTemplate) error {
	defer s.flushIDs(ctx, store.KindReport)
	x, err := s.findReport(ctx, t.ID)
	if err != nil && !isNotFound(err) {
		return err
	}
	if !by.Has(RoleDesigner) && !s.MayBuildReports(ctx, by) || x != nil && !by.Has(RoleDesigner) && x.Owner != by.ID {
		return ErrForbidden
	}
	if x == nil {
		t.Owner, t.Roles, t.Schedule = by.ID, nil, nil
	} else {
		if x.Kind != t.Kind {
			return conflict("there is another report with the same key")
		}
		t.Owner, t.Roles, t.Schedule = x.Owner, x.Roles, x.Schedule
	}
	if t.Kind != documentKind {
		if err := validTemplate(t); err != nil {
			return err
		}
		t.Rev = 0
		return s.S.Tx(ctx, func(ctx context.Context) error { return s.putTable(ctx, by, t, "import") })
	}
	c := content(t)
	if err := checkReportDraft(c); err != nil {
		return err
	}
	return s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.LockDoc(ctx, "report_template", t.ID); err != nil {
			return err
		}
		n := &store.ReportTemplate{ID: t.ID, Owner: t.Owner, Kind: documentKind}
		if x != nil {
			n.Rev, n.Live, n.Schedule = x.Rev, x.Live, x.Schedule
		}
		n.Rev++
		n.Draft = c
		s.takeDraft(ctx, n)
		n.UpdatedAt, n.UpdatedBy = s.Now(), by.ID
		if err := s.keep(ctx, nil, keptReport(n, "import")); err != nil {
			return err
		}
		if err := s.S.PutReportTemplate(ctx, n); err != nil {
			return err
		}
		return s.audit(ctx, by, "report.save", "report", n.ID, map[string]any{"name": n.Name, "note": "import"})
	})
}

// ---- by e-mail

// sendReportDoc mails a document with the answers its builder chose.
func (s *Service) sendReportDoc(ctx context.Context, by Actor, t *store.ReportTemplate) error {
	d, err := s.RunReportDoc(ctx, by, t, nil)
	if err != nil {
		return err
	}
	formats := t.Schedule.Formats
	if len(formats) == 0 {
		formats = []string{"pdf"}
	}
	var files []File
	for _, f := range formats {
		if err := s.needForReport(ctx, by, t, rightOf(f)); err != nil {
			return err
		}
		x, err := s.reportDocFile(ctx, d, f)
		if err != nil {
			return err
		}
		files = append(files, *x)
	}
	body := t.Name + "\n" + d.Period + "\n"
	for _, a := range d.Asked {
		body += a.Label + ": " + a.Value + "\n"
	}
	for _, b := range d.Blocks {
		for _, f := range b.Figures {
			body += "  " + f.Label + ": " + f.Value + "\n"
		}
	}
	if webBase() != "" {
		body += s.webURL(ctx, appLink(engine.AppOf(ctx), "/dashboards/reports/"+t.ID)) + "\n"
	}
	if err := s.queueMail(ctx, t.Schedule.Emails, firstNonEmpty(t.Schedule.Subject, t.Name), body, files); err != nil {
		return err
	}
	s.writeLog(ctx, "report.sent", fmt.Sprintf("Report %s sent to %d recipients", t.Name, len(t.Schedule.Emails)), map[string]any{"report": t.Name})
	return nil
}

// templateSent notes when a report went out on the report as it is now:
// somebody may have saved it while it was made.
func (s *Service) templateSent(ctx context.Context, tid string, at time.Time) {
	if err := s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.LockDoc(ctx, "report_template", tid); err != nil {
			return err
		}
		t, err := s.findReport(ctx, tid)
		if err != nil || t.Schedule == nil {
			return err
		}
		t.Schedule.LastSent = &at
		return s.S.PutReportTemplate(ctx, t)
	}); err != nil && !isNotFound(err) {
		slog.Error("report sent", "report", tid, "err", err)
	}
}
