package app_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// lateLoss: all is saved, and then somebody else was faster after all.
type lateLoss struct {
	*store.Postgres
	at, n int
}

func (b *lateLoss) PutCase(ctx context.Context, c *store.Case) error {
	b.n++
	err := b.Postgres.PutCase(ctx, c)
	if err == nil && b.n == b.at { // all was done, and then somebody else was faster
		return store.ErrStale
	}
	return err
}

func TestPublicFormSentOnceWhenTriedAgain(t *testing.T) {
	ready := app.MailReady
	app.MailReady = func() bool { return true }
	defer func() { app.MailReady = ready }()
	var first string
	for at := range 4 { // 0: never
		ctx := app.WithLang(context.Background(), "en")
		pg, ok := newStore(t).(*store.Postgres)
		if !ok {
			t.Skip()
		}
		b := &lateLoss{Postgres: pg}
		s := app.New(b, nil, []byte("x"))
		publicApp(t, s, ctx)
		f, err := s.PublicForm(ctx, "front", "ask")
		if err != nil {
			t.Fatal(err)
		}
		file, err := s.PublicUpload(ctx, "front", "ask", f.Ticket, "a.txt", []byte("hello"))
		if err != nil {
			t.Fatal(err)
		}
		b.n, b.at = 0, at
		r, err := s.PublicSend(ctx, "front", "ask", f.Ticket, f.Notice.Sum, map[string]any{"name": "Somsri", "mail": "somsri@example.test", "agree": true,
			"letter": []any{map[string]any{"id": file.ID, "name": file.Name, "size": float64(file.Size)}}})
		if err != nil {
			t.Fatal(at, err)
		}
		cs, _ := s.S.FindCases(ctx, store.CaseFilter{})
		out, _ := s.S.ListOutbox(ctx, "", "", 100)
		fs, _ := pg.ListFiles(ctx, cs[0].ID)
		ev, _ := s.S.ListEvents(ctx, cs[0].ID, 0)
		au, _ := s.S.ListAudit(ctx, cs[0].ID, 100)
		sum := []int{len(cs), len(out), len(fs), len(ev), len(au), len(cs[0].Instance.Tokens)}
		if x := r.Number + fmt.Sprint(sum); first == "" {
			first = x
		} else if x != first {
			t.Error("not the same as without a second go")
		}
	}
}
