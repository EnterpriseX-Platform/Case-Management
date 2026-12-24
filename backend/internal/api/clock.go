package api

import (
	"context"
	"net/http"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Cases opened by the clock: the rules, and what could not be opened.
func (s *Server) clockRoutes(h route) {
	h("GET /api/clock-plans", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.ClockPlans(r.Context(), actor(r))
	})
	h("PUT /api/clock-plans/{process}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.ClockPlan
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		for i := range in.Rules {
			if err := s.clockKeys(r.Context(), &in.Rules[i]); err != nil {
				return nil, err
			}
		}
		return s.S.SaveClock(r.Context(), actor(r), r.PathValue("process"), in)
	})
	h("POST /api/clock-plans/{process}/try", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.ClockTry
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		if err := s.clockKeys(r.Context(), &in.Rule); err != nil {
			return nil, err
		}
		return s.S.TryClock(r.Context(), actor(r), r.PathValue("process"), in)
	})
	h("GET /api/clock-runs", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.ClockRuns(r.Context(), actor(r), r.URL.Query().Get("process"))
	})
	h("POST /api/clock-runs/{id}/again", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.AgainClock(r.Context(), actor(r), r.PathValue("id"))
	})
	h("POST /api/clock-runs/{id}/leave", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Reason string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.LeaveClock(r.Context(), actor(r), r.PathValue("id"), in.Reason)
	})
}

// clockKeys turns the ids in a rule into names.
func (s *Server) clockKeys(ctx context.Context, r *app.ClockRule) error {
	if err := s.S.Keys(ctx, store.KindUser, &r.Opener); err != nil {
		return err
	}
	if err := s.S.Keys(ctx, store.KindApp, &r.App); err != nil {
		return err
	}
	if err := s.S.Keys(ctx, store.KindList, &r.For.List); err != nil {
		return err
	}
	for i := range r.For.Units {
		if err := s.S.Keys(ctx, store.KindOrg, &r.For.Units[i]); err != nil {
			return err
		}
	}
	return nil
}
