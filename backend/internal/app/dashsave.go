package app

// Saving dashboards and pages: nobody overwrites a newer version, earlier
// versions are kept to go back to, and official dashboards change only after
// a second person approved it.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

const maxKept = 50 // earlier versions of one dashboard or page

func (s *Service) staleErr(ctx context.Context, user string) error {
	return conflict("%s changed this in the meantime: load it again", firstNonEmpty(s.nameOf(ctx, user), "somebody else"))
}

// keep puts a version aside; was is the one before it, kept as well when it
// is from the time before versions were kept.
func (s *Service) keep(ctx context.Context, was, k *store.Kept) error {
	ks, err := s.S.ListKept(ctx, k.Kind, k.Key)
	if err != nil {
		return err
	}
	if len(ks) == 0 && was != nil {
		if err := s.S.PutKept(ctx, was); err != nil {
			return err
		}
	}
	for i := maxKept - 1; i < len(ks); i++ {
		if err := s.S.DeleteKept(ctx, k.Kind, k.Key, ks[i].Rev); err != nil {
			return err
		}
	}
	return s.S.PutKept(ctx, k)
}

func keptDashboard(d *store.Dashboard, note string) *store.Kept {
	c := *d
	c.Draft, c.UID = nil, ""
	raw, _ := json.Marshal(c)
	return &store.Kept{Kind: "dashboard", Key: d.ID, Rev: d.Rev, Name: d.Name, By: firstNonEmpty(d.UpdatedBy, d.Owner), At: d.UpdatedAt, Note: note, Data: raw}
}

func (s *Service) findDashboard(ctx context.Context, dashID string) (*store.Dashboard, error) {
	ds, err := s.S.ListDashboards(ctx)
	if err != nil {
		return nil, err
	}
	for _, d := range ds {
		if d.ID == dashID {
			return d, nil
		}
	}
	return nil, store.ErrNotFound
}

// goesLive replaces what people see with d. x is what they see now (nil: a
// new dashboard).
func (s *Service) goesLive(ctx context.Context, x, d *store.Dashboard, note string) error {
	d.Draft, d.Rev = nil, 1
	var was *store.Kept
	if x != nil {
		d.Rev = x.Rev + 1
		was = keptDashboard(x, "")
		if d.Report != nil && x.Report != nil {
			d.Report.App, d.Report.LastSent = x.Report.App, x.Report.LastSent
		}
	}
	if in := engine.AppOf(ctx); in != "" && d.Report != nil {
		d.Report.App = in
	}
	if err := s.keep(ctx, was, keptDashboard(d, note)); err != nil {
		return err
	}
	return s.S.PutDashboard(ctx, d)
}

// putDashboard saves d over the version it was made from (d.Rev). may says
// whether the person may change the one that is there. The change of an
// official dashboard becomes its draft.
func (s *Service) putDashboard(ctx context.Context, by Actor, d *store.Dashboard, note string, may func(x *store.Dashboard) error) (*store.Dashboard, error) {
	out := d
	err := s.S.Tx(ctx, func(ctx context.Context) error {
		if d.ID == "" {
			d.ID = id.New()
		}
		if err := s.S.LockDoc(ctx, "dashboard", d.ID); err != nil {
			return err
		}
		x, err := s.findDashboard(ctx, d.ID)
		if err != nil && !isNotFound(err) {
			return err
		}
		d.UpdatedAt, d.UpdatedBy, d.Draft = s.Now(), by.ID, nil
		data := map[string]any{"name": d.Name, "roles": d.Roles}
		if note != "" {
			data["note"] = note
		}
		if x == nil {
			if d.Rev != 0 { // somebody deleted it while it was open here
				return conflict("this dashboard is not there any more")
			}
			d.Owner = firstNonEmpty(d.Owner, by.ID)
			if err := s.goesLive(ctx, nil, d, note); err != nil {
				return err
			}
			return s.audit(ctx, by, "dashboard.save", "dashboard", d.ID, data)
		}
		if err := may(x); err != nil {
			return err
		}
		if d.Rev != x.Rev {
			return s.staleErr(ctx, firstNonEmpty(x.UpdatedBy, x.Owner))
		}
		d.Owner, d.UID = x.Owner, x.UID
		if x.Official {
			x.Draft = &store.DashDraft{Content: d, Status: "draft", By: by.ID, At: s.Now()}
			x.Rev++
			x.UpdatedBy = by.ID
			out = x
			data["draft"] = true
			if err := s.S.PutDashboard(ctx, x); err != nil {
				return err
			}
		} else if err := s.goesLive(ctx, x, d, note); err != nil {
			return err
		}
		return s.audit(ctx, by, "dashboard.save", "dashboard", d.ID, data)
	})
	if err != nil {
		return nil, err
	}
	s.flushIDs(ctx, store.KindDashboard)
	return out, nil
}

