package api

import (
	"net/http"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// News: reading (/api/news) and writing (/api/news-drafts). Inside an app
// (X-App) the news of that app.
func (s *Server) newsRoutes(h route) {
	h("GET /api/news", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.S.News(r.Context(), actor(r)) })
	h("GET /api/news/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.OpenNews(r.Context(), actor(r), r.PathValue("id"), false)
	})
	h("POST /api/news/{id}/ack", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.OpenNews(r.Context(), actor(r), r.PathValue("id"), true)
	})
	h("GET /api/news-drafts", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.ManageNews(r.Context(), actor(r))
	})
	h("GET /api/news-drafts/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.NewsDraft(r.Context(), actor(r), r.PathValue("id"))
	})
	type edit struct {
		Rev     int               `json:"rev"`
		Content store.NewsContent `json:"content"`
	}
	h("POST /api/news-drafts", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in edit
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SaveNews(r.Context(), actor(r), "", 0, in.Content)
	})
	h("PUT /api/news-drafts/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in edit
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SaveNews(r.Context(), actor(r), r.PathValue("id"), in.Rev, in.Content)
	})
	h("POST /api/news-drafts/{id}/{step}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Reason string `json:"reason"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.NewsStep(r.Context(), actor(r), r.PathValue("id"), r.PathValue("step"), in.Reason)
	})
	h("GET /api/news-drafts/{id}/report", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.NewsReport(r.Context(), actor(r), r.PathValue("id"))
	})
}
