package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// The colour of a stage and its name for who applied go from the board into
// the case type, to the lists and to the message; only 1 to 8 are colours.
func TestStageLooks(t *testing.T) {
	k := newKit(t, map[string][]string{"c1": {"clerk"}, "boss": {"chief"}})
	_, err := k.s.CreateProcess(k.ctx, designer, store.ProcessDef{Key: "tone", Name: "Tone"})
	k.ok(err)
	l := &app.Lifecycle{Stages: []store.LCStage{{Key: "in", Name: "Triage", Kind: "primary", StageLook: store.StageLook{Color: "3", PublicName: store.Text{Th: "รับเรื่องแล้ว", En: "Received"}}, Steps: []store.LCStep{{Key: "one", Name: "One", Kind: "task", Role: "clerk"}}},
		{Key: "over", Name: "Closed", Kind: "resolution", StageLook: store.StageLook{Color: "8"}}}}
	xml, m, _, err := app.GenerateBPMN("tone", "Tone", l)
	k.ok(err)
	if len(m.Stages) != 2 || m.Stages[0].Color != "3" || m.Stages[0].PublicName.En != "Received" || m.Stages[1].Color != "8" {
		t.Fatalf("%+v", m.Stages)
	}
	v, _, err := k.s.CreateDraft(k.ctx, designer, "tone", xml, "", 0)
	k.ok(err)
	m.Notices = []store.Notice{{Key: "n", When: "stage", Stage: "in", To: []store.NoticeTo{{Kind: "requester"}, {Kind: "role", Value: "chief"}}, Subject: th("{{case.stage}}")}}
	for _, bad := range []string{"9", "0", "red", "12"} {
		m.Stages[0].Color = bad
		if _, err := k.s.PutModel(k.ctx, designer, v.ID, m); !errors.Is(err, app.ErrInvalid) {
			t.Fatal("taken: ", bad, err)
		}
	}
	m.Stages[0].Color = "3"
	_, err = k.s.PutModel(k.ctx, designer, v.ID, m)
	k.ok(err)
	publish(t, k.s, k.ctx, v.ID)
	c := k.start(clerk, "tone", nil)
	rows, err := k.s.CaseRows(k.ctx, app.Actor{ID: "x"}, []*store.Case{c})
	k.ok(err)
	if rows[0].StageColor != "3" || rows[0].StageName != "Triage" {
		t.Fatalf("%+v", rows[0])
	}
	st, _, _ := k.s.CaseOverview(k.ctx, clerk, c)
	if st[0].Color != "3" || st[0].Name != "Triage" || st[0].NameEn != "" {
		t.Fatalf("%+v", st)
	}
	for who, want := range map[string]string{"c1": "รับเรื่องแล้ว", "boss": "Triage"} {
		if got := k.told(who, "notice"); len(got) != 1 || got[0].Title != want {
			t.Errorf("%s: %+v", who, got)
		}
	}
}

func TestStageNameOutside(t *testing.T) {
	ctx := app.WithLang(context.Background(), "en")
	s := app.New(newStore(t), nil, []byte("x"))
	s.Now = func() time.Time { return time.Date(2026, 5, 1, 9, 0, 0, 0, time.UTC) }
	publicApp(t, s, ctx)
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	f, err := s.PublicForm(ctx, "front", "ask")
	ok(err)
	r, err := s.PublicSend(ctx, "front", "ask", f.Ticket, f.Notice.Sum, map[string]any{"name": "Somsri", "agree": false})
	ok(err)
	cs, err := s.S.FindCases(ctx, store.CaseFilter{Number: r.Number})
	ok(err)
	v, err := s.S.GetVersion(ctx, cs[0].VersionID)
	ok(err)
	if len(v.Model.Stages) == 0 {
		v.Model.Stages = []store.Stage{{Key: "x", Kind: "primary"}}
	}
	for i := range v.Model.Stages {
		v.Model.Stages[i].Name, v.Model.Stages[i].StageLook = "INNER", store.StageLook{Color: "5", PublicName: store.Text{Th: "กำลังตรวจ", En: "Being checked"}}
	}
	ok(s.S.PutVersion(ctx, v))
	p, err := s.Track(ctx, r.Code)
	ok(err)
	if len(p.Stages) == 0 {
		t.Fatal("no stages")
	}
	for _, x := range p.Stages {
		if strings.Contains(x.Name+x.NameEn, "INNER") || x.Name != "กำลังตรวจ" || x.NameEn != "Being checked" || x.Color != "5" {
			t.Fatalf("%+v", x)
		}
	}
}