func ownsDashboard(by Actor) func(x *store.Dashboard) error {
	return func(x *store.Dashboard) error {
		if x.Owner != by.ID && !by.Has(RoleAdmin) {
			return ErrForbidden
		}
		return nil
	}
}

// panelIDs gives new panels an id like all others, unless the builder did.
// The texts that name a figure of theirs follow.
func panelIDs(d, was *store.Dashboard) {
	there := map[string]bool{}
	for x := was; x != nil; {
		for _, w := range x.Widgets {
			there[w.ID] = true
		}
		if x.Draft == nil {
			break
		}
		x = x.Draft.Content
	}
	for i := range d.Widgets {
		sent := d.Widgets[i].ID
		if there[sent] || id.Valid(sent) {
			continue
		}
		d.Widgets[i].ID = id.New()
		for j := range d.Widgets {
			d.Widgets[j].Text = strings.ReplaceAll(d.Widgets[j].Text, "fig."+sent+".", "fig."+d.Widgets[i].ID+".")
		}
	}
}

// SaveDashboard saves what the builder made.
func (s *Service) SaveDashboard(ctx context.Context, by Actor, d *store.Dashboard) (*store.Dashboard, error) {
	if !s.canBuildDashboards(ctx, by) {
		return nil, ErrForbidden
	}
	if err := checkDashboard(d); err != nil {
		return nil, err
	}
	was, err := s.findDashboard(ctx, d.ID)
	if err != nil && !isNotFound(err) {
		return nil, err
	}
	if err := s.checkRefs(ctx, d, was); err != nil {
		return nil, err
	}
	panelIDs(d, was)
	d.Owner = ""
	return s.putDashboard(ctx, by, d, "", ownsDashboard(by))
}

// ImportDashboard saves a dashboard that comes in a file. One that is there
// already gets the new content; whose it is, who sees it and where its report
// goes were set up here and stay.
func (s *Service) ImportDashboard(ctx context.Context, by Actor, d *store.Dashboard) error {
	if err := checkDashboard(d); err != nil {
		return err
	}
	x, err := s.findDashboard(ctx, d.ID)
	if err != nil && !isNotFound(err) {
		return err
	}
	if x == nil {
		if !s.canBuildDashboards(ctx, by) {
			return ErrForbidden
		}
		d.Owner, d.Rev = "", 0
	} else {
		d.Rev, d.Roles, d.Report, d.Official = x.Rev, x.Roles, x.Report, x.Official
	}
	_, err = s.putDashboard(ctx, by, d, "import", func(x *store.Dashboard) error {
		if by.Has(RoleDesigner) {
			return nil
		}
		return ownsDashboard(by)(x)
	})
	return err
}

// mayApproveDashboard reports whether a person may put a change of an
// official dashboard to use: not whoever made it, unless the organisation
// lets one person do both.
func (s *Service) mayApproveDashboard(ctx context.Context, by Actor, d *store.Dashboard) bool {
	return s.AreaAllowed(ctx, by, "dashboards", "manage") && (d.Draft == nil || d.Draft.By != by.ID || s.soloPublish(ctx))
}

// DashStep is a step of the change of an official dashboard.
type DashStep struct {
	Do     string `json:"do"` // send | approve | return | drop
	Rev    int    `json:"rev"`
	Note   string `json:"note,omitempty"`   // send: what changed
	Reason string `json:"reason,omitempty"` // return: why
}

