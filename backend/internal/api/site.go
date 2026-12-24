package api

// The site of an app, its domains and the accounts of the public.
//
// The pages of a site send two headers with every call: X-App, the app the
// site belongs to (on a domain of its own the middleware sets it), and
// X-Site: 1, which asks for the session of a visitor instead of that of the
// organisation. With X-Site the sign-in routes everybody uses
// (/api/auth/login, mfa, forgot, reset, verify, password, logout) work on
// accounts of the public.
//
//	GET  /api/public/site                     what the site shows; 404 while it is off
//	GET  /api/public/site/pages/{key}         one page, figures filled in
//	GET  /api/public/site/news                all its public news
//	GET  /api/public/host?host=               {tenant, app, appId, main} of a proven domain
//	GET  /api/public/host?app=                the same of an app by its id or key; 404 while its site is off
//	GET  /api/public/site/signup              the privacy notice in force and how long a password has to be
//	POST /api/public/site/signup              {name, email, password, notice}: always the same answer
//	GET  /api/me/site                         {name, email, requests, drafts}; PUT {name}
//	GET  /api/me/site/{id}                    as POST /api/public/track, and beside it
//	POST /api/me/site/{id}/send|point|talk|consent|ask|files|file   as /api/public/track/…, without a code
//	POST /api/me/site/claim                   {code} -> {id}
//	GET, PUT, DELETE /api/me/site/drafts/{process}   {data, ticket, at}
//	GET, POST /api/apps/{key}/domains; POST …/{host}/check; DELETE …/{host}   administrators
//	GET  /api/apps/{key}/site, …/site/pages/{page}   the draft, for whoever builds the app
//	GET  /api/site-accounts; PUT /api/site-accounts/{id} {active}   administrators

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func (s *Server) siteRoutes(m *http.ServeMux, h func(string, func(http.ResponseWriter, *http.Request) (any, error))) {
	type W = http.ResponseWriter
	type R = *http.Request
	ok := map[string]bool{"ok": true}
	site := func(r R) string { return r.Header.Get("X-App") }

	h("GET /api/public/site", func(w W, r R) (any, error) { return s.S.Site(r.Context(), site(r)) })
	h("GET /api/public/site/pages/{key}", func(w W, r R) (any, error) {
		return s.S.SitePage(r.Context(), site(r), r.PathValue("key"))
	})
	h("GET /api/public/site/news", func(w W, r R) (any, error) { return s.S.SiteNews(r.Context(), site(r)) })
	// the middleware asks at every request to a name it does not know
	h("GET /api/public/host", func(w W, r R) (any, error) {
		if q := r.URL.Query(); q.Has("app") {
			return s.S.SiteOf(r.Context(), q.Get("app"))
		}
		return s.S.SiteAt(r.Context(), r.URL.Query().Get("host"))
	})

	// ---- the draft, for whoever builds the app
	h("GET /api/apps/{key}/site", func(w W, r R) (any, error) { return s.S.DraftSite(r.Context(), actor(r), r.PathValue("key")) })
	h("GET /api/apps/{key}/site/pages/{page}", func(w W, r R) (any, error) {
		return s.S.DraftSitePage(r.Context(), actor(r), r.PathValue("key"), r.PathValue("page"))
	})

	// ---- administrators
	h("GET /api/apps/{key}/domains", func(w W, r R) (any, error) {
		return s.S.SiteDomains(r.Context(), actor(r), r.PathValue("key"))
	})
	h("POST /api/apps/{key}/domains", func(w W, r R) (any, error) {
		var x struct{ Host string }
		if err := decode(r, &x); err != nil {
			return nil, err
		}
		return s.S.AddSiteDomain(r.Context(), actor(r), r.PathValue("key"), x.Host)
	})
	h("POST /api/apps/{key}/domains/{host}/check", func(w W, r R) (any, error) {
		return s.S.CheckSiteDomain(r.Context(), actor(r), r.PathValue("key"), r.PathValue("host"))
	})
	h("DELETE /api/apps/{key}/domains/{host}", func(w W, r R) (any, error) {
		return ok, s.S.DropSiteDomain(r.Context(), actor(r), r.PathValue("key"), r.PathValue("host"))
	})
	h("GET /api/site-accounts", func(w W, r R) (any, error) { return s.S.Outsiders(r.Context(), actor(r)) })
	h("PUT /api/site-accounts/{id}", func(w W, r R) (any, error) {
		var x struct{ Active bool }
		if err := decode(r, &x); err != nil {
			return nil, err
		}
		return s.S.SetOutsider(r.Context(), actor(r), outsideID+strings.TrimPrefix(r.PathValue("id"), outsideID), x.Active)
	})

	// ---- an account
	signUps := perHour(20, 10)
	h("GET /api/public/site/signup", func(w W, r R) (any, error) { return s.S.BeforeSignUp(r.Context(), site(r)) })
	h("POST /api/public/site/signup", func(w W, r R) (any, error) {
		var x app.SiteSignUp
		if err := decode(r, &x); err != nil {
			return nil, err
		}
		if !s.Local {
			return nil, app.ErrForbidden
		}
		if ok, _ := signUps.allow(s.tenantKey(r)+"|"+s.clientIP(r), time.Now()); !ok {
			return nil, errSlow
		}
		if err := s.S.CheckSignUp(r.Context(), site(r), &x); err != nil {
			return nil, err
		}
		go s.S.SignUpOutside(context.WithoutCancel(r.Context()), site(r), x) // how long it takes tells nothing
		return ok, nil
	})

	// a request of the account, with the calls a code gives
	mine := func(what string, fn func(ctx context.Context, w W, r R, id string) (any, error)) {
		h(what, func(w W, r R) (any, error) {
			return fn(app.WithOutsider(r.Context(), actor(r)), w, r, app.ByAccount(r.PathValue("id")))
		})
	}
	h("GET /api/me/site", func(w W, r R) (any, error) { return s.S.MySite(r.Context(), actor(r), site(r)) })
	h("PUT /api/me/site", func(w W, r R) (any, error) {
		var x struct{ Name string }
		if err := decode(r, &x); err != nil {
			return nil, err
		}
		return s.S.RenameOutsider(r.Context(), actor(r), x.Name)
	})
	mine("GET /api/me/site/{id}", func(ctx context.Context, w W, r R, id string) (any, error) { return s.S.Track(ctx, id) })
	writes := perHour(60, 30) // as with a code
	act := func(what string, fn func(ctx context.Context, id string, x trackIn) error) {
		mine("POST /api/me/site/{id}/"+what, func(ctx context.Context, w W, r R, id string) (any, error) {
			var x trackIn
			if err := decode(r, &x); err != nil {
				return nil, err
			}
			if what == "talk" || what == "ask" { // each one rings somebody in the office
				if ok, _ := writes.allow(s.tenantKey(r)+"|"+actor(r).ID, time.Now()); !ok {
					return nil, errSlow
				}
			}
			if err := fn(ctx, id, x); err != nil {
				return nil, err
			}
			return s.S.Track(ctx, id)
		})
	}
	act("send", func(ctx context.Context, id string, x trackIn) error {
		_, err := s.S.TrackSend(ctx, id, x.Work, x.Data)
		return err
	})
	act("point", func(ctx context.Context, id string, x trackIn) error {
		return s.S.TrackPoint(ctx, id, x.Work, x.Point, x.Done)
	})
	act("talk", func(ctx context.Context, id string, x trackIn) error { return s.S.TrackSay(ctx, id, x.Text, x.Files) })
	act("consent", func(ctx context.Context, id string, x trackIn) error {
		return s.S.TrackConsent(ctx, id, x.Purpose, x.Given)
	})
	act("ask", func(ctx context.Context, id string, x trackIn) error { return s.S.TrackAsk(ctx, id, x.Kind, x.Text) })
	uploads := perHour(300, 100)
	mine("POST /api/me/site/{id}/files", func(ctx context.Context, w W, r R, id string) (any, error) {
		if ok, _ := uploads.allow(s.tenantKey(r)+"|"+actor(r).ID, time.Now()); !ok {
			return nil, errSlow
		}
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, s.S.FileLimits(ctx).MaxBytes+1))
		if err != nil {
			return nil, app.ErrInvalid
		}
		return s.S.TrackUpload(ctx, id, r.URL.Query().Get("name"), b)
	})
	mine("POST /api/me/site/{id}/file", func(ctx context.Context, w W, r R, id string) (any, error) {
		var x trackIn
		if err := decode(r, &x); err != nil {
			return nil, err
		}
		f, data, err := s.S.TrackFile(ctx, id, x.File)
		if err != nil {
			return nil, err
		}
		w.Header().Set("Cache-Control", "private, no-store")
		sendOutside(w, f, data, false)
		return nil, nil
	})
	claims := perHour(30, 15) // a code cannot be guessed here either
	h("POST /api/me/site/claim", func(w W, r R) (any, error) {
		var x trackIn
		if err := decode(r, &x); err != nil {
			return nil, err
		}
		if ok, _ := claims.allow(s.tenantKey(r)+"|"+s.clientIP(r), time.Now()); !ok {
			return nil, errSlow
		}
		id, err := s.S.ClaimCase(r.Context(), actor(r), site(r), x.Code)
		return map[string]string{"id": id}, err
	})
	h("GET /api/me/site/drafts/{process}", func(w W, r R) (any, error) {
		return s.S.SiteDraft(r.Context(), actor(r), site(r), r.PathValue("process"))
	})
	h("PUT /api/me/site/drafts/{process}", func(w W, r R) (any, error) {
		var x struct {
			Data   map[string]any
			Ticket string
		}
		if err := decode(r, &x); err != nil {
			return nil, err
		}
		return s.S.KeepSiteDraft(r.Context(), actor(r), site(r), r.PathValue("process"), x.Ticket, x.Data)
	})
	h("DELETE /api/me/site/drafts/{process}", func(w W, r R) (any, error) {
		return ok, s.S.DropSiteDraft(r.Context(), actor(r), site(r), r.PathValue("process"))
	})
}

// trackIn is what the calls about one request take, with a code or without.
type trackIn struct {
	Code    string          `json:"code"`
	Work    string          `json:"work"`
	File    string          `json:"file"`
	Data    map[string]any  `json:"data"`
	Purpose string          `json:"purpose"`
	Given   bool            `json:"given"`
	Kind    string          `json:"kind"`
	Text    string          `json:"text"`
	Point   string          `json:"point"`
	Done    bool            `json:"done"`
	Files   []store.FileRef `json:"files"`
}
