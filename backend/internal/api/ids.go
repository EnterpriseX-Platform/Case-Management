package api

// Inside, everything goes on by its name (key). The id lives at the door: the
// address of a request is turned from id to key here, before a route or a
// right sees it, and what goes out names the id (internal/app/ids.go).

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// Kinds of places whose thing only the rest of the address tells.
const (
	placeUse    = "?use"    // /api/uses/{kind}/{key}: by its kind
	placeTarget = "?target" // of an import: list:<key>, cases:<case type>@<app>
	placeRef    = "?ref"    // ?ref= of the audit trail: by ?entity=
)

// pathKinds says what stands in a place of an address, by route without its
// method, longest first. A route that begins like one of these has it too.
var pathKinds = []struct{ prefix, name, kind string }{
	{"/api/apps/{key}/datasets/fields/{process}", "process", store.KindProcess},
	{"/api/public/services/{app}/{process}", "process", store.KindProcess},
	{"/api/apps/{key}/site/pages/{page}", "page", store.KindScreen},
	{"/api/privacy/retention/{process}", "process", store.KindProcess},
	{"/api/me/site/drafts/{process}", "process", store.KindProcess},
	{"/api/public/site/pages/{key}", "key", store.KindScreen},
	{"/api/public/services/{app}", "app", store.KindApp},
	{"/api/my/consents/{purpose}", "purpose", store.KindPurpose},
	{"/api/report-templates/{id}", "id", store.KindReport},
	{"/api/privacy/due/{process}", "process", store.KindProcess},
	{"/api/round-plans/{process}", "process", store.KindProcess},
	{"/api/clock-plans/{process}", "process", store.KindProcess},
	{"/api/registrations/{email}", "email", store.KindRegistration},
	{"/api/organizations/{code}", "code", store.KindOrg},
	{"/api/import-targets/{key}", "key", placeTarget},
	{"/api/public/lists/{key}", "key", store.KindList},
	{"/api/public/data/{app}", "app", store.KindApp},
	{"/api/assign-rules/{id}", "id", store.KindAssignRule},
	{"/api/uses/{kind}/{key}", "key", placeUse},
	{"/api/form-parts/{key}", "key", store.KindFormPart},
	{"/api/dashboards/{id}", "id", store.KindDashboard},
	{"/api/processes/{key}", "key", store.KindProcess},
	{"/api/purposes/{key}", "key", store.KindPurpose},
	{"/api/org/users/{id}", "id", store.KindUser},
	{"/api/webhooks/{id}", "id", store.KindWebhook},
	{"/api/screens/{key}", "key", store.KindScreen},
	{"/api/access/{role}", "role", store.KindAccess},
	{"/api/queues/{key}", "key", store.KindQueue},
	{"/api/people/{id}", "id", store.KindUser},
	{"/api/forms/{key}", "key", store.KindForm},
	{"/api/lists/{key}", "key", store.KindList},
	{"/api/users/{id}", "id", store.KindUser},
	{"/api/views/{id}", "id", store.KindView},
	{"/api/apps/{key}", "key", store.KindApp},
}