// DraftStep sends the change of an official dashboard for approval, approves
// it, returns it or drops it.
func (s *Service) DraftStep(ctx context.Context, by Actor, dashID string, in DashStep) (*store.Dashboard, error) {
	var out *store.Dashboard
	tell, kind := []string(nil), "dashboard"
	err := s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.LockDoc(ctx, "dashboard", dashID); err != nil {
			return err
		}
		x, err := s.findDashboard(ctx, dashID)
		if err != nil {
			return err
		}
		own := ownsDashboard(by)(x) == nil && s.canBuildDashboards(ctx, by)
		if !own && !s.mayApproveDashboard(ctx, by, x) {
			return ErrForbidden
		}
		if x.Draft == nil || in.Do != "send" && in.Do != "drop" && x.Draft.Status != "sent" {
			return conflict("nothing waits for approval")
		}
		if in.Rev != x.Rev { // what is approved is what was looked at
			return s.staleErr(ctx, x.UpdatedBy)
		}
		dr := x.Draft
		data := map[string]any{"name": x.Name, "do": in.Do}
		switch in.Do {
		case "send":
			if !own {
				return ErrForbidden
			}
			dr.Status, dr.Note, dr.Reason, dr.At = "sent", strings.TrimSpace(in.Note), "", s.Now()
			tell, kind = s.dashboardApprovers(ctx, x, by.ID), "dashboard-review"
		case "drop":
			if !own {
				return ErrForbidden
			}
			x.Draft = nil
		case "return":
			if dr.Reason = strings.TrimSpace(in.Reason); dr.Reason == "" {
				return invalid("say why it is returned")
			}
			if !s.mayApproveDashboard(ctx, by, x) {
				return ErrForbidden
			}
			dr.Status, data["reason"] = "returned", dr.Reason
		case "approve":
			if !s.mayApproveDashboard(ctx, by, x) {
				return fmt.Errorf("%w: somebody else has to approve your change", ErrForbidden)
			}
			d := dr.Content
			d.ID, d.Owner, d.UpdatedAt, d.UpdatedBy = x.ID, x.Owner, s.Now(), dr.By
			if err := s.goesLive(ctx, x, d, dr.Note); err != nil {
				return err
			}
			out, data["by"] = d, dr.By
		default:
			return invalid("unknown step %q", in.Do)
		}
		if out == nil {
			x.Rev++
			out = x
			if err := s.S.PutDashboard(ctx, x); err != nil {
				return err
			}
		}
		if (in.Do == "approve" || in.Do == "return") && dr.By != by.ID {
			tell = []string{dr.By}
		}
		return s.audit(ctx, by, "dashboard.draft", "dashboard", x.ID, data)
	})
	if err != nil {
		return nil, err
	}
	for _, u := range tell {
		s.notify(ctx, u, kind, out.Name, "/dashboards/"+out.ID)
	}
	return out, nil
}

// dashboardApprovers are the people to tell that a change waits for them.
func (s *Service) dashboardApprovers(ctx context.Context, d *store.Dashboard, but string) []string {
	var out []string
	us, _ := s.S.ListUsers(ctx)
	for _, u := range us {
		if u.Works(s.Now()) && u.ID != but && s.mayApproveDashboard(ctx, s.ExpandActor(ctx, Actor{ID: u.ID, Roles: u.Roles}), d) {
			out = append(out, u.ID)
		}
	}
	return out
}

// ---- pages

func keptScreen(sc *store.Screen, note string) *store.Kept {
	raw, _ := json.Marshal(sc)
	return &store.Kept{Kind: "screen", Key: sc.Key, Rev: sc.Rev, Name: sc.Name, By: sc.UpdatedBy, At: sc.UpdatedAt, Note: note, Data: raw}
}

// SaveScreen saves a page of the builder over the version it was made from.
func (s *Service) SaveScreen(ctx context.Context, by Actor, sc store.Screen) (*store.Screen, error) {
	kinds := map[string]string{"dashboard": store.KindDashboard, "report": store.KindReport}
	blocks(sc.Layout, func(b map[string]any) { // a page holds names, whatever its writer knew
		what, _ := b["widget"].(string)
		if what == "tile" {
			what, _ = b["source"].(string)
		}
		if ref, ok := b["ref"].(string); ok && kinds[what] != "" {
			b["ref"] = s.KeyOr(ctx, kinds[what], ref)
		}
	})
	return s.saveScreen(ctx, by, sc, "", true)
}

// ImportScreen saves a page that comes in a file, whatever is there now.
func (s *Service) ImportScreen(ctx context.Context, by Actor, sc store.Screen) (*store.Screen, error) {
	return s.saveScreen(ctx, by, sc, "import", false)
}

