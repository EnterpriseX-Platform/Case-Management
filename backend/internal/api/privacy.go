package api

import (
	"net/http"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// privacyRoutes: notices, consents and requests of the people themselves, and
// the registers of those who look after personal data.
func (s *Server) privacyRoutes(h route) {
	type R = *http.Request
	type W = http.ResponseWriter
	ok := map[string]bool{"ok": true}

	// ---- everyone, about themselves
	h("GET /api/notice", func(w W, r R) (any, error) {
		n, err := s.S.Notice(r.Context(), actor(r))
		return map[string]any{"notice": n}, err
	})
	h("POST /api/notice/ack", func(w W, r R) (any, error) {
		var in struct{ Sum, Lang string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.AckNotice(r.Context(), actor(r), in.Sum, in.Lang)
	})
	h("GET /api/purposes", func(w W, r R) (any, error) { return s.S.Purposes(r.Context()) })
	h("GET /api/my/data", func(w W, r R) (any, error) { return s.S.MyData(r.Context(), actor(r), false) })
	h("GET /api/my/data/copy", func(w W, r R) (any, error) {
		d, err := s.S.MyData(r.Context(), actor(r), true)
		if err == nil {
			w.Header().Set("Content-Disposition", `attachment; filename="my-data.json"`)
		}
		return d, err
	})
	h("POST /api/my/consents/{purpose}", func(w W, r R) (any, error) {
		var in struct {
			App   string
			Given bool
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SetConsent(r.Context(), actor(r), in.App, r.PathValue("purpose"), in.Given)
	})
	h("GET /api/my/requests", func(w W, r R) (any, error) { return s.S.MyMatters(r.Context(), actor(r)) })
	asks := perHour(20, 10) // each one rings the officers for personal data
	h("POST /api/my/requests", func(w W, r R) (any, error) {
		if ok, _ := asks.allow(s.tenantKey(r)+"|"+actor(r).ID, time.Now()); !ok {
			return nil, errSlow
		}
		var in struct {
			Kind, Text string
			Cases      []string
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.AskPrivacy(r.Context(), actor(r), in.Kind, in.Text, in.Cases)
	})

	// ---- those who look after it
	h("PUT /api/purposes/{key}", func(w W, r R) (any, error) {
		var in app.Purpose
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		in.Key = r.PathValue("key")
		return s.S.SavePurpose(r.Context(), actor(r), in)
	})
	h("GET /api/privacy/notice", func(w W, r R) (any, error) {
		n, err := s.S.OrgNotice(r.Context())
		return map[string]any{"notice": n}, err
	})
	h("PUT /api/privacy/notice", func(w W, r R) (any, error) {
		var in store.AppNotice
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return ok, s.S.SaveOrgNotice(r.Context(), actor(r), in)
	})
	h("GET /api/privacy/register", func(w W, r R) (any, error) {
		rows, cols, f, err := s.S.ROPA(r.Context(), actor(r), r.URL.Query().Get("format") == "xlsx")
		if err != nil {
			return nil, err
		}
		if f != nil {
			writeFile(w, f)
			return nil, nil
		}
		return map[string]any{"columns": cols, "rows": rows}, nil
	})
	h("GET /api/privacy/requests", func(w W, r R) (any, error) { return s.S.PrivacyMatters(r.Context(), actor(r)) })
	h("POST /api/privacy/requests/{id}", func(w W, r R) (any, error) {
		var in app.MatterChange
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.ChangeMatter(r.Context(), actor(r), r.PathValue("id"), in)
	})
	h("POST /api/privacy/breaches", func(w W, r R) (any, error) { // anybody who notices one
		var in struct {
			Text, Risk string
			People     int
			Since      time.Time
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.ReportBreach(r.Context(), actor(r), in.Text, in.Risk, in.People, in.Since)
	})
	h("GET /api/privacy/retention", func(w W, r R) (any, error) { return s.S.Retentions(r.Context(), actor(r)) })
	h("PUT /api/privacy/retention/{process}", func(w W, r R) (any, error) {
		var in app.Retention
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		in.Process = r.PathValue("process")
		return ok, s.S.SaveRetention(r.Context(), actor(r), in)
	})
	h("GET /api/privacy/due/{process}", func(w W, r R) (any, error) {
		return s.S.DueCases(r.Context(), actor(r), r.PathValue("process"))
	})
	h("GET /api/privacy/destructions", func(w W, r R) (any, error) { return s.S.Destructions(r.Context(), actor(r)) })
	h("POST /api/privacy/destructions", func(w W, r R) (any, error) {
		var in struct {
			Process, Reason, Request string
			Cases                    []string
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		if err := s.S.Keys(r.Context(), store.KindProcess, &in.Process); err != nil {
			return nil, err
		}
		return s.S.AskDestruction(r.Context(), actor(r), in.Process, in.Cases, in.Reason, in.Request)
	})
	h("POST /api/privacy/destructions/{id}", func(w W, r R) (any, error) {
		var in struct {
			Approve bool
			Answer  string
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.DecideDestruction(r.Context(), actor(r), r.PathValue("id"), in.Approve, in.Answer)
	})
	h("PUT /api/cases/{id}/hold", func(w W, r R) (any, error) {
		var in struct {
			On     bool
			Reason string
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return ok, s.S.SetHold(r.Context(), actor(r), r.PathValue("id"), in.On, in.Reason)
	})
}

// langCookie is the language the person reads the screens in.
func langCookie(r *http.Request) string {
	if c, err := r.Cookie("cm_lang"); err == nil && (c.Value == "th" || c.Value == "en") {
		return c.Value
	}
	return ""
}