// plainVars are the places that hold something else, and why they stay as they
// are. ids_test.go wants every place of every route in one of the two.
var plainVars = map[string]string{
	"/api/alerts/{id}":                    "a CUID already",
	"/api/apps/{key}/linked/needs/{need}": "a name inside the app",
	"/api/apps/{key}/systems/{id}":        "a CUID already",
	"/api/calendars/{id}":                 "a CUID already",
	"/api/cases/{id}":                     "a CUID already",
	"/api/clock-runs/{id}":                "the process, rule, day and target of a run in one, which has no id",
	"/api/files/{id}":                     "a CUID already",
	"/api/import-jobs/{id}":               "a CUID already",
	"/api/import-runs/{id}":               "a CUID already",
	"/api/incidents/{id}":                 "a CUID already",
	"/api/looks/{id}":                     "a CUID already",
	"/api/me/site/{id}":                   "a CUID already",
	"/api/news/{id}":                      "a CUID already",
	"/api/news-drafts/{id}":               "a CUID already",
	"/api/records/{op}":                   "an action of the app, by its name in the page",
	"/api/records/calls/{request}":        "a request, named by the page",
	"/api/source-calls/{request}":         "a request, named by the page",
	"/api/sources/{id}":                   "a CUID already",
	"/api/places/recent/{id}":             "a CUID already",
	"/api/privacy/destructions/{id}":      "a CUID already",
	"/api/privacy/requests/{id}":          "a CUID already",
	"/api/public/files/{id}":              "a CUID already",
	"/api/public/news/{id}":               "a CUID already",
	"/api/site-accounts/{id}":             "a CUID already, inside with web: in front",
	"/api/versions/{id}":                  "a CUID already",
	"/api/work/{id}":                      "a CUID already",
	"/api/monitor/process/{version}":      "a CUID already",
	"/api/cases/{id}/letters/{letter}":    "a CUID already",
	"/api/cases/{id}/talk/{message}":      "a CUID already",
	"/api/work/{id}/points/{point}":       "a CUID already",

	"/api/apps/{key}/releases/{no}":                 "a number within the app",
	"/api/calendars/{id}/activities/{no}":           "a number within the calendar",
	"/api/cases/{id}/copies/{no}":                   "a number within the case",
	"/api/cases/{id}/actions/{key}":                 "part of the definition of the case type",
	"/api/versions/{id}/decisions/{key}":            "part of the definition of the case type",
	"/api/apps/{key}/dataset-reads/{set}":           "data sets keep their name: spreadsheets hold it",
	"/api/apps/{key}/open-data/{set}":               "data sets keep their name: spreadsheets hold it",
	"/api/odata/{set}":                              "data sets keep their name: spreadsheets hold it",
	"/api/data/{file}":                              "data sets keep their name: spreadsheets hold it",
	"/api/public/data/{app}/{file}":                 "data sets keep their name: spreadsheets hold it",
	"/api/apps/{key}/domains/{host}":                "the name of a domain",
	"/api/inbound/{name}":                           "a name other systems were given",
	"/api/starters/{key}":                           "a name the program gives",
	"/api/uses/{kind}":                              "a word",
	"/api/platform/tenants/{key}":                   "the organisation as it stands in addresses",
	"/api/platform/runtime/deployments/{name}":      "a name of the cluster",
	"/api/platform/runtime/pods/{pod}":              "a name of the cluster",
	"/api/platform/runtime/workloads/{kind}":        "a word",
	"/api/platform/runtime/workloads/{kind}/{name}": "a name of the cluster",
	"/api/apps/{key}/releases/{no}/{action}":        "a word",
	"/api/incidents/{id}/{action}":                  "a word",
	"/api/versions/{id}/{action}":                   "a word",
	"/api/news-drafts/{id}/{step}":                  "a word",
	"/api/registrations/{email}/{decision}":         "a word",
}

// queryKinds are the same for what stands behind the "?" of a route.
var queryKinds = map[string]map[string]string{
	"/api/cases":                  {"process": store.KindProcess},
	"/api/dashboard":              {"process": store.KindProcess},
	"/api/dashboards/{id}/export": {"process": store.KindProcess},
	"/api/monitor/overview":       {"process": store.KindProcess},
	"/api/monitor/cases":          {"process": store.KindProcess, "assignee": store.KindUser},
	"/api/documents/missing":      {"type": store.KindProcess},
	"/api/pick-asks":              {"type": store.KindProcess},
	"/api/clock-runs":             {"process": store.KindProcess},
	"/api/search":                 {"caseType": store.KindProcess},
	"/api/people":                 {"org": store.KindOrg},
	"/api/audit":                  {"app": store.KindApp, "actor": store.KindUser, "ref": placeRef},
	"/api/audit/export":           {"app": store.KindApp, "actor": store.KindUser, "ref": placeRef},
	"/api/traffic":                {"app": store.KindApp, "actor": store.KindUser},
	"/api/traffic/export":         {"app": store.KindApp, "actor": store.KindUser},
	"/api/public/news.rss":        {"app": store.KindApp},
}

// useKinds are the words of /api/uses/{kind}.
var useKinds = map[string]string{"process": store.KindProcess, "field": store.KindProcess, "form": store.KindForm, "screen": store.KindScreen,
	"dashboard": store.KindDashboard, "report": store.KindReport}

// auditKinds are the words the audit trail has for things.
var auditKinds = map[string]string{"process": store.KindProcess, "form": store.KindForm, "screen": store.KindScreen, "app": store.KindApp,
	"list": store.KindList, "formpart": store.KindFormPart, "purpose": store.KindPurpose, "organization": store.KindOrg, "queue": store.KindQueue,
	"user": store.KindUser, "access": store.KindAccess, "dashboard": store.KindDashboard, "report": store.KindReport, "view": store.KindView,
	"webhook": store.KindWebhook, "assignrule": store.KindAssignRule}

const auditList = "list/" // how the audit trail notes a list