func (s *Service) saveScreen(ctx context.Context, by Actor, sc store.Screen, note string, check bool) (*store.Screen, error) {
	if !by.Has(RoleDesigner) {
		return nil, ErrForbidden
	}
	var out *store.Screen
	err := s.S.Tx(ctx, func(ctx context.Context) error {
		if err := s.S.LockDoc(ctx, "screen", sc.Key); err != nil {
			return err
		}
		old, err := s.S.GetScreen(ctx, sc.Key)
		if err != nil && !isNotFound(err) {
			return err
		}
		var was *store.Kept
		rev := 0
		if err == nil {
			rev, was = old.Rev, keptScreen(old, "")
		}
		if check {
			if old != nil && rev == 0 && sc.ID == "" { // a new page with the key of one from before revisions
				return conflict("there is already a page with the key %q", sc.Key)
			}
			if sc.Rev != rev {
				if was == nil {
					return conflict("this page is not there any more")
				}
				return s.staleErr(ctx, old.UpdatedBy)
			}
			if err := s.checkBlocks(ctx, &sc); err != nil {
				return err
			}
		}
		sc.Rev, sc.UpdatedBy = rev+1, by.ID
		if out, err = s.PutScreen(ctx, by, sc); err != nil {
			return err
		}
		return s.keep(ctx, was, keptScreen(out, note))
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ---- earlier versions

// KeptVersions lists the versions of a dashboard or page, the newest first.
func (s *Service) KeptVersions(ctx context.Context, by Actor, kind, key string) ([]*store.Kept, error) {
	if err := s.maySeeKept(ctx, by, kind, key); err != nil {
		return nil, err
	}
	ks, err := s.S.ListKept(ctx, kind, key)
	if ks == nil {
		ks = []*store.Kept{}
	}
	for _, k := range ks {
		k.By, k.Data = s.nameOf(ctx, k.By), nil
	}
	return ks, err
}

func (s *Service) maySeeKept(ctx context.Context, by Actor, kind, key string) error {
	if kind == "screen" || kind == "form" {
		if !by.Has(RoleDesigner) {
			return ErrForbidden
		}
		return nil
	}
	if kind == "report" {
		if x, err := s.findReport(ctx, key); err != nil {
			return err
		} else if x.Owner != by.ID && !by.Has(RoleAdmin) {
			return ErrForbidden
		}
		return nil
	}
	x, err := s.findDashboard(ctx, key)
	if err != nil {
		return err
	}
	if ownsDashboard(by)(x) != nil && !(dashVisible(x, by) && s.AreaAllowed(ctx, by, "dashboards", "manage")) {
		return ErrForbidden
	}
	return nil
}

func (s *Service) keptVersion(ctx context.Context, by Actor, kind, key string, to int, into any) (*store.Kept, error) {
	if err := s.maySeeKept(ctx, by, kind, key); err != nil {
		return nil, err
	}
	ks, err := s.S.ListKept(ctx, kind, key)
	if err != nil {
		return nil, err
	}
	for _, k := range ks {
		if k.Rev == to {
			return k, json.Unmarshal(k.Data, into)
		}
	}
	return nil, store.ErrNotFound
}

// BackDashboard brings an earlier version back as a new one. Who sees it and
// where its report goes stay as they are now.
func (s *Service) BackDashboard(ctx context.Context, by Actor, dashID string, rev, to int) (*store.Dashboard, error) {
	if !s.canBuildDashboards(ctx, by) {
		return nil, ErrForbidden
	}
	d := &store.Dashboard{}
	k, err := s.keptVersion(ctx, by, "dashboard", dashID, to, d)
	if err != nil {
		return nil, err
	}
	x, err := s.findDashboard(ctx, dashID)
	if err != nil {
		return nil, err
	}
	d.Rev, d.Roles, d.Report, d.Official = rev, x.Roles, x.Report, x.Official
	return s.putDashboard(ctx, by, d, backNote(k), ownsDashboard(by))
}

// BackScreen brings an earlier version of a page back as a new one.
func (s *Service) BackScreen(ctx context.Context, by Actor, key string, rev, to int) (*store.Screen, error) {
	sc := &store.Screen{}
	k, err := s.keptVersion(ctx, by, "screen", key, to, sc)
	if err != nil {
		return nil, err
	}
	sc.Rev = rev
	return s.saveScreen(ctx, by, *sc, backNote(k), true)
}

// backNote says which version came back, by its time.
func backNote(k *store.Kept) string { return "back:" + k.At.Format("2006-01-02T15:04:05Z07:00") }
