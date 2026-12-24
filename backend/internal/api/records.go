package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
)

// strict reads what a page asks of a system outside: small, and with no name
// we do not know, so that nothing is left out without a word.
func strict(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		return errors.Join(app.ErrInvalid, err)
	}
	return nil
}

// recordRoutes: records of systems outside, for the people of an app. Nothing
// of them stays in a browser or on the way to it.
func (s *Server) recordRoutes(h func(string, func(http.ResponseWriter, *http.Request) (any, error))) {
	people := func(pattern string, fn func(w http.ResponseWriter, r *http.Request) (any, error)) {
		h(pattern, func(w http.ResponseWriter, r *http.Request) (any, error) {
			w.Header().Set("Cache-Control", "no-store")
			return fn(w, r)
		})
	}
	people("GET /api/records", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.AboutRecords(r.Context(), actor(r), r.URL.Query().Get("as"))
	})
	people("POST /api/records/{op}/rows", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.RowsAsk
		if err := strict(w, r, &in); err != nil {
			return nil, err
		}
		return s.S.RecordRows(r.Context(), actor(r), r.PathValue("op"), in)
	})
	people("POST /api/records/{op}/row", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.RowAsk
		if err := strict(w, r, &in); err != nil {
			return nil, err
		}
		return s.S.RecordRow(r.Context(), actor(r), r.PathValue("op"), in)
	})
	people("POST /api/records/{op}/run", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.RunAsk
		if err := strict(w, r, &in); err != nil {
			return nil, err
		}
		return s.S.RecordRun(r.Context(), actor(r), r.PathValue("op"), in)
	})
	people("POST /api/records/calls/{request}/look", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if err := strict(w, r, &struct{}{}); err != nil {
			return nil, err
		}
		return s.S.LookAtWrite(r.Context(), actor(r), r.PathValue("request"))
	})
	people("POST /api/records/calls/{request}/settle", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Saved *bool `json:"saved"`
		}
		if err := strict(w, r, &in); err != nil || in.Saved == nil {
			return nil, errors.Join(app.ErrInvalid, err)
		}
		return s.S.SettleOwnWrite(r.Context(), actor(r), r.PathValue("request"), *in.Saved)
	})
}
