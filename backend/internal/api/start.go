package api

import (
	"net/http"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Everything around opening a case: the rounds in which a case type takes
// new cases, its case numbers, similar cases, and starting from an earlier one.
func (s *Server) startRoutes(h route) {
	h("GET /api/rounds", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.RoundsNow(r.Context(), actor(r))
	})
	h("GET /api/round-plans", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.RoundPlans(r.Context(), actor(r))
	})
	h("PUT /api/round-plans/{process}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.RoundPlan
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SaveRounds(r.Context(), actor(r), r.PathValue("process"), in)
	})
	h("PUT /api/processes/{key}/number", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Number *store.CaseNumberFormat `json:"number"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.NumberFormat(r.Context(), actor(r), r.PathValue("key"), in.Number)
	})
	h("POST /api/work/{id}/similar", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Field, Text string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SimilarOnWork(r.Context(), actor(r), r.PathValue("id"), in.Field, in.Text)
	})
	h("GET /api/cases/{id}/similar", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.SimilarOfCase(r.Context(), actor(r), r.PathValue("id"))
	})
	h("GET /api/versions/{id}/asked", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Asked(r.Context(), actor(r), r.PathValue("id"))
	})
	h("PUT /api/versions/{id}/continue", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Continue *store.Continue `json:"continue"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		v, err := s.S.SaveContinue(r.Context(), actor(r), r.PathValue("id"), in.Continue)
		if err != nil {
			return nil, err
		}
		return v.Model.Normalized(), nil
	})
	h("PUT /api/versions/{id}/title", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Field string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		v, err := s.S.SaveTitleFrom(r.Context(), actor(r), r.PathValue("id"), in.Field)
		if err != nil {
			return nil, err
		}
		return v.Model.Normalized(), nil
	})
	h("PUT /api/versions/{id}/offers", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Offers []store.Offer }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		v, err := s.S.SaveOffers(r.Context(), actor(r), r.PathValue("id"), in.Offers)
		if err != nil {
			return nil, err
		}
		return v.Model.Normalized(), nil
	})
	h("POST /api/continuable", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Type string
			Year int
			Vars map[string]any
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		if err := s.S.Keys(r.Context(), store.KindProcess, &in.Type); err != nil {
			return nil, err
		}
		return s.S.Continuable(r.Context(), actor(r), in.Type, in.Year, in.Vars)
	})
	h("GET /api/pick-asks", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.PickAsks(r.Context(), actor(r), r.URL.Query().Get("type"))
	})
	h("GET /api/cases/{id}/chain", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.CaseChain(r.Context(), actor(r), r.PathValue("id"))
	})
}
