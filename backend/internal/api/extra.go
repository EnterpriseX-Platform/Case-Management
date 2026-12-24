package api

import (
	"net/http"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Tasks added to a running case beside its flow, and opening a closed case
// again. An answer to an added task comes in over POST /api/work/{id}/complete.
func (s *Server) extraRoutes(h route) {
	h("GET /api/cases/{id}/extra", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.ExtraOf(r.Context(), actor(r), r.PathValue("id"))
	})
	h("POST /api/cases/{id}/extra", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.ExtraIn
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		for kind, ref := range map[string]*string{store.KindUser: &in.Who.User, store.KindQueue: &in.Who.Queue, store.KindOrg: &in.Who.Org, store.KindForm: &in.FormKey} {
			if err := s.S.Keys(r.Context(), kind, ref); err != nil {
				return nil, err
			}
		}
		return s.S.AddExtra(r.Context(), actor(r), r.PathValue("id"), in)
	})
	h("POST /api/work/{id}/back", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Reason string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.BackExtra(r.Context(), actor(r), r.PathValue("id"), in.Reason)
	})
	h("GET /api/cases/{id}/reopen", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Reopening(r.Context(), actor(r), r.PathValue("id"))
	})
	h("POST /api/cases/{id}/reopen", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ To, Reason string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.shown(r)(s.S.Reopen(r.Context(), actor(r), r.PathValue("id"), in.To, in.Reason))
	})
	h("PUT /api/versions/{id}/reopen", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Reopen *store.ReopenRules `json:"reopen"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		v, err := s.S.SaveReopen(r.Context(), actor(r), r.PathValue("id"), in.Reopen)
		if err != nil {
			return nil, err
		}
		return v.Model.Normalized(), nil
	})
}
