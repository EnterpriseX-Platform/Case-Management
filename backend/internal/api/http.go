// Package api exposes the REST API used by the low-code front-end and by
// external systems. All mutating routes use POST/PUT with JSON bodies;
// clients behind WAFs that block PUT may send POST + X-HTTP-Method-Override.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

var httpRequests atomic.Int64

// mostWork is what the plain lists of work hold; POST /api/worklist has pages.
const mostWork = 200

type Server struct {
	S *app.Service
	// Auth resolves the caller. The default trusts X-User / X-Roles headers,
	// which must be set by the identity gateway (IAM / OIDC proxy).
	Auth func(r *http.Request) (app.Actor, error)
	// PublicURL is used to build callback links for external screens.
	PublicURL string
	// DevLogin lists existing accounts on the sign-in page (development
	// header authentication only, never with OIDC).
	DevLogin bool
	// Local turns on the built-in e-mail and password sign-in.
	Local bool
	// OIDCSignIn adds "sign in with <provider>" beside the built-in sign-in.
	OIDCSignIn *OIDCSignIn

	limOnce sync.Once
	lim     *limiter
}

// draftFrom is what a page says of the draft it goes on from: ?on= and ?page=.
func draftFrom(r *http.Request) []app.DraftFrom {
	q := r.URL.Query()
	if !q.Has("on") {
		return nil
	}
	page := q.Get("page")
	if len(page) > 40 {
		page = ""
	}
	return []app.DraftFrom{{On: q.Get("on"), Page: page}}
}

// shown wraps a call that changes a case and returns it: the answer holds
// only what this person may see of the case.
func (s *Server) shown(r *http.Request) func(*store.Case, error) (any, error) {
	return func(c *store.Case, err error) (any, error) {
		if err != nil || c == nil {
			return nil, err
		}
		return s.S.Viewer(actor(r)).Card(r.Context(), c), nil
	}
}

func HeaderAuth(r *http.Request) (app.Actor, error) {
	u := r.Header.Get("X-User")
	if u == "" {
		return app.Actor{}, app.ErrForbidden
	}
	var roles []string
	for _, x := range strings.Split(r.Header.Get("X-Roles"), ",") {
		if x = strings.TrimSpace(x); x != "" {
			roles = append(roles, x)
		}
	}
	name := r.Header.Get("X-User-Name")
	if n, err := url.QueryUnescape(name); err == nil {
		name = n // the web app sends names URL-encoded (header values are ASCII)
	}
	return app.Actor{ID: u, Name: name, Roles: roles}, nil
}

type ctxKey struct{}

func actor(r *http.Request) app.Actor { a, _ := r.Context().Value(ctxKey{}).(app.Actor); return a }

