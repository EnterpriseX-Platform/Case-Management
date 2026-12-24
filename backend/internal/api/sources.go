package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
)

// sourceRoutes: the systems outside, for administrators, and what the builders
// of an app do with them.
func (s *Server) sourceRoutes(h func(string, func(http.ResponseWriter, *http.Request) (any, error))) {
	h("GET /api/sources", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.SourceViews(r.Context(), actor(r))
	})
	h("POST /api/sources", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.saveSource(r, "") })
	h("PUT /api/sources/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.saveSource(r, r.PathValue("id")) })
	h("DELETE /api/sources/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return struct{}{}, s.S.DeleteSource(r.Context(), actor(r), r.PathValue("id"))
	})
	h("PUT /api/sources/{id}/secret", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Value string `json:"value"`
		}
		if err := decode(r, &in); err != nil {
			return nil, app.ErrInvalid // the words of the decoder may hold what was typed
		}
		return s.S.SetSourceSecret(r.Context(), actor(r), r.PathValue("id"), in.Value)
	})
	h("POST /api/sources/{id}/test", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.CheckSource(r.Context(), actor(r), r.PathValue("id"))
	})
	h("POST /api/sources/{id}/objects", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Q string `json:"q"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SourceObjects(r.Context(), actor(r), r.PathValue("id"), in.Q)
	})
	h("POST /api/sources/{id}/shape", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Object string `json:"object"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SourceShape(r.Context(), actor(r), r.PathValue("id"), in.Object)
	})
	h("GET /api/source-calls", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.OpenOutsideCalls(r.Context(), actor(r), r.URL.Query().Get("source"))
	})
	h("POST /api/source-calls/{request}/settle", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Saved *bool  `json:"saved"`
			Note  string `json:"note"`
		}
		if err := decode(r, &in); err != nil || in.Saved == nil {
			return nil, errors.Join(app.ErrInvalid, err)
		}
		return s.S.SettleOutsideCall(r.Context(), actor(r), r.PathValue("request"), *in.Saved, in.Note)
	})

	h("GET /api/apps/{key}/linked", func(w http.ResponseWriter, r *http.Request) (any, error) {
		no := 0
		if v := r.URL.Query().Get("release"); v != "" {
			var err error
			if no, err = strconv.Atoi(v); err != nil || no < 1 {
				return nil, app.ErrInvalid
			}
		}
		return s.S.LinkedOf(r.Context(), actor(r), r.PathValue("key"), no)
	})
	h("PUT /api/apps/{key}/linked/needs/{need}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Source *string `json:"source"`
		}
		if err := decode(r, &in); err != nil || in.Source == nil {
			return nil, errors.Join(app.ErrInvalid, err)
		}
		return s.S.MatchNeed(r.Context(), actor(r), r.PathValue("key"), r.PathValue("need"), *in.Source)
	})
	h("POST /api/apps/{key}/linked/objects", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Source string `json:"source"`
			Q      string `json:"q"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.LinkedObjects(r.Context(), actor(r), r.PathValue("key"), in.Source, in.Q)
	})
	h("POST /api/apps/{key}/linked/shape", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Source string `json:"source"`
			Object string `json:"object"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		w.Header().Set("Cache-Control", "no-store")
		return s.S.LinkedShape(r.Context(), actor(r), r.PathValue("key"), in.Source, in.Object)
	})
	h("POST /api/apps/{key}/linked/example", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.ExampleCall
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		w.Header().Set("Cache-Control", "no-store")
		return s.S.LinkedExample(r.Context(), actor(r), r.PathValue("key"), in)
	})
	h("POST /api/apps/{key}/linked/approvals", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.Approving
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.ApproveLinked(r.Context(), actor(r), r.PathValue("key"), in)
	})
}

// saveSource takes what a person decides; who, when and which revision is ours.
func (s *Server) saveSource(r *http.Request, id string) (any, error) {
	var in struct {
		Rev    int        `json:"rev"`
		Source app.Source `json:"source"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return s.S.SaveSource(r.Context(), actor(r), id, in.Rev, in.Source)
}