// kindAt is the kind of the place {name} in a route, "" for a plain one.
func kindAt(route, name string) string {
	for _, p := range pathKinds {
		if p.name == name && strings.HasPrefix(route+"/", p.prefix+"/") {
			return p.kind
		}
	}
	return ""
}

// byName turns ids into keys in the path and the query of a request, by the
// route the mux will match (X-App is turned earlier, see middleware). An id
// nobody has is not found in a path, whatever the method; a filter is left as
// it is and finds nothing. The request that was handed in stays untouched: the
// log shows what was called.
func (s *Server) byName(m *http.ServeMux, r *http.Request) (*http.Request, error) {
	_, pattern := m.Handler(r)
	_, route, ok := strings.Cut(pattern, " ")
	if !ok || !strings.Contains(route, "{") && queryKinds[route] == nil {
		return r, nil
	}
	ctx := r.Context()
	if strings.HasPrefix(route, "/api/public/site/") { // its pages are those of the release
		ctx = engine.WithApp(ctx, r.Header.Get("X-App"))
	}
	to, turned := *r.URL, false
	places, at := strings.Split(route, "/"), strings.Split(r.URL.EscapedPath(), "/")
	for i, p := range places {
		if len(places) != len(at) { // the mux sends to the clean address first
			break
		}
		kind := ""
		if name, ok := strings.CutPrefix(p, "{"); ok {
			kind = kindAt(route, strings.TrimSuffix(name, "}"))
		}
		ref, err := url.PathUnescape(at[i])
		if kind == "" || err != nil {
			continue
		}
		key, err := s.placeKey(ctx, kind, at[i-1], ref)
		if err != nil {
			return r, err
		}
		if key != ref {
			at[i], turned = url.PathEscape(key), true
		}
	}
	if turned {
		to.RawPath = strings.Join(at, "/")
		var err error
		if to.Path, err = url.PathUnescape(to.RawPath); err != nil {
			return r, err
		}
	}
	if kinds := queryKinds[route]; kinds != nil && to.RawQuery != "" {
		q, other := to.Query(), false
		for name, kind := range kinds {
			for i, ref := range q[name] {
				var key string
				if kind == placeRef {
					key = s.auditRef(ctx, q.Get("entity"), ref)
				} else {
					key = s.S.KeyOr(ctx, kind, ref)
				}
				if key != ref {
					q[name][i], other = key, true
				}
			}
		}
		if other {
			to.RawQuery, turned = q.Encode(), true
		}
	}
	if !turned {
		return r, nil
	}
	out := r.WithContext(r.Context())
	out.URL = &to
	return out, nil
}

// placeKey is the key for one place of a path; before is what stands in front
// of it.
func (s *Server) placeKey(ctx context.Context, kind, before, ref string) (string, error) {
	switch kind {
	case placeTarget:
		return s.targetKey(ctx, ref)
	case placeUse:
		of := useKinds[before]
		if of == "" {
			return ref, nil
		}
		if before != "field" {
			return s.S.Key(ctx, of, ref)
		}
		process, field, dotted := strings.Cut(ref, ".")
		key, err := s.S.Key(ctx, of, process)
		if dotted {
			key += "." + field
		}
		return key, err
	}
	return s.S.Key(ctx, kind, ref)
}

// targetKey is a target of an import with the names of the things in it.
func (s *Server) targetKey(ctx context.Context, target string) (string, error) {
	what, ref, _ := strings.Cut(target, ":")
	switch what {
	case "list":
		key, err := s.S.Key(ctx, store.KindList, ref)
		return what + ":" + key, err
	case "cases":
		process, in, inApp := strings.Cut(ref, "@")
		if err := s.S.Keys(ctx, store.KindProcess, &process); err != nil {
			return "", err
		}
		if !inApp {
			return what + ":" + process, nil
		}
		key, err := s.S.Key(ctx, store.KindApp, in)
		return what + ":" + process + "@" + key, err
	}
	return target, nil
}

// auditRef is what the audit trail noted a thing by. Without a word for what
// it is, every kind is asked, but only what is remembered of it: most of these
// are ids of cases, versions and work.
func (s *Server) auditRef(ctx context.Context, entity, ref string) string {
	if x, ok := strings.CutPrefix(ref, auditList); ok {
		return auditList + s.S.KeyOr(ctx, store.KindList, x)
	}
	noted := func(word, key string) string {
		if word == "list" && key != ref {
			return auditList + key
		}
		return key
	}
	if entity != "" {
		if kind := auditKinds[entity]; kind != "" {
			return noted(entity, s.S.KeyOr(ctx, kind, ref))
		}
		return ref
	}
	for word, kind := range auditKinds {
		if key := s.S.RememberedKey(ctx, kind, ref); key != ref {
			return noted(word, key)
		}
	}
	return ref
}

