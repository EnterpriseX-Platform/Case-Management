package api

// Organisations, organisation administrators, registrations, security
// settings and the sign-in log.

import (
	"encoding/csv"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func (s *Server) identityRoutes(m *http.ServeMux, h func(string, func(http.ResponseWriter, *http.Request) (any, error))) {
	h("GET /api/organizations", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Orgs(r.Context(), actor(r), r.URL.Query().Get("q"))
	})
	h("PUT /api/organizations/{code}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var o store.Organization
		if err := decode(r, &o); err != nil {
			return nil, err
		}
		o.Code = r.PathValue("code")
		return s.S.SaveOrg(r.Context(), actor(r), &o)
	})
	h("DELETE /api/organizations/{code}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, s.S.DeleteOrg(r.Context(), actor(r), r.PathValue("code"))
	})
	h("POST /api/organizations/import", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			CSV    string `json:"csv"`
			DryRun bool   `json:"dryRun"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.ImportOrgs(r.Context(), actor(r), strings.NewReader(in.CSV), in.DryRun)
	})
	h("GET /api/organization-settings", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.OrgSettings(r.Context()), nil
	})
	h("PUT /api/organization-settings", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in store.OrgSettings
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SaveOrgSettings(r.Context(), actor(r), in)
	})
	h("GET /api/org/users", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.OrgUsers(r.Context(), actor(r))
	})
	h("PUT /api/org/users/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in app.OrgUserChange
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SaveOrgUser(r.Context(), actor(r), r.PathValue("id"), in)
	})
	h("GET /api/registrations", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.Registrations(r.Context(), actor(r), r.URL.Query().Get("status"))
	})
	h("POST /api/registrations/{email}/{decision}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		d := r.PathValue("decision")
		if d != "approve" && d != "reject" {
			return nil, store.ErrNotFound
		}
		var in app.SignUpDecision
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.DecideSignUp(r.Context(), actor(r), r.PathValue("email"), d == "approve", in)
	})
	h("GET /api/security-settings", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.AdminSecuritySettings(r.Context(), actor(r))
	})
	h("PUT /api/security-settings", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in store.Security
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.S.SaveSecuritySettings(r.Context(), actor(r), in)
	})
	h("GET /api/signins", func(w http.ResponseWriter, r *http.Request) (any, error) {
		f := signInFilter(r)
		es, err := s.S.SignIns(r.Context(), actor(r), f)
		if err != nil || r.URL.Query().Get("format") != "csv" {
			return es, err
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="sign-in-log.csv"`)
		writeSignInCSV(w, es)
		return nil, nil
	})
}

func signInFilter(r *http.Request) store.SignInFilter {
	q := r.URL.Query()
	f := store.SignInFilter{Email: q.Get("email"), Result: q.Get("result"), IP: q.Get("ip"), Limit: 500}
	if t, err := time.Parse(time.RFC3339, q.Get("from")); err == nil {
		f.From = t
	} else if t, err := time.Parse("2006-01-02", q.Get("from")); err == nil {
		f.From = t
	}
	if t, err := time.Parse(time.RFC3339, q.Get("to")); err == nil {
		f.To = t
	} else if t, err := time.Parse("2006-01-02", q.Get("to")); err == nil {
		f.To = t.Add(24*time.Hour - time.Nanosecond)
	}
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 {
		f.Limit = n
	}
	if q.Get("format") == "csv" && q.Get("limit") == "" {
		f.Limit = 5000
	}
	return f
}

// csvCell keeps spreadsheet programs from running cell text as a formula.
func csvCell(v string) string {
	if v != "" && strings.ContainsAny(v[:1], "=+-@\t\r") {
		return "'" + v
	}
	return v
}

func writeSignInCSV(w io.Writer, es []*store.SignInEvent) {
	_, _ = w.Write([]byte("\ufeff"))
	c := csv.NewWriter(w)
	_ = c.Write([]string{"time", "email", "user", "result", "ip", "user agent"})
	for _, e := range es {
		_ = c.Write([]string{e.At.UTC().Format(time.RFC3339), csvCell(e.Email), csvCell(e.User), e.Result, csvCell(e.IP), csvCell(e.Agent)})
	}
	c.Flush()
}
