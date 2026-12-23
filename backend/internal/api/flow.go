package api

import (
	"context"
	"net/http"
	"strconv"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Working on a case through its steps: points to correct, copies, messages,
// the discussion, many decisions at once.
func (s *Server) flowRoutes(h route) {
	h("PUT /api/work/{id}/points/{point}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Done bool `json:"done"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return map[string]bool{"done": in.Done}, s.S.TickPoint(r.Context(), actor(r), r.PathValue("id"), r.PathValue("point"), in.Done)
	})
	// the forms sent in before this step, to read beside the answer
	h("GET /api/work/{id}/handed-in", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.HandedTo(r.Context(), actor(r), r.PathValue("id"))
	})
	h("POST /api/work/decide", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.DecideIn
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.Decide(app.WithConfirm(r.Context(), r.Header.Get("X-Confirm")), actor(r), in)
	})
	h("GET /api/cases/{id}/copies", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Copies(r.Context(), actor(r), r.PathValue("id"))
	})
	h("GET /api/cases/{id}/copies/{no}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		no, err := strconv.Atoi(r.PathValue("no"))
		if err != nil || no < 1 {
			return nil, store.ErrNotFound
		}
		return s.S.CopyOf(r.Context(), actor(r), r.PathValue("id"), no)
	})
	// what differs between two copies; without a number: the case of now
	h("GET /api/cases/{id}/compare", func(w http.ResponseWriter, r *http.Request) (any, error) {
		from, _ := strconv.Atoi(r.URL.Query().Get("from"))
		to, _ := strconv.Atoi(r.URL.Query().Get("to"))
		return s.S.CompareCopies(r.Context(), actor(r), r.PathValue("id"), from, to)
	})
	h("GET /api/cases/{id}/talk", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.TalkPage(r.Context(), actor(r), r.PathValue("id"))
	})
	h("POST /api/cases/{id}/talk", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.TalkIn
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.Say(r.Context(), actor(r), r.PathValue("id"), in)
	})
	h("DELETE /api/cases/{id}/talk/{message}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Unsay(r.Context(), actor(r), r.PathValue("id"), r.PathValue("message"))
	})
	h("GET /api/forms/{key}/versions", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.KeptVersions(r.Context(), actor(r), "form", r.PathValue("key"))
	})
	h("GET /api/forms/{key}/changes", func(w http.ResponseWriter, r *http.Request) (any, error) {
		from, _ := strconv.Atoi(r.URL.Query().Get("from"))
		to, _ := strconv.Atoi(r.URL.Query().Get("to"))
		return s.S.FormChanges(r.Context(), actor(r), r.PathValue("key"), from, to)
	})
	h("POST /api/forms/{key}/back", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Rev, To int }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.BackForm(r.Context(), actor(r), r.PathValue("key"), in.Rev, in.To)
	})
	h("GET /api/mail/log", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.MailLog(r.Context(), actor(r), r.URL.Query().Get("status"))
	})
	// who would be told by a message of a draft, and in what words
	h("POST /api/versions/{id}/notices/try", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Notice store.Notice `json:"notice"`
			Case   string       `json:"case"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.PreviewNotice(r.Context(), actor(r), r.PathValue("id"), in.Notice, in.Case)
	})
}

// flowWork adds to a piece of work what this file is about.
func (s *Server) flowWork(ctx context.Context, by app.Actor, wk *store.Work, c *store.Case, can bool, out map[string]any) error {
	correct, corrected, err := s.S.PointsOf(ctx, by, wk, c)
	if err != nil {
		return err
	}
	if len(correct) > 0 {
		out["points"] = correct
	}
	if len(corrected) > 0 {
		out["corrected"] = corrected
	}
	if f, _ := out["form"].(*store.Form); f != nil {
		seen, _ := out["vars"].(map[string]any)
		if own := s.S.OwnWords(ctx, wk, c, f, seen); len(own) > 0 {
			out["own"] = own
		}
	}
	if can {
		if f, _ := out["form"].(*store.Form); f != nil {
			if words := s.S.WordsOfOthers(ctx, by, wk, c, f); len(words) > 0 {
				out["others"] = words
			}
		}
		if back, _ := out["sendBack"].([]app.BackStep); len(back) > 0 {
			s.S.PointFields(ctx, by, c, back)
		}
		if v, err := s.S.S.GetVersion(ctx, c.VersionID); err == nil && v.Model != nil && len(v.Model.Reasons) > 0 {
			out["reasons"] = v.Model.Reasons
		}
	}
	return nil
}