func (s *Server) Handler() http.Handler {
	if s.Auth == nil {
		s.Auth = HeaderAuth
	}
	s.S.BuiltIn = s.Local
	m := http.NewServeMux()
	h := func(pattern string, fn func(w http.ResponseWriter, r *http.Request) (any, error)) {
		m.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			v, err := fn(w, r)
			if err != nil {
				// what somebody tried on one thing, or tried to change, is worth a line;
				// a list a page asks for just in case is not
				if a := actor(r); a.ID != "" && errors.Is(err, app.ErrForbidden) && (r.Method != http.MethodGet || strings.Contains(pattern, "{")) {
					s.S.Refused(r.Context(), a, pattern, r.URL.Path)
				}
				writeErr(w, err)
				return
			}
			if v != nil {
				writeJSON(w, http.StatusOK, outward(s.S.WithIDs(r.Context(), v)))
			}
		})
	}

	h("GET /api/me", func(w http.ResponseWriter, r *http.Request) (any, error) {
		me := struct {
			app.Actor
			UID string `json:"uid,omitempty"`
		}{Actor: actor(r)}
		if !me.Outside {
			if u, err := s.S.S.GetUser(r.Context(), me.ID); err == nil {
				me.UID = u.UID
			}
		}
		return me, nil
	})
	h("GET /api/ids", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.S.IDTable(r.Context(), actor(r)) })
	h("GET /api/user-attributes", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.S.UserAttributes(r.Context()), nil })
	h("PUT /api/user-attributes", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in []store.UserAttribute
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SaveUserAttributes(r.Context(), actor(r), in)
	})
	m.HandleFunc("GET /api/dev/accounts", func(w http.ResponseWriter, r *http.Request) {
		if !s.DevLogin {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not available"})
			return
		}
		us, _ := s.S.S.ListUsers(r.Context())
		out := []map[string]any{}
		for _, u := range us {
			if u.Active && len(out) < 60 {
				out = append(out, map[string]any{"id": u.ID, "uid": u.UID, "name": u.Name, "roles": u.Roles})
			}
		}
		writeJSON(w, http.StatusOK, out)
	})
	h("GET /api/system-roles", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if !actor(r).Has(app.RoleAdmin) {
			return nil, app.ErrForbidden
		}
		return map[string]any{"rights": app.SystemRights, "roles": s.S.SystemRoles(r.Context()), "envAdmin": os.Getenv("CM_ADMIN_ROLES")}, nil
	})
	h("PUT /api/system-roles", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in map[string][]string
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		real, _ := s.Auth(r) // the caller's own sign-in roles
		return s.S.SaveSystemRoles(r.Context(), actor(r), real.Roles, in)
	})

	// work management
	h("GET /api/me/profile", func(w http.ResponseWriter, r *http.Request) (any, error) {
		u, err := s.S.S.GetUser(r.Context(), actor(r).ID)
		if err != nil {
			return &store.UserProfile{ID: actor(r).ID, Name: actor(r).Name, Roles: actor(r).Roles, Active: true}, nil
		}
		return u, nil
	})
	h("PUT /api/me/profile", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var u store.UserProfile
		if err := decode(r, &u); err != nil {
			return nil, err
		}
		u.ID = actor(r).ID
		if err := s.personKeys(r.Context(), &u); err != nil {
			return nil, err
		}
		out, err := s.S.SaveProfile(r.Context(), actor(r), &u)
		if err != nil || strings.EqualFold(strings.TrimSpace(u.Email), out.Email) {
			return out, err
		}
		return s.S.RequestEmailChange(r.Context(), actor(r), u.Email, s.webBase(r)) // used once confirmed
	})
	h("POST /api/me/email/confirm", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Token string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.ConfirmEmailChange(r.Context(), actor(r), in.Token)
	})
	h("GET /api/users", func(w http.ResponseWriter, r *http.Request) (any, error) {
		us, err := s.S.S.ListUsers(r.Context())
		if us == nil {
			us = []*store.UserProfile{}
		}
		same := s.S.SameNames(r.Context(), us) // what tells people of one name apart
		if a := actor(r); !a.Has(app.RoleAdmin) && !a.Has(app.RoleSupervisor) {
			// people pickers only: no roles, attributes or sign-in times
			out := make([]map[string]any, 0, len(us))
			for _, u := range us {
				x := map[string]any{"id": u.ID, "uid": u.UID, "name": u.Name, "active": u.Active}
				if same[u.ID] != "" {
					x["same"] = same[u.ID]
				}
				out = append(out, x)
			}
			return out, err
		}
		type person struct {
			*store.UserProfile
			Same string `json:"same,omitempty"`
		}
		out := make([]person, 0, len(us))
		for _, u := range us {
			out = append(out, person{u, same[u.ID]})
		}
		return out, err
	})
	h("POST /api/users", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if !actor(r).Has(app.RoleAdmin) {
			return nil, app.ErrForbidden
		}
		u := store.UserProfile{Active: true}
		if err := decode(r, &u); err != nil {
			return nil, err
		}
		email := strings.ToLower(strings.TrimSpace(u.Email))
		if a, err := mail.ParseAddress(email); err != nil || a.Address != email {
			return nil, fmt.Errorf("%w: %q is not an e-mail address", app.ErrInvalid, email)
		}
		u.ID, u.Email = email, email
		if err := s.personKeys(r.Context(), &u); err != nil {
			return nil, err
		}
		var out *store.UserProfile
		err := s.S.S.Tx(r.Context(), func(ctx context.Context) (err error) {
			if err := s.S.S.LockDoc(ctx, "user", email); err != nil {
				return err
			}
			_, person := s.S.S.GetUser(ctx, email)
			_, account := s.S.S.GetCredential(ctx, email)
			if person == nil || account == nil {
				return fmt.Errorf("%w: an account with this e-mail already exists", app.ErrConflict)
			}
			for _, err := range []error{person, account} {
				if !errors.Is(err, store.ErrNotFound) {
					return err
				}
			}
			out, err = s.S.SaveProfile(ctx, actor(r), &u)
			return err
		})
		if err != nil {
			return nil, err
		}
		return out, nil
	})
	h("GET /api/role-names", func(w http.ResponseWriter, r *http.Request) (any, error) {
		// role names in use, for sharing and assignment settings
		a := actor(r)
		if !a.Has(app.RoleAdmin) && !a.Has(app.RoleSupervisor) && !a.Has(app.RoleDesigner) && !s.S.AreaAllowed(r.Context(), a, "dashboards", "work") && !s.S.LooksAfterApps(r.Context(), a) {
			return nil, app.ErrForbidden
		}
		return s.S.RoleNames(r.Context())
	})
	h("GET /api/role-titles", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.RoleTitles(r.Context()), nil // the names of roles, for every page that shows one
	})
	h("PUT /api/role-titles", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in map[string]store.Text
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SaveRoleTitles(r.Context(), actor(r), in)
	})
	h("GET /api/role-list", func(w http.ResponseWriter, r *http.Request) (any, error) { // the same with their names, and the roles of apps
		a := actor(r)
		if !a.Has(app.RoleAdmin) && !a.Has(app.RoleSupervisor) && !a.Has(app.RoleDesigner) && !s.S.AreaAllowed(r.Context(), a, "dashboards", "work") && !s.S.LooksAfterApps(r.Context(), a) {
			return nil, app.ErrForbidden
		}
		rs, err := s.S.DoerRoles(r.Context(), "")
		return map[string]any{"roles": rs}, err
	})
	h("GET /api/versions/{id}/doers", func(w http.ResponseWriter, r *http.Request) (any, error) {
		rs, err := s.S.DoersOf(r.Context(), actor(r), r.PathValue("id"))
		return map[string]any{"roles": rs}, err
	})
	h("PUT /api/users/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var u store.UserProfile
		if err := decode(r, &u); err != nil {
			return nil, err
		}
		u.ID = r.PathValue("id")
		if err := s.personKeys(r.Context(), &u); err != nil {
			return nil, err
		}
		return s.S.SaveProfile(r.Context(), actor(r), &u)
	})
	h("GET /api/queues", func(w http.ResponseWriter, r *http.Request) (any, error) {
		qs, err := s.S.S.ListQueues(r.Context())
		out := []*store.Queue{}
		for _, q := range qs {
			if !strings.HasPrefix(q.Key, "_") {
				out = append(out, q)
			}
		}
		return out, err
	})
	h("PUT /api/queues/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var q store.Queue
		if err := decode(r, &q); err != nil {
			return nil, err
		}
		q.Key = r.PathValue("key")
		err := s.S.SaveQueue(r.Context(), actor(r), &q) // gives it its id
		return q, err
	})
	h("DELETE /api/queues/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if !actor(r).Has(app.RoleAdmin) && !actor(r).Has(app.RoleSupervisor) {
			return nil, app.ErrForbidden
		}
		return map[string]any{"ok": true}, s.S.S.DeleteQueue(r.Context(), r.PathValue("key"))
	})
	s.localRoutes(m, h)
	s.oidcRoutes(m)
	s.platformRoutes(m, h)
	s.runtimeRoutes(m, h)
	s.identityRoutes(m, h)
	h("GET /api/theme", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.S.ThemeNow(r.Context()), nil })
	h("GET /api/mail", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.S.MailPage(r.Context(), actor(r)) })
	h("PUT /api/mail", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.MailSettings
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SaveMail(r.Context(), actor(r), in)
	})
	h("POST /api/mail/try", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Kind, Lang string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		to, err := s.S.TryMail(r.Context(), actor(r), in.Kind, in.Lang)
		return map[string]string{"to": to}, err
	})
	h("GET /api/apps/{key}/manifest", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.AppManifest(r.Context(), actor(r), r.PathValue("key"))
	})
	h("GET /api/evidence", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Evidence(r.Context(), actor(r))
	})
	h("PUT /api/evidence", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.EvidenceAnswer
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.AnswerEvidence(r.Context(), actor(r), in)
	})
	h("POST /api/evidence/list", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if !actor(r).Has(app.RoleAdmin) {
			return nil, app.ErrForbidden
		}
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 5<<20))
		if err != nil {
			return nil, fmt.Errorf("%w: the file is larger than 5 MB", app.ErrInvalid)
		}
		rows, err := importer.Rows(r.URL.Query().Get("name"), b)
		if err != nil {
			return nil, err
		}
		n, err := s.S.SaveEvidenceList(r.Context(), actor(r), rows)
		return map[string]int{"rows": n}, err
	})
	m.HandleFunc("GET /api/evidence/export", func(w http.ResponseWriter, r *http.Request) {
		f, err := s.S.ExportEvidence(r.Context(), actor(r))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeFile(w, f)
	})
	h("GET /api/theme/times", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.ThemeTimes(r.Context(), actor(r))
	})
	h("PUT /api/theme/times", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var t []store.TimedTheme
		if err := decode(r, &t); err != nil {
			return nil, err
		}
		return s.S.SaveThemeTimes(r.Context(), actor(r), t)
	})
	h("PUT /api/theme/portal", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var t *store.Theme
		if err := decode(r, &t); err != nil {
			return nil, err
		}
		return s.S.SavePortalLook(r.Context(), actor(r), t)
	})
	h("GET /api/looks", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Looks(r.Context(), actor(r))
	})
	h("POST /api/looks", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Name  string      `json:"name"`
			Theme store.Theme `json:"theme"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.KeepLook(r.Context(), actor(r), in.Name, in.Theme)
	})
	h("DELETE /api/looks/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return nil, s.S.DropLook(r.Context(), actor(r), r.PathValue("id"))
	})
	h("PUT /api/theme", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var t store.Theme
		if err := decode(r, &t); err != nil {
			return nil, err
		}
		return s.S.SaveTheme(r.Context(), actor(r), &t)
	})
	s.fileRoutes(m, h)
	s.appRoutes(m, h)
	s.newsRoutes(h)
	s.formRoutes(h)
	s.listRoutes(m, h)
	s.startRoutes(h)
	s.caseListRoutes(h)
	s.flowRoutes(h)
	s.extraRoutes(h)
	s.clockRoutes(h)
	s.privacyRoutes(h)
	s.publicRoutes(m, h)
	s.siteRoutes(m, h)
	s.adminRoutes(m, h)
	s.starterRoutes(m, h)
	s.specRoutes(m, h)
	s.specImportRoutes(m, h)
	s.sourceRoutes(h)
	s.recordRoutes(h)
	h("GET /api/settings", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.GeneralSettings(r.Context())
	})
	h("PUT /api/settings", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.GeneralSettings
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SaveSettings(r.Context(), actor(r), in)
	})
	h("GET /api/notifications", func(w http.ResponseWriter, r *http.Request) (any, error) {
		ns, err := s.S.S.ListNotifications(r.Context(), actor(r).ID, 50)
		if err != nil {
			return nil, err
		}
		return s.S.Notices(r.Context(), ns), nil
	})
	h("POST /api/notifications/read", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			IDs []string `json:"ids"`
		}
		_ = decode(r, &in)
		return map[string]any{"ok": true}, s.S.S.MarkNotificationsRead(r.Context(), actor(r).ID, in.IDs)
	})
	h("POST /api/work/next", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.S.NextWork(r.Context(), actor(r)) })
	h("POST /api/work/bulk", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			IDs    []string `json:"ids"`
			Op     string   `json:"op"`
			Target string   `json:"target"`
			Amount int      `json:"amount"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		if in.Op == "reassign" { // the target of others is a queue or a role
			if err := s.S.Keys(r.Context(), store.KindUser, &in.Target); err != nil {
				return nil, err
			}
		}
		n, err := s.S.Bulk(r.Context(), actor(r), in.IDs, in.Op, in.Target, in.Amount)
		return map[string]any{"updated": n}, err
	})

	// case types & versions
	h("GET /api/processes", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.S.Processes(r.Context()) })
	h("POST /api/processes", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var p store.ProcessDef
		if err := decode(r, &p); err != nil {
			return nil, err
		}
		if err := app.NewKey(strings.ToLower(p.Key)); err != nil {
			return nil, err
		}
		return s.S.CreateProcess(r.Context(), actor(r), p)
	})
	h("PUT /api/processes/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var p store.ProcessDef
		if err := decode(r, &p); err != nil {
			return nil, err
		}
		return s.S.UpdateProcess(r.Context(), actor(r), r.PathValue("key"), p)
	})
	h("GET /api/processes/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.S.GetProcess(r.Context(), r.PathValue("key"))
	})
	h("GET /api/processes/{key}/versions", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.S.ListVersions(r.Context(), r.PathValue("key"))
	})
	h("POST /api/processes/{key}/versions", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			BPMN       string `json:"bpmn"`
			Note       string `json:"note"`
			FiscalYear int    `json:"fiscalYear"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		v, warn, err := s.S.CreateDraft(r.Context(), actor(r), r.PathValue("key"), in.BPMN, in.Note, in.FiscalYear)
		return map[string]any{"version": v, "warnings": warn}, err
	})
	h("GET /api/versions/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.VersionOf(r.Context(), r.PathValue("id"))
	})
	h("PUT /api/versions/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			BPMN       string `json:"bpmn"`
			Note       string `json:"note"`
			FiscalYear int    `json:"fiscalYear"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		v, warn, err := s.S.UpdateDraft(r.Context(), actor(r), r.PathValue("id"), in.BPMN, in.FiscalYear, in.Note)
		return map[string]any{"version": v, "warnings": warn}, err
	})
	h("POST /api/versions/{id}/{action}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		a := r.PathValue("action")
		if a == "clone" {
			var in struct {
				FiscalYear int `json:"fiscalYear"`
			}
			_ = decode(r, &in)
			return s.S.Clone(r.Context(), actor(r), r.PathValue("id"), in.FiscalYear)
		}
		return s.S.Transition(r.Context(), actor(r), r.PathValue("id"), a)
	})
	h("GET /api/versions/{id}/problems", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.VersionProblems(r.Context(), actor(r), r.PathValue("id"))
	})
	h("GET /api/versions/{id}/diff", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.DiffFor(r.Context(), actor(r), r.PathValue("id"), r.URL.Query().Get("to"))
	})
	h("GET /api/versions/{id}/model", func(w http.ResponseWriter, r *http.Request) (any, error) {
		v, err := s.S.VersionOf(r.Context(), r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		return v.Model.Normalized(), nil
	})
	h("PUT /api/versions/{id}/model", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var m store.CaseModel
		if err := decode(r, &m); err != nil {
			return nil, err
		}
		v, err := s.S.PutModel(r.Context(), actor(r), r.PathValue("id"), &m)
		if err != nil {
			return nil, err
		}
		return v.Model.Normalized(), nil
	})
	h("POST /api/cases/{id}/actions/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in map[string]any
		_ = decode(r, &in)
		if in == nil {
			in = map[string]any{}
		}
		return s.shown(r)(s.S.RunAction(r.Context(), actor(r), r.PathValue("id"), r.PathValue("key"), in))
	})
	h("POST /api/cases/{id}/related", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Other string `json:"other"`
			Link  bool   `json:"link"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		other := in.Other
		if c, err := s.S.S.GetCase(r.Context(), other); err != nil { // allow case number
			if cs, err := s.S.S.FindCases(r.Context(), store.CaseFilter{Number: strings.TrimSpace(other), Limit: 1}); err != nil {
				return nil, err
			} else if len(cs) == 1 {
				other = cs[0].ID
			}
		} else {
			other = c.ID
		}
		return map[string]any{"ok": true}, s.S.Relate(r.Context(), actor(r), r.PathValue("id"), other, in.Link)
	})
	h("GET /api/versions/{id}/lifecycle", func(w http.ResponseWriter, r *http.Request) (any, error) {
		v, err := s.S.S.GetVersion(r.Context(), r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		if v.Model == nil || v.Model.Lifecycle == nil {
			return map[string]any{"stages": []any{}}, nil
		}
		return v.Model.Lifecycle, nil
	})
	h("PUT /api/versions/{id}/lifecycle", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var l store.Lifecycle
		if err := decode(r, &l); err != nil {
			return nil, err
		}
		v, warn, err := s.S.SaveLifecycle(r.Context(), actor(r), r.PathValue("id"), &l)
		return map[string]any{"version": v, "warnings": warn}, err
	})
	h("POST /api/versions/{id}/decisions/{key}/test", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in map[string]any
		_ = decode(r, &in)
		return s.S.TestDecision(r.Context(), actor(r), r.PathValue("id"), r.PathValue("key"), in)
	})
	h("POST /api/connectors/test", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Connector store.Connector `json:"connector"`
			Vars      map[string]any  `json:"vars"`
			Version   string          `json:"version"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.TestConnector(r.Context(), actor(r), in.Version, &in.Connector, in.Vars)
	})
	m.HandleFunc("GET /api/processes/{key}/export", func(w http.ResponseWriter, r *http.Request) {
		if !actor(r).Has(app.RoleDesigner) && !actor(r).Has(app.RoleAdmin) {
			writeErr(w, app.ErrForbidden)
			return
		}
		vid := r.URL.Query().Get("version")
		if vid == "" {
			if vs, err := s.S.S.ListVersions(r.Context(), r.PathValue("key")); err == nil && len(vs) > 0 {
				vid = vs[0].ID
			}
		}
		b, name, err := s.S.ExportApp(r.Context(), r.PathValue("key"), vid)
		if err != nil {
			writeErr(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		w.Write(b)
	})
	h("GET /api/versions/{id}/steps", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Steps(r.Context(), r.PathValue("id"))
	})
	h("PUT /api/versions/{id}/bindings", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in []store.Binding
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		if err := s.S.PutBindings(r.Context(), actor(r), r.PathValue("id"), in); err != nil {
			return nil, err
		}
		return s.S.Steps(r.Context(), r.PathValue("id"))
	})
	h("POST /api/validate/bpmn", func(w http.ResponseWriter, r *http.Request) (any, error) {
		b, err := io.ReadAll(io.LimitReader(r.Body, 10<<20))
		if err != nil {
			return nil, err
		}
		p, warn, err := app.ValidateBPMN(string(b))
		if err != nil {
			return nil, err
		}
		return map[string]any{"process": p.ID, "nodes": len(p.Nodes), "warnings": warn}, nil
	})
	h("POST /api/migrations", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.MigrationRequest
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.Migrate(r.Context(), actor(r), in)
	})

	// low-code artefacts
	h("GET /api/forms", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.S.Forms(r.Context()) })
	h("GET /api/forms/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.S.GetForm(r.Context(), r.PathValue("key"))
	})
	h("PUT /api/forms/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var f store.Form
		if err := decode(r, &f); err != nil {
			return nil, err
		}
		f.Key = r.PathValue("key")
		return s.S.PutForm(r.Context(), actor(r), f)
	})
	h("GET /api/screens", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.ScreenList(r.Context(), actor(r))
	})
	h("GET /api/screens/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Screen(r.Context(), actor(r), r.PathValue("key"))
	})
	h("PUT /api/screens/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var sc store.Screen
		if err := decode(r, &sc); err != nil {
			return nil, err
		}
		sc.Key = r.PathValue("key")
		return s.S.SaveScreen(r.Context(), actor(r), sc)
	})
	h("GET /api/screens/{key}/versions", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.KeptVersions(r.Context(), actor(r), "screen", r.PathValue("key"))
	})
	h("POST /api/screens/{key}/back", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Rev, To int }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.BackScreen(r.Context(), actor(r), r.PathValue("key"), in.Rev, in.To)
	})
	h("GET /api/uses/{kind}/{key}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Uses(r.Context(), actor(r), r.PathValue("kind"), r.PathValue("key"))
	})
	h("GET /api/cases/{id}/page", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.CasePage(r.Context(), actor(r), r.PathValue("id"))
	})

	// cases
	h("GET /api/cases", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		lim, _ := strconv.Atoi(q.Get("limit"))
		fy, _ := strconv.Atoi(q.Get("fiscalYear"))
		tests := q.Get("test") == "1"
		f := store.CaseFilter{ProcessKey: q.Get("process"), VersionID: q.Get("version"), Status: q.Get("status"), Stage: q.Get("stage"), FiscalYear: fy, Test: &tests, Limit: lim}
		if q.Get("mine") == "1" {
			f.CreatedBy = actor(r).ID
		}
		var l *app.CaseList
		var err error
		if q.Get("pick") == "1" { // for a form field
			l, err = s.S.Choosable(r.Context(), actor(r), f.ProcessKey)
		} else {
			l, err = s.S.Cases(r.Context(), actor(r), f, q.Get("before"))
		}
		if err != nil {
			return nil, err
		}
		if l.More { // never cut the list without saying so
			w.Header().Set("X-More", "1")
		}
		return s.S.CaseRows(r.Context(), actor(r), l.Cases)
	})
	h("POST /api/cases", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.StartInput
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		if err := s.S.Keys(r.Context(), store.KindProcess, &in.ProcessKey); err != nil {
			return nil, err
		}
		in.Once = strings.TrimSpace(r.Header.Get("Idempotency-Key"))
		return s.shown(r)(s.S.StartCase(r.Context(), actor(r), in))
	})
	h("GET /api/cases/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		ctx := r.Context()
		c, err := s.S.S.GetCase(ctx, r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		acc := s.S.Access(ctx, actor(r), c)
		if !acc.Can("view") {
			return nil, app.ErrForbidden
		}
		if err := s.S.Viewed(ctx, actor(r), c); err != nil {
			return nil, err
		}
		var fv app.FieldView
		c.Instance.Vars, fv = s.S.RedactVars(ctx, actor(r), c, c.Instance.Vars, "")
		c.Instance.Vars, fv = s.S.PointsAway(ctx, actor(r), c, c.Instance.Vars, fv)
		work, _ := s.S.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID})
		unknown, err := s.S.Unknown(ctx, actor(r), c)
		if err != nil {
			return nil, err
		}
		work = slices.DeleteFunc(work, func(w *store.Work) bool { return unknown[w.ID] })
		for i, wk := range work { // an unfinished answer is only for who is writing it
			if wk.Draft != nil && wk.Assignee != actor(r).ID {
				x := *wk
				x.DropDraft()
				work[i] = &x
			}
		}
		audit := s.S.CaseAudit(ctx, actor(r), c, fv, 200)
		v, _ := s.S.S.GetVersion(ctx, c.VersionID)
		if v != nil && v.Model != nil && len(fv.Hidden) > 0 { // hidden fields are not listed either
			vc, mc := *v, *v.Model
			mc.Data = nil
			for _, f := range v.Model.Data {
				if !fv.Hidden[f.Key] {
					mc.Data = append(mc.Data, f)
				}
			}
			vc.Model = &mc
			v = &vc
		}
		parent, kids, related, err := s.S.LinkedCases(ctx, actor(r), c)
		if err != nil {
			return nil, err
		}
		ev, _ := s.S.EventsFor(ctx, actor(r), c, fv)
		for _, e := range ev {
			c.Instance.History = append(c.Instance.History, engine.HistoryEntry{At: e.At, Node: e.Node, Event: e.Type, Token: e.Token, By: e.By})
		}
		inc, _ := s.S.S.ListIncidents(ctx, "", c.ID)
		stages, actions, missing := s.S.CaseOverview(ctx, actor(r), c)
		ids := []string{c.CreatedBy, c.Opener}
		for _, x := range c.Reopened {
			ids = append(ids, x.By)
		}
		for _, a := range audit {
			ids = append(ids, a.Actor)
			if to, ok := a.Data["to"].(string); ok && a.Action == "extra.add" { // whom the task was given to then
				ids = append(ids, to)
			}
		}
		for _, wk := range work {
			ids = append(ids, wk.Assignee)
		}
		fields := s.S.ShownFields(ctx, v, c.Instance.Vars)
		if len(fv.Hidden) > 0 {
			kept := fields[:0:0]
			for _, f := range fields {
				if !fv.Hidden[f.Key] {
					kept = append(kept, f)
				}
			}
			fields = kept
		}
		copies, err := s.S.Copies(ctx, actor(r), c.ID)
		if err != nil {
			return nil, err
		}
		for i, f := range fields {
			fields[i] = f.In(langCookie(r))
		}
		fields = s.S.NamedFields(ctx, c, c.Instance.Vars, fields)
		c.Labels = nil
		repeats := s.S.CaseRepeats(ctx, c, fv)
		roles := s.S.CaseWords(ctx, v, audit, ev, work)
		head, err := s.S.CaseHead(ctx, actor(r), c, v, c.Instance.Vars, fv)
		if err != nil {
			return nil, err
		}
		tabs, anyTab := s.S.CaseTabs(ctx, actor(r), c, v)
		scores := s.S.CaseScores(ctx, actor(r), c, fv)
		if head != nil || tabs != nil { // they name fields and roles; the page has what is left of them
			vc, mc := *v, *v.Model
			mc.Head, mc.Tabs, vc.Model = nil, nil, &mc
			v = &vc
		}
		return map[string]any{"copies": len(copies), "waits": s.S.CaseWaits(ctx, c), "talk": s.S.TalkCount(ctx, actor(r), c), "scores": scores, "head": head, "tabs": tabs, "anyTab": anyTab, "case": c, "work": work, "audit": audit, "version": v, "children": kids, "incidents": inc,
			"fields": fields, "roles": roles, "people": s.S.People(ctx, ids...),
			"stages": stages, "actions": actions, "missing": missing, "related": related, "parent": parent, "events": ev,
			"can": s.S.CanDo(ctx, actor(r), c), "repeats": repeats, "mine": s.S.WorkableBy(ctx, actor(r), work), "public": s.S.PublicOf(ctx, c)}, nil
	})
	h("POST /api/cases/{id}/cancel", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Reason string }
		_ = decode(r, &in)
		return s.shown(r)(s.S.Cancel(r.Context(), actor(r), r.PathValue("id"), in.Reason))
	})
	h("POST /api/cases/{id}/move", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Token, Node, To, Reason string } // Node: the step it was seen at
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.shown(r)(s.S.Move(r.Context(), actor(r), r.PathValue("id"), in.Token, in.To, in.Reason, in.Node))
	})

	// work
	h("GET /api/work", func(w http.ResponseWriter, r *http.Request) (any, error) {
		ws, err := s.S.Inbox(r.Context(), actor(r), r.URL.Query().Get("all") == "1")
		return ws[:min(len(ws), mostWork)], err
	})
	h("POST /api/worklist", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.WorkAsk
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.WorkList(r.Context(), actor(r), in)
	})
	// work list with selected case data fields, for saved views
	h("GET /api/worklist", func(w http.ResponseWriter, r *http.Request) (any, error) {
		ws, err := s.S.Inbox(r.Context(), actor(r), r.URL.Query().Get("all") == "1")
		if r.URL.Query().Get("held") == "1" { // what colleagues are working on
			ws, err = s.S.Held(r.Context(), actor(r))
		}
		if err != nil {
			return nil, err
		}
		var fields []string
		for _, f := range strings.Split(r.URL.Query().Get("fields"), ",") {
			if f = strings.TrimSpace(f); f != "" {
				fields = append(fields, f)
			}
		}
		return s.S.WithCaseData(r.Context(), actor(r), ws[:min(len(ws), mostWork)], fields), nil
	})
	h("GET /api/work/fields", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.S.WorkFields(r.Context()) })
	h("GET /api/views", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.S.Views(r.Context(), actor(r)) })
	h("PUT /api/views/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var v store.WorkView
		if err := decode(r, &v); err != nil {
			return nil, err
		}
		v.ID = ""
		if id := r.PathValue("id"); id != "new" {
			v.ID = id
		}
		return s.S.SaveView(r.Context(), actor(r), &v)
	})
	h("DELETE /api/views/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, s.S.DeleteView(r.Context(), actor(r), r.PathValue("id"))
	})
	h("GET /api/work/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		ctx := r.Context()
		wk, c, can, take, err := s.S.OpenWork(ctx, actor(r), r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		if err := s.S.Viewed(ctx, actor(r), c); err != nil {
			return nil, err
		}
		out := map[string]any{"work": wk, "canTake": take}
		if at := s.S.SendBy(ctx, wk, c); at != nil {
			out["sendBy"] = at
		}
		var form *store.Form
		if wk.FormKey != "" {
			form, _ = s.S.FormOf(ctx, app.AskedOn(wk, c).VersionID, wk.FormKey)
			out["form"] = form
		}
		if wk.ScreenKey != "" {
			out["screen"], _ = s.S.Layout(ctx, actor(r), wk.App, wk.ScreenKey)
		}
		var hidden map[string]bool
		{
			vars, fv := s.S.RedactVars(ctx, actor(r), app.AskedOn(wk, c), c.Instance.Vars, wk.FormKey)
			vars, fv = s.S.PointsAway(ctx, actor(r), c, vars, fv)
			out["vars"], hidden = vars, fv.Hidden
			out["can"] = s.S.CanDo(ctx, actor(r), c)
			if x := s.S.CaseRepeats(ctx, c, fv); len(x) > 0 {
				out["repeats"] = x
			}
			if v, err := s.S.S.GetVersion(ctx, c.VersionID); err == nil {
				var fields []store.DataField
				for _, f := range s.S.ShownFields(ctx, v, c.Instance.Vars) {
					if !fv.Hidden[f.Key] {
						fields = append(fields, f.In(langCookie(r)))
					}
				}
				out["fields"] = s.S.NamedFields(ctx, c, vars, fields)
				if form != nil {
					out["rules"] = app.RulesFor(v.Model, func(k string) bool { return !fv.Hidden[k] && !fv.Masked[k] })
				}
			}
			if form != nil {
				out["form"] = s.S.NamedForm(ctx, c, vars, app.RedactForm(form, fv))
			}
		}
		if wk.Extra != nil { // no step of the flow: nothing of what follows is for it
			out["extra"], err = s.S.ExtraOn(ctx, actor(r), wk, c)
			return out, err
		}
		if held, err := s.S.HeldBy(ctx, actor(r), wk, c); err != nil {
			return nil, err
		} else if len(held) > 0 {
			out["heldBy"] = held
		}
		if back, group := s.S.WorkExtras(ctx, actor(r), wk, c, hidden); can || group != nil {
			out["group"] = group
			if can {
				out["sendBack"] = back
			}
		}
		if err := s.flowWork(ctx, actor(r), wk, c, can, out); err != nil {
			return nil, err
		}
		// the link completes the step: only for who may do it. It would outlive the
		// secret of another system, which can complete the step itself.
		if wk.UI == engine.UIExternal && can && !actor(r).External() {
			out["callback"] = strings.TrimRight(s.PublicURL, "/") + s.S.APIPath(r.Context()) + "/api/callback/" + wk.ID + "?token=" + s.S.CallbackToken(wk.ID)
		}
		return out, nil
	})
	h("POST /api/work/{id}/claim", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Claim(r.Context(), actor(r), r.PathValue("id"))
	})
	h("POST /api/work/{id}/send-back", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			To, Reason string
			Points     []app.Point
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.shown(r)(s.S.SendBack(r.Context(), actor(r), r.PathValue("id"), in.To, in.Reason, in.Points...))
	})
	h("POST /api/work/{id}/take", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.TakeOver(r.Context(), actor(r), r.PathValue("id"))
	})
	h("POST /api/work/{id}/release", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Release(r.Context(), actor(r), r.PathValue("id"))
	})
	h("POST /api/work/{id}/reassign", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Assignee, Role string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		if err := s.S.Keys(r.Context(), store.KindUser, &in.Assignee); err != nil {
			return nil, err
		}
		return s.S.Reassign(r.Context(), actor(r), r.PathValue("id"), in.Assignee, in.Role)
	})
	h("PUT /api/work/{id}/draft", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in map[string]any
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SaveDraft(r.Context(), actor(r), r.PathValue("id"), in, draftFrom(r)...)
	})
	h("POST /api/work/{id}/draft", func(w http.ResponseWriter, r *http.Request) (any, error) { // for clients that cannot send PUT
		var in map[string]any
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SaveDraft(r.Context(), actor(r), r.PathValue("id"), in, draftFrom(r)...)
	})
	h("POST /api/work/{id}/confirm-code", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"sent": true}, s.S.ConfirmCode(r.Context(), actor(r), r.PathValue("id"))
	})
	h("POST /api/work/{id}/confirm", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Password, Code string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		t, err := s.S.Confirm(r.Context(), actor(r), r.PathValue("id"), in.Password, in.Code, s.clientInfo(r))
		if err != nil {
			return nil, err
		}
		return map[string]string{"ticket": t}, nil
	})
	h("POST /api/work/{id}/complete", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in map[string]any
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.shown(r)(s.S.Complete(app.WithConfirm(r.Context(), r.Header.Get("X-Confirm")), actor(r), r.PathValue("id"), in, draftFrom(r)...))
	})

	// events
	h("GET /api/dashboards", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Dashboards(r.Context(), actor(r))
	})
	h("GET /api/dashboards/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Dashboard(r.Context(), actor(r), r.PathValue("id"))
	})
	h("PUT /api/dashboards/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var d store.Dashboard
		if err := decode(r, &d); err != nil {
			return nil, err
		}
		d.ID = ""
		if id := r.PathValue("id"); id != "new" {
			d.ID = id
		}
		return s.S.SaveDashboard(r.Context(), actor(r), &d)
	})
	h("DELETE /api/dashboards/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, s.S.DeleteDashboard(r.Context(), actor(r), r.PathValue("id"))
	})
	h("GET /api/dashboards/{id}/versions", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.KeptVersions(r.Context(), actor(r), "dashboard", r.PathValue("id"))
	})
	h("POST /api/dashboards/{id}/back", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Rev, To int }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.BackDashboard(r.Context(), actor(r), r.PathValue("id"), in.Rev, in.To)
	})
	h("POST /api/dashboards/{id}/draft", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.DashStep
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.DraftStep(r.Context(), actor(r), r.PathValue("id"), in)
	})
	h("POST /api/dashboards/{id}/report", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, s.S.SendReportNow(r.Context(), actor(r), r.PathValue("id"))
	})
	s.exportRoutes(h)
	s.dashRoutes(h)
	s.reportRoutes(h)
	s.documentRoutes(h)
	s.datasetRoutes(h)
	s.activityRoutes(h)
	h("POST /api/dashboards/query", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Widget store.Widget
			Filter app.DashFilter
			Drill  *app.Drill
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		types := []*string{&in.Widget.Process, &in.Filter.Process}
		for i := range in.Widget.Measures {
			types = append(types, &in.Widget.Measures[i].Process)
		}
		if err := s.S.Keys(r.Context(), store.KindProcess, types...); err != nil {
			return nil, err
		}
		if in.Drill != nil {
			return s.S.DrillDown(r.Context(), actor(r), in.Widget, in.Filter, *in.Drill)
		}
		return s.S.Query(r.Context(), actor(r), in.Widget, in.Filter)
	})
	h("GET /api/dashboards/fields", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.DashboardFields(r.Context(), actor(r))
	})
	// event log: Explore, panels, alert rules
	tq := func(r *http.Request, k string) time.Time {
		t, _ := time.Parse(time.RFC3339Nano, r.URL.Query().Get(k))
		return t
	}
	h("POST /api/logs/query", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.LogRequest
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.QueryLogs(r.Context(), actor(r), in)
	})
	h("POST /api/logs/parse", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Query string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return app.ParseLogQuery(in.Query)
	})
	h("GET /api/logs/labels", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.LabelsFor(r.Context(), actor(r), r.URL.Query().Get("source"), tq(r, "from"), tq(r, "to"), r.URL.Query().Get("selector"))
	})
	h("GET /api/logs/variable", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.VariableValues(r.Context(), actor(r), r.URL.Query().Get("query"), tq(r, "from"), tq(r, "to"))
	})
	h("GET /api/logs/context", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		n, _ := strconv.Atoi(q.Get("n"))
		return s.S.LogContext(r.Context(), actor(r), tq(r, "at"), q.Get("key"), q.Get("value"), n, n)
	})
	h("GET /api/observability", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Observability(r.Context(), actor(r))
	})
	h("PUT /api/observability", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in store.Observability
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SaveObservability(r.Context(), actor(r), &in)
	})
	h("GET /api/logs/sources", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.SourceList(r.Context(), actor(r)), nil
	})
	h("PUT /api/logs/sources", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in []store.LogSource
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SaveSources(r.Context(), actor(r), in)
	})
	h("POST /api/logs/sources/test", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in store.LogSource
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.TestSource(r.Context(), actor(r), in)
	})
	h("GET /api/alerts", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.AlertRules(r.Context(), actor(r))
	})
	h("PUT /api/alerts/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in store.AlertRule
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		if id := r.PathValue("id"); id != "new" {
			in.ID = id
		}
		return s.S.SaveAlertRule(r.Context(), actor(r), in)
	})
	h("DELETE /api/alerts/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, s.S.DeleteAlertRule(r.Context(), actor(r), r.PathValue("id"))
	})
	h("POST /api/alerts/preview", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in store.AlertRule
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		firing, v, labels, nodata, err := s.S.PreviewRule(r.Context(), actor(r), in)
		if errors.Is(err, app.ErrForbidden) {
			return nil, err
		} else if err != nil {
			return nil, fmt.Errorf("%w: %v", app.ErrInvalid, err)
		}
		return map[string]any{"firing": firing, "value": v, "labels": labels, "noData": nodata}, nil
	})
	h("PUT /api/alerts-contacts", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in []store.Contact
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SaveContacts(r.Context(), actor(r), in)
	})
	h("PUT /api/alerts-silences", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in []store.Silence
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SaveSilences(r.Context(), actor(r), in)
	})
	h("GET /api/me/access", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.S.MyAccess(r.Context(), actor(r)) })
	h("PUT /api/versions/{id}/field-access", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in map[string]app.FieldAccess
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SetFieldAccess(r.Context(), actor(r), r.PathValue("id"), in)
	})
	h("GET /api/access", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.AccessPolicies(r.Context(), actor(r))
	})
	h("PUT /api/access/{role}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var p store.AccessPolicy
		if err := decode(r, &p); err != nil {
			return nil, err
		}
		p.Role = r.PathValue("role")
		return s.S.SaveAccessPolicy(r.Context(), actor(r), &p)
	})
	h("DELETE /api/access/{role}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, s.S.DeleteAccessPolicy(r.Context(), actor(r), r.PathValue("role"))
	})
	h("GET /api/assign-rules", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.AssignRules(r.Context(), actor(r))
	})
	h("PUT /api/assign-rules/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var ar store.AssignRule
		if err := decode(r, &ar); err != nil {
			return nil, err
		}
		ar.ID = ""
		if id := r.PathValue("id"); id != "new" {
			ar.ID = id
		}
		return s.S.SaveAssignRule(r.Context(), actor(r), &ar)
	})
	h("DELETE /api/assign-rules/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, s.S.DeleteAssignRule(r.Context(), actor(r), r.PathValue("id"))
	})
	h("POST /api/assign-rules/order", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ IDs []string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		for i := range in.IDs {
			if err := s.S.Keys(r.Context(), store.KindAssignRule, &in.IDs[i]); err != nil {
				return nil, err
			}
		}
		return map[string]bool{"ok": true}, s.S.OrderAssignRules(r.Context(), actor(r), in.IDs)
	})
	h("POST /api/assign-rules/preview", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			CaseType, Step, Stage, Role string
			Data                        map[string]any
			Rules                       []*store.AssignRule
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		if err := s.S.Keys(r.Context(), store.KindProcess, &in.CaseType); err != nil {
			return nil, err
		}
		return s.S.PreviewAssign(r.Context(), actor(r), in.CaseType, in.Step, in.Stage, in.Role, in.Data, in.Rules)
	})
	h("GET /api/work/steps", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.S.WorkSteps(r.Context()) })
	h("GET /api/webhooks", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.S.Webhooks(r.Context(), actor(r)) })
	h("PUT /api/webhooks/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var hk store.Webhook
		if err := decode(r, &hk); err != nil {
			return nil, err
		}
		hk.ID = ""
		if id := r.PathValue("id"); id != "new" {
			hk.ID = id
		}
		return s.S.SaveWebhook(r.Context(), actor(r), &hk)
	})
	h("DELETE /api/webhooks/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, s.S.DeleteWebhook(r.Context(), actor(r), r.PathValue("id"))
	})
	h("POST /api/webhooks/{id}/test", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"queued": true}, s.S.TestWebhook(r.Context(), actor(r), r.PathValue("id"))
	})
	h("GET /api/deliveries", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Deliveries(r.Context(), actor(r), r.URL.Query().Get("status"))
	})
	h("GET /api/extensions", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]any{"events": app.EventTypes, "actions": app.Actions()}, nil
	})
	// Inbound message from another system, signed with CM_SECRET_INBOUND_<NAME>
	// (CM_SECRET_<ORGANISATION>__INBOUND_<NAME> outside the home organisation):
	//   X-CM-Timestamp: unix seconds, X-CM-Signature: sha256=hex(HMAC(secret, ts + "." + body))
	//   body: {"caseId"?, "correlationKey"?, "vars"?}
	m.HandleFunc("POST /api/inbound/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			writeErr(w, err)
			return
		}
		secret := s.S.SecretValue(r.Context(), "inbound_"+name)
		if !app.VerifySignature(secret, r.Header.Get("X-CM-Timestamp"), r.Header.Get("X-CM-Signature"), body, time.Now()) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "bad or missing signature"})
			return
		}
		var in struct {
			CaseID, CorrelationKey string
			Vars                   map[string]any
		}
		if err := json.Unmarshal(body, &in); err != nil {
			writeErr(w, fmt.Errorf("%w: body is not JSON", app.ErrInvalid))
			return
		}
		n, err := s.S.Message(r.Context(), app.SystemActor("inbound:"+name, app.RoleSupervisor), in.CaseID, name, in.CorrelationKey, in.Vars)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"matched": n})
	})
	h("POST /api/messages", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Name, CaseID, CorrelationKey string
			Vars                         map[string]any
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		n, err := s.S.Message(r.Context(), actor(r), in.CaseID, in.Name, in.CorrelationKey, in.Vars)
		return map[string]any{"matched": n}, err
	})
	h("POST /api/signals", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Name string
			Vars map[string]any
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, s.S.Signal(r.Context(), actor(r), in.Name, in.Vars)
	})

	// import
	h("GET /api/imports", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if by := actor(r); !by.Has(app.RoleAdmin) && !by.Has(app.RoleDesigner) {
			return nil, app.ErrForbidden
		}
		return s.S.S.ListImports(r.Context())
	})
	h("POST /api/imports", func(w http.ResponseWriter, r *http.Request) (any, error) {
		by := actor(r)
		if !by.Has(app.RoleAdmin) && !by.Has(app.RoleDesigner) {
			return nil, app.ErrForbidden
		}
		if err := r.ParseMultipartForm(50 << 20); err != nil {
			return nil, err
		}
		f, hdr, err := r.FormFile("file")
		if err != nil {
			return nil, err
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, 50<<20))
		if err != nil {
			return nil, err
		}
		fy, _ := strconv.Atoi(r.FormValue("fiscalYear"))
		process := r.FormValue("processKey")
		if err := s.S.Keys(r.Context(), store.KindProcess, &process); err != nil {
			return nil, err
		}
		b, err := importer.Parse(hdr.Filename, data, importer.Options{Kind: r.FormValue("kind"),
			ProcessKey: process, Name: r.FormValue("name"), FiscalYear: fy})
		if err != nil {
			return nil, err
		}
		if r.FormValue("commit") != "1" {
			return map[string]any{"preview": true, "summary": b.Summary(), "warnings": b.Warnings, "bundle": b}, nil
		}
		return importer.Commit(r.Context(), s.S, by, b, hdr.Filename)
	})

	// supervisor dashboard
	h("GET /api/dashboard", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.dashboard(r.Context(), r) })
	h("GET /api/audit", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q, err := auditQuery(r)
		if err != nil {
			return nil, err
		}
		return s.S.SearchAudit(r.Context(), actor(r), q)
	})
	h("GET /api/audit/export", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q, err := auditQuery(r)
		if err != nil {
			return nil, err
		}
		f, err := s.S.ExportAudit(r.Context(), actor(r), q)
		if err != nil {
			return nil, err
		}
		writeFile(w, f)
		return nil, nil
	})
	h("GET /api/audit/check", func(w http.ResponseWriter, r *http.Request) (any, error) {
		c, err := s.S.LastAuditCheck(r.Context(), actor(r))
		return map[string]any{"last": c}, err
	})
	h("GET /api/traffic", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q, err := trafficQuery(r)
		if err != nil {
			return nil, err
		}
		return s.S.SearchTraffic(r.Context(), actor(r), q)
	})
	h("GET /api/traffic/export", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q, err := trafficQuery(r)
		if err != nil {
			return nil, err
		}
		f, err := s.S.ExportTraffic(r.Context(), actor(r), q)
		if err != nil {
			return nil, err
		}
		writeFile(w, f)
		return nil, nil
	})
	h("POST /api/traffic/check", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.CheckTraffic(r.Context(), actor(r))
	})
	h("POST /api/audit/check", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.CheckAudit(r.Context(), actor(r))
	})

	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	m.HandleFunc("GET /metrics", metrics)
	m.HandleFunc("GET /api/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		w.Write(openapiSpec)
	})

	// operations: incidents, jobs, event log
	h("GET /api/incidents", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if !actor(r).Has(app.RoleSupervisor) {
			return nil, app.ErrForbidden
		}
		st := store.IncidentStatus(r.URL.Query().Get("status"))
		return s.S.S.ListIncidents(r.Context(), st, r.URL.Query().Get("case"))
	})
	h("POST /api/incidents/{id}/{action}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			To   string         `json:"to"`
			Vars map[string]any `json:"vars"`
			Note string         `json:"note"`
		}
		_ = decode(r, &in)
		return s.S.ResolveIncident(r.Context(), actor(r), r.PathValue("id"), r.PathValue("action"), in.To, in.Vars, in.Note)
	})
	h("POST /api/incidents-retry-all", func(w http.ResponseWriter, r *http.Request) (any, error) {
		n, err := s.S.RetryAll(r.Context(), actor(r))
		return map[string]any{"retried": n}, err
	})
	h("GET /api/monitor/overview", func(w http.ResponseWriter, r *http.Request) (any, error) {
		days, _ := strconv.Atoi(r.URL.Query().Get("days"))
		return s.S.MonitorOverview(r.Context(), actor(r), r.URL.Query().Get("process"), days)
	})
	h("GET /api/monitor/process/{version}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		days, _ := strconv.Atoi(r.URL.Query().Get("days"))
		return s.S.ProcessStatistics(r.Context(), actor(r), r.PathValue("version"), days)
	})
	h("GET /api/monitor/cases", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		lim, _ := strconv.Atoi(q.Get("limit"))
		if lim <= 0 {
			lim = 500
		}
		rows, err := s.S.Explore(r.Context(), actor(r), app.ExplorerFilter{Process: q.Get("process"), Version: q.Get("version"), Node: q.Get("node"),
			Stage: q.Get("stage"), Status: q.Get("status"), Assignee: q.Get("assignee"), SLA: q.Get("sla"), Q: q.Get("q"), Limit: lim})
		if rows == nil {
			rows = []app.ExplorerRow{}
		}
		return rows, err
	})
	h("GET /api/cases/{id}/inspect", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Inspect(r.Context(), actor(r), r.PathValue("id"))
	})
	h("POST /api/cases/{id}/vars", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Vars   map[string]any `json:"vars"`
			Reason string         `json:"reason"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.shown(r)(s.S.SetVars(r.Context(), actor(r), r.PathValue("id"), in.Vars, in.Reason))
	})
	h("POST /api/cases/{id}/skip", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Token, Node, Reason string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.shown(r)(s.S.Skip(r.Context(), actor(r), r.PathValue("id"), in.Token, in.Reason, in.Node))
	})
	h("GET /api/jobs", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if !actor(r).Has(app.RoleSupervisor) {
			return nil, app.ErrForbidden
		}
		return s.S.S.ListJobs(r.Context(), r.URL.Query().Get("case"))
	})
	h("GET /api/cases/{id}/events", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.CaseEvents(r.Context(), actor(r), r.PathValue("id"))
	})

	// external screens: no user session, authorised by signed token
	callback := func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		if err := decode(r, &in); err != nil {
			writeErr(w, err)
			return
		}
		c, err := s.S.CompleteByCallback(r.Context(), r.PathValue("id"), r.URL.Query().Get("token"), in)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"caseId": c.ID, "status": c.Status})
	}

	return s.middleware(m, callback)
}

func (s *Server) middleware(m *http.ServeMux, callback http.HandlerFunc) http.Handler {
	s.limOnce.Do(func() { s.lim = newLimiter() })
	return http.HandlerFunc(func(w0 http.ResponseWriter, r *http.Request) {
		start, called := time.Now(), r.URL // byName puts names into a copy: the log shows what was called
		tid, tp := traceparent(r.Header.Get("traceparent"))
		r = r.WithContext(app.WithTrace(r.Context(), tid, tp))
		w0.Header().Set("traceparent", tp)
		w0.Header().Set("X-Request-ID", tid)
		w := &statusWriter{ResponseWriter: w0, code: 200}
		securityHeaders(w0.Header(), r)
		defer func() {
			ms := time.Since(start).Milliseconds()
			if strings.HasPrefix(r.URL.Path, "/api/") {
				who := actor(r)
				if w.by != nil {
					who = *w.by
				}
				if who.Outside { // use of the system is counted for the people who work here
					who.ID = ""
				}
				s.S.NoteTraffic(r.Context(), store.TrafficUse{At: start, User: who.ID, IP: s.clientIP(r), Method: r.Method, Path: called.Path, Status: w.code, App: r.Header.Get("X-App"), Agent: r.UserAgent()})
			}
			switch {
			case w.code >= 500:
				slog.ErrorContext(r.Context(), "http", "method", r.Method, "path", called.Path, "status", w.code, "ms", ms)
			case ms > 1000:
				slog.WarnContext(r.Context(), "slow request", "method", r.Method, "path", called.Path, "status", w.code, "ms", ms)
			default:
				slog.DebugContext(r.Context(), "http", "method", r.Method, "path", called.Path, "status", w.code, "ms", ms)
			}
		}()
		if o := r.Header.Get("X-HTTP-Method-Override"); o != "" && r.Method == http.MethodPost {
			r.Method = strings.ToUpper(o)
		}
		// the tenant: /{tenant}/api/... in the address, or the X-Tenant header
		if seg, rest, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/"); ok && seg != "api" && strings.HasPrefix(rest, "api/") {
			r.Header.Set("X-Tenant", seg)
			r.URL.Path = "/" + rest
			r.URL.RawPath = ""
		}
		if t := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Tenant"))); t != "" {
			if !s.S.TenantActive(r.Context(), t) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown tenant"})
				return
			}
			r = r.WithContext(store.WithTenant(r.Context(), t))
		}
		// stable versioned prefix: /api/v1/... is the same API as /api/...
		if strings.HasPrefix(r.URL.Path, "/api/v1/") {
			r.URL.Path = "/api/" + strings.TrimPrefix(r.URL.Path, "/api/v1/")
			r.URL.RawPath = ""
		}
		// the app may come by its id. A stranger causes no question to the
		// database with it; whoever may enter it gets one below.
		if x := r.Header.Get("X-App"); x != "" {
			r.Header.Set("X-App", s.S.RememberedKey(r.Context(), store.KindApp, x))
		}
		if strings.HasPrefix(r.URL.Path, "/api/callback/") && r.Method == http.MethodPost {
			r.SetPathValue("id", strings.TrimPrefix(r.URL.Path, "/api/callback/"))
			callback(w, r)
			return
		}
		// the theme is public so the sign-in page can show the organisation's look
		// inbound calls from other systems are signed instead (HMAC)
		public := r.URL.Path == "/api/openapi.yaml" || r.URL.Path == "/api/public" || strings.HasPrefix(r.URL.Path, "/api/public/") || (r.URL.Path == "/api/theme" && r.Method == http.MethodGet) ||
			r.URL.Path == "/api/auth/config" || r.URL.Path == "/api/auth/login" || r.URL.Path == "/api/auth/signup" ||
			r.URL.Path == "/api/auth/mfa" || r.URL.Path == "/api/auth/mfa-code" || r.URL.Path == "/api/auth/logout" ||
			r.URL.Path == "/api/auth/verify" || r.URL.Path == "/api/auth/forgot" || r.URL.Path == "/api/auth/reset" || r.URL.Path == "/api/platform/tenant-of" || r.URL.Path == "/api/auth/organizations" || r.URL.Path == "/api/auth/signup-options" ||
			(strings.HasPrefix(r.URL.Path, "/api/inbound/") && r.Method == http.MethodPost) ||
			(s.OIDCSignIn != nil && (r.URL.Path == "/api/auth/oidc/start" || r.URL.Path == "/api/auth/oidc/callback" || r.URL.Path == "/api/auth/oidc/backchannel")) ||
			(r.URL.Path == "/api/dev/accounts" && r.Method == http.MethodGet)
		if strings.HasPrefix(r.URL.Path, "/api/") && !public {
			if tok, ok := serviceSecret(r); ok {
				s.asService(m, w, r, tok)
				return
			}
			a, err := s.Auth(r)
			if err != nil {
				askSecret(w, r)
				writeErr(w, err)
				return
			}
			if err := outsideGate(m, r, a); err != nil {
				writeErr(w, err)
				return
			}
			if a.Outside { // no role, no preview, no app to enter: see outside.go
				r = r.WithContext(app.WithLang(app.WithOrigin(context.WithValue(r.Context(), ctxKey{}, a), s.clientIP(r)), langCookie(r)))
				if ok, wait := s.lim.allow(clientKey(r, a.ID), time.Now()); !ok {
					w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
					writeErr(w, errSlow)
					return
				}
				httpRequests.Add(1)
				if r, err = s.byName(m, r); err != nil {
					writeErr(w, err)
					return
				}
				m.ServeHTTP(w, r)
				return
			}
			if app.Reserved(a.ID) { // the server's own names are nobody's
				writeErr(w, fmt.Errorf("%w: this name is reserved", app.ErrForbidden))
				return
			}
			if !s.Local && !s.S.MayEnter(r.Context(), a.ID) { // a session is checked where it is read
				writeErr(w, fmt.Errorf("%w: this account is not active", app.ErrForbidden))
				return
			}
			signIn := a.Roles
			a = s.S.ExpandActor(r.Context(), a)                                          // sign-in roles -> system rights
			s.S.TouchUser(r.Context(), app.Actor{ID: a.ID, Name: a.Name, Roles: signIn}) // real roles, before any preview
			if va := r.Header.Get("X-View-As"); va != "" {
				// an admin previews what a role sees: read-only
				if r.Method != http.MethodGet {
					writeJSON(w, http.StatusForbidden, map[string]string{"error": "viewing as another role is read-only"})
					return
				}
				va2, err := app.ViewAs(a, strings.Split(va, ","))
				if err != nil {
					writeErr(w, err)
					return
				}
				a = s.S.ExpandActor(r.Context(), va2)
			}
			r = r.WithContext(app.WithLang(app.WithOrigin(context.WithValue(r.Context(), ctxKey{}, a), s.clientIP(r)), langCookie(r)))
			// the app the page belongs to: lists show only its cases, and what
			// is opened belongs to it
			if key := r.Header.Get("X-App"); key != "" {
				key = s.S.KeyOr(r.Context(), store.KindApp, key) // made a moment ago
				r.Header.Set("X-App", key)
				ctx, err := s.S.EnterApp(r.Context(), a, key, r.Header.Get("X-App-Draft") == "1")
				if err != nil {
					writeErr(w, err)
					return
				}
				r = r.WithContext(ctx)
			}
			if ok, wait := s.lim.allow(clientKey(r, a.ID), time.Now()); !ok {
				w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
				writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too many requests, slow down"})
				return
			}
		} else if strings.HasPrefix(r.URL.Path, "/api/") {
			if ok, wait := s.lim.allow(clientKey(r, ""), time.Now()); !ok {
				w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
				writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too many requests, slow down"})
				return
			}
		}
		httpRequests.Add(1)
		named, err := s.byName(m, r)
		if err != nil {
			writeErr(w, err)
			return
		}
		m.ServeHTTP(w, named)
	})
}

type stepCount struct {
	Version string `json:"version"`
	No      int    `json:"no"`
	Node    string `json:"node"`
	Name    string `json:"name"`
	Open    int    `json:"open"`
	Overdue int    `json:"overdue"`
}

func (s *Server) dashboard(ctx context.Context, r *http.Request) (any, error) {
	if !actor(r).Has(app.RoleSupervisor) {
		return nil, app.ErrForbidden
	}
	key := r.URL.Query().Get("process")
	fy, _ := strconv.Atoi(r.URL.Query().Get("fiscalYear"))
	cases, err := s.S.S.ListCases(ctx, key, "", 0)
	if err != nil {
		return nil, err
	}
	byStatus := map[string]int{}
	caseVersion := map[string]string{}
	for _, c := range cases {
		if fy != 0 && c.FiscalYear != fy {
			continue
		}
		if c.Test {
			continue
		}
		byStatus[c.Status]++
		caseVersion[c.ID] = c.VersionID
	}
	work, err := s.S.S.ListWork(ctx, store.WorkFilter{Status: []store.WorkStatus{store.WorkOpen, store.WorkClaimed}})
	if err != nil {
		return nil, err
	}
	now := time.Now()
	steps := map[string]*stepCount{}
	byRole := map[string]int{}
	overdue := 0
	vno := map[string]int{}
	for _, w := range work {
		vid, ok := caseVersion[w.CaseID]
		if !ok {
			continue
		}
		if _, ok := vno[vid]; !ok {
			if v, err := s.S.S.GetVersion(ctx, vid); err == nil {
				vno[vid] = v.No
			}
		}
		k := vid + "/" + w.Node
		sc := steps[k]
		if sc == nil {
			sc = &stepCount{Version: vid, No: vno[vid], Node: w.Node, Name: w.Name}
			if w.Extra != nil { // all under one name: they are no step of the flow
				sc.Name = "Extra tasks"
			}
			steps[k] = sc
		}
		sc.Open++
		if w.DueAt != nil && w.DueAt.Before(now) {
			sc.Overdue++
			overdue++
		}
		byRole[firstNonEmpty(w.Role, "-")]++
	}
	list := make([]*stepCount, 0, len(steps))
	for _, v := range steps {
		list = append(list, v)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Open > list[j].Open })
	return map[string]any{"casesByStatus": byStatus, "steps": list, "workByRole": byRole, "overdue": overdue, "openWork": len(work)}, nil
}

func decode(r *http.Request, v any) error {
	if r.Body == nil {
		return nil
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 20<<20))
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		return errors.Join(app.ErrInvalid, err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	// a list with nothing in it is [], so that a page can tell "none" from "not loaded yet"
	if x := reflect.ValueOf(v); x.Kind() == reflect.Slice && x.IsNil() && x.Type() != reflect.TypeOf(json.RawMessage(nil)) {
		v = []any{}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	var again *app.ConfirmNeeded
	switch {
	case errors.As(err, &again):
		writeJSON(w, http.StatusPreconditionRequired, map[string]any{"error": err.Error(), "confirm": again})
		return
	case errors.Is(err, store.ErrNotFound):
		code = http.StatusNotFound
	case errors.Is(err, errSlow):
		code = http.StatusTooManyRequests
	case errors.Is(err, context.Canceled): // the page was left before the answer came: nobody reads this
		code = 499
	case errors.Is(err, errUnauthorized), errors.Is(err, app.ErrNeedAccount):
		code = http.StatusUnauthorized
		if w.Header().Get("WWW-Authenticate") == "" {
			w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
		}
	case errors.Is(err, app.ErrForbidden):
		code = http.StatusForbidden
	case errors.Is(err, app.ErrInvalid):
		code = http.StatusBadRequest
	case errors.Is(err, app.ErrConflict), errors.Is(err, engine.ErrNotWaiting):
		code = http.StatusConflict
	default:
		if strings.HasPrefix(err.Error(), "engine:") || strings.HasPrefix(err.Error(), "bpmn") {
			code = http.StatusUnprocessableEntity
		}
	}
	if code == 500 {
		slog.Error("request failed", "err", err)
	} else if code == 499 {
		slog.Info("nobody waits for the answer any more", "err", err)
	}
	// what the person did wrong is said without the name of the kind of error
	out := map[string]any{"error": strings.TrimPrefix(err.Error(), app.ErrInvalid.Error()+": ")}
	if once := (*app.LetterAgain)(nil); errors.As(err, &once) {
		out["again"], out["no"] = true, once.No
	}
	var ps *app.ProblemsError
	if errors.As(err, &ps) {
		out["problems"] = ps.List
	}
	if mw := (*app.MeanwhileError)(nil); errors.As(err, &mw) {
		out["meanwhile"] = mw.List
	}
	writeJSON(w, code, out)
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

// statusWriter remembers the response status for the request log.
type statusWriter struct {
	http.ResponseWriter
	code int
	by   *app.Actor // another system, known only after its secret was read
}

func (w *statusWriter) WriteHeader(c int) { w.code = c; w.ResponseWriter.WriteHeader(c) }
func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func trafficQuery(r *http.Request) (store.TrafficQuery, error) {
	a, err := auditQuery(r)
	return store.TrafficQuery{From: a.From, To: a.To, User: a.Actor, IP: r.URL.Query().Get("ip")}, err
}

// auditQuery reads the filters of the audit trail; days are whole days of the
// reader (from and to are ISO times, to not included).
func auditQuery(r *http.Request) (store.AuditQuery, error) {
	v := r.URL.Query()
	q := store.AuditQuery{Actor: v.Get("actor"), Action: v.Get("action"), Entity: v.Get("entity"), Ref: v.Get("ref"), Denied: v.Get("denied") == "1"}
	if k := v.Get("app"); k != "" {
		q.Apps = []string{k}
	}
	for k, t := range map[string]*time.Time{"from": &q.From, "to": &q.To} {
		if x := v.Get(k); x != "" {
			at, err := time.Parse(time.RFC3339, x)
			if err != nil {
				return q, fmt.Errorf("%w: %s is not a time", app.ErrInvalid, k)
			}
			*t = at
		}
	}
	q.Before, _ = strconv.ParseInt(v.Get("before"), 10, 64)
	q.Limit, _ = strconv.Atoi(v.Get("limit"))
	return q, nil
}