// personKeys turns the people inside a profile.
func (s *Server) personKeys(ctx context.Context, u *store.UserProfile) error {
	if u.OOO == nil {
		return nil
	}
	return s.S.Keys(ctx, store.KindUser, &u.OOO.Delegate)
}

// ---- the door out

// The stored id of these is the name that menus, pages and rules hold: an
// answer calls it key, and id is the one of addresses. UID is empty there and
// hides the inner one.
type shownDash struct {
	*store.Dashboard
	ID    string          `json:"id"`  // the CUID; the stored name when there is none, never ""
	Key   string          `json:"key"` // what menus and pages hold
	UID   string          `json:"uid,omitempty"`
	Draft *shownDashDraft `json:"draft,omitempty"`
}

type shownDashDraft struct {
	*store.DashDraft
	Content *shownDash `json:"content"`
}

type shownReport struct {
	*store.ReportTemplate
	ID    string       `json:"id"`
	Key   string       `json:"key"`
	UID   string       `json:"uid,omitempty"`
	Draft *shownReport `json:"draft,omitempty"`
}

type shownView struct {
	*store.WorkView
	ID  string `json:"id"`
	Key string `json:"key"`
	UID string `json:"uid,omitempty"`
}

type shownHook struct {
	*store.Webhook
	ID  string `json:"id"`
	Key string `json:"key"`
	UID string `json:"uid,omitempty"`
}

type shownRule struct {
	*store.AssignRule
	ID  string `json:"id"`
	Key string `json:"key"`
	UID string `json:"uid,omitempty"`
}

// shownOutsider is an account of the public: inside its id begins with web:.
type shownOutsider struct {
	*app.Outsider
	ID string `json:"id"`
}

const outsideID = "web:"

func showDash(d *store.Dashboard) *shownDash {
	out := &shownDash{Dashboard: d, ID: firstNonEmpty(d.UID, d.ID), Key: d.ID}
	if d.Draft != nil {
		out.Draft = &shownDashDraft{DashDraft: d.Draft}
		if c := d.Draft.Content; c != nil {
			out.Draft.Content = &shownDash{Dashboard: c, ID: out.ID, Key: out.Key}
		}
	}
	return out
}

func showReport(t *store.ReportTemplate) *shownReport {
	out := &shownReport{ReportTemplate: t, ID: firstNonEmpty(t.UID, t.ID), Key: t.ID}
	if t.Draft != nil {
		out.Draft = &shownReport{ReportTemplate: t.Draft, ID: out.ID, Key: out.Key}
	}
	return out
}

func showView(v *store.WorkView) *shownView {
	return &shownView{WorkView: v, ID: firstNonEmpty(v.UID, v.ID), Key: v.ID}
}

func showHook(h *store.Webhook) *shownHook {
	return &shownHook{Webhook: h, ID: firstNonEmpty(h.UID, h.ID), Key: h.ID}
}

func showRule(r *store.AssignRule) *shownRule {
	return &shownRule{AssignRule: r, ID: firstNonEmpty(r.UID, r.ID), Key: r.ID}
}

func showOutsider(o *app.Outsider) *shownOutsider {
	return &shownOutsider{Outsider: o, ID: strings.TrimPrefix(o.ID, outsideID)}
}

// outward is an answer as it leaves. Lists of cases of an app, the content of a
// release and packs stay as they are stored: they hold names.
func outward(v any) any {
	switch x := v.(type) {
	case *store.Dashboard:
		return one(x, showDash)
	case []*store.Dashboard:
		return each(x, showDash)
	case *store.ReportTemplate:
		return one(x, showReport)
	case []*store.ReportTemplate:
		return each(x, showReport)
	case *store.WorkView:
		return one(x, showView)
	case []*store.WorkView:
		return each(x, showView)
	case *store.Webhook:
		return one(x, showHook)
	case []*store.Webhook:
		return each(x, showHook)
	case *store.AssignRule:
		return one(x, showRule)
	case []*store.AssignRule:
		return each(x, showRule)
	case *app.Outsider:
		return one(x, showOutsider)
	case []*app.Outsider:
		return each(x, showOutsider)
	}
	return v
}

func one[T, U any](x *T, show func(*T) *U) *U {
	if x == nil {
		return nil
	}
	return show(x)
}

func each[T, U any](l []*T, show func(*T) *U) []*U {
	out := make([]*U, len(l))
	for i, x := range l {
		out[i] = one(x, show)
	}
	return out
}
