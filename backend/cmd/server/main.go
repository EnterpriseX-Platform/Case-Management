// Command server runs the Case Management API and the timer worker.
//
//	DATABASE_URL   postgres://... (empty = in-memory store, dev only)
//	TENANT         tenant id (default "default")
//	ADDR           listen address (default :8080)
//	CALLBACK_SECRET  HMAC secret for external-screen callbacks (required with a database)
//	CM_DATA_KEY      key for data encrypted at rest (personal values in the audit trail,
//	                 files) and for the chain of the audit trail. To change it put the
//	                 new one first: "new,old". Without it CALLBACK_SECRET serves.
//	PUBLIC_URL     public base URL of this API (for callback links)
//	SEED_PACK      path to a solution pack (.zip) imported at start when the store is empty
//	MODE           which services this process runs, comma separated:
//	                 api          HTTP API (scale with users)
//	                 engine       in-process jobs: decision tables (scale with case volume)
//	                 integration  calls to other systems (slow remotes never delay the engine)
//	                 scheduler    timers, SLA and escalations (one active, others stand by)
//	                 notify       e-mail delivery from the outbox
//	               "worker" = engine,integration,scheduler,notify; "all" (default) = everything.
//	               Every service can run any number of replicas.
//	WORKER_ID      worker name used for job leases (default: hostname-pid)
//	AUTH=local     built-in e-mail/password sign-in (first admin: ADMIN_EMAIL, ADMIN_PASSWORD)
//	OIDC_ISSUER    enable OIDC bearer auth (e.g. https://sso.example/realms/main)
//	OIDC_AUDIENCE  expected audience / client id (optional)
//	OIDC_ROLES_CLAIM  claim holding roles, dotted (default "roles"; Keycloak: realm_access.roles)
//	OIDC_ROLE_PREFIX  only use roles with this prefix (prefix removed)
//	MODE=identity  run the identity service (OpenID provider) instead:
//	               IDP_ISSUER (public address, e.g. https://host/idp),
//	               IDP_CLIENTS (JSON list of applications), IDP_CLIENT_SECRETS
//	               (JSON {client_id: secret}), IDP_PRODUCT, ADDR (default :8090)
//	SSO_ISSUER     with AUTH=local: also offer "sign in with <SSO_NAME>" through
//	               this OpenID provider (code flow by the server). SSO_CLIENT_ID,
//	               SSO_CLIENT_SECRET, SSO_INTERNAL_URL (origin for the token call,
//	               optional), SSO_SCOPES, SSO_AUTO_CREATE=on with SSO_DEFAULT_ROLES,
//	               SSO_SYNC_ROLES=on with SSO_ROLES_CLAIM
//	CM_CONNECTOR_ALLOW  hosts studio connectors may call, e.g. "erp.example.com,.internal.example" (empty = any)
//	CM_SECRET_<NAME>    secrets referenced by connectors as ${secret:NAME}, webhooks, data
//	                    sources and inbound calls; of another organisation than the home one:
//	                    CM_SECRET_<ORGANISATION>__<NAME>
//	CM_SOURCE_ALLOW     databases and APIs that apps may read and write directly, each with its
//	                    port: "db.example.org:5432,.example.org:443,10.20.0.0/16:5432"; with
//	                    ";plain" behind it also without TLS (empty = none). Of one organisation
//	                    alone: CM_SOURCE_ALLOW__<ORGANISATION>
//	CM_SOURCE_TOGETHER  calls to them at once, per process (default 32)
//	CM_SOURCE_KEEP_DAYS days a write that ended stays on their list (default 90)
//	PLATFORM_HOSTS      further names this system answers at, which no app may take as its
//	                    domain (comma separated; ".example.go.th" = every name below)
//	LOG_FORMAT     json for one JSON object per line (default text); LOG_LEVEL=debug logs every request
//	RATE_LIMIT     requests per second per user (default 30, burst 2x; 0 = off)
//	EVENTS_NATS_URL     publish case events to NATS (JetStream when available), subjects <tenant>.cm.<event>
//	DATABASE_READ_URL   read replica for reports and monitoring (optional)
//	TZ             time of the office, e.g. Asia/Bangkok: days, reports and deadlines follow it.
//	               Without it a machine that runs in UTC, as containers do, counts as +07.
//	CM_ARCHIVE_AFTER_DAYS  move cases closed this many days ago to the archive (0 = off)
//
// Commands: "check-restore" looks at a restored copy (docs/SERVICES.md); "hold <why>"
// holds calls, mail, timers and deadlines of every server on DATABASE_URL, and
// "release <why>" lets them run again.
package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/idp"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/api"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/broker"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/connector"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/migrations"
)

// officeTime: a container without a time zone runs in UTC. There midnight in
// Thailand, as other systems send a date, would be the day before.
func officeTime(tz string, now time.Time) *time.Location {
	if _, off := now.Zone(); tz == "" && off == 0 {
		return time.FixedZone("+07", 7*3600)
	}
	return now.Location()
}

func main() {
	time.Local = officeTime(os.Getenv("TZ"), time.Now())
	api.SetupLogging()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if len(os.Args) > 1 && os.Args[1] == "check-restore" {
		if err := checkRestore(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "check-restore:", err)
			os.Exit(1)
		}
		return
	}

	if len(os.Args) > 1 && (os.Args[1] == "hold" || os.Args[1] == "release") {
		if err := setHold(ctx, os.Args[1] == "hold", strings.Join(os.Args[2:], " ")); err != nil {
			fmt.Fprintln(os.Stderr, os.Args[1]+":", err)
			os.Exit(1)
		}
		return
	}

	roles, err := parseMode(os.Getenv("MODE"))
	if err != nil {
		slog.Error("MODE", "err", err)
		os.Exit(1)
	}
	// before the database is brought up to date: the version that still runs
	// would be left with tables it does not know
	if roles["api"] && !roles["identity"] && !signInSet() {
		slog.Error("no sign-in is set up: set AUTH=local or OIDC_ISSUER (AUTH=dev trusts the X-User header, for development only)")
		os.Exit(1)
	}

	var st store.Store
	secret := os.Getenv("CALLBACK_SECRET")
	if url := os.Getenv("DATABASE_URL"); url != "" {
		pg, err := store.NewPostgres(ctx, url, os.Getenv("TENANT"))
		if err != nil {
			slog.Error("database", "err", err)
			os.Exit(1)
		}
		if err := pg.Migrate(ctx, migrations.All()...); err != nil {
			slog.Error("migrate", "err", err)
			os.Exit(1)
		}
		if secret == "" {
			slog.Error("CALLBACK_SECRET is required when DATABASE_URL is set")
			os.Exit(1)
		}
		st = pg
	} else {
		slog.Warn("DATABASE_URL not set: using in-memory store (data is lost on restart)")
		st = store.NewMemory()
		if secret == "" {
			secret = "dev-only-secret"
		}
	}

	calls := connector.New(os.Getenv("RULES_URL"), os.Getenv("RULES_TOKEN"))
	calls.Allow = app.AllowedHost
	svc := app.New(st, calls, []byte(secret))
	defer svc.CloseSources()      // after the last request
	clock := svc.FollowClock(ctx) // before anything asks what time it is
	go func() {
		for t := time.NewTicker(time.Minute); ctx.Err() == nil; {
			select {
			case <-ctx.Done():
			case <-t.C:
				clock(ctx)
			}
		}
	}()
	svc.PlatformAdmins = strings.Split(envOr("PLATFORM_ADMINS", os.Getenv("ADMIN_EMAIL")), ",")
	tenantKeys = svc.TenantKeys
	svc.StartRuntime(ctx, os.Getenv("MODE")) // the cluster it runs in: docs/SERVICES.md
	svc.EnsureDefaultDashboard(context.Background())
	if nu := os.Getenv("EVENTS_NATS_URL"); nu != "" {
		b, err := broker.NewNATS(nu, envOr("TENANT", "default"), "case-management")
		if err != nil {
			slog.Error("nats", "err", err)
			os.Exit(1)
		}
		defer b.Close()
		svc.Broker = b
		slog.Info("events published to NATS", "url", nu)
	}
	if ru := os.Getenv("DATABASE_READ_URL"); ru != "" {
		if pg, ok := st.(*store.Postgres); ok {
			r, err := pg.Reader(ctx, ru)
			if err != nil {
				slog.Error("read replica", "err", err)
				os.Exit(1)
			}
			svc.R = r
			slog.Info("reports read from the replica")
		}
	}

	if pack := os.Getenv("SEED_PACK"); pack != "" {
		if ps, _ := st.ListProcesses(ctx); len(ps) == 0 {
			if err := seed(ctx, svc, pack); err != nil {
				slog.Error("seed pack", "err", err)
			}
		}
	}

	connector.KeyFunc = app.IdempotencyKey
	worker := os.Getenv("WORKER_ID")
	if worker == "" {
		h, _ := os.Hostname()
		worker = fmt.Sprintf("%s-%d", h, os.Getpid())
	}
	var queues []string
	if roles["engine"] {
		queues = append(queues, store.QueueEngine)
	}
	if roles["integration"] {
		queues = append(queues, store.QueueIntegration)
	}
	if len(queues) > 0 {
		go loop(ctx, time.Second, "jobs", func(ctx context.Context) (int, error) { return svc.RunQueues(ctx, worker, queues, 50) })
	}
	if roles["scheduler"] {
		go schedule(ctx, st, svc)
	}
	if roles["notify"] {
		go loop(ctx, 5*time.Second, "outbox", func(ctx context.Context) (int, error) { return svc.RunOutbox(ctx, 50) })
	}
	slog.Info("services", "mode", keys(roles), "worker", worker)
	if h, err := svc.OnHold(ctx); err != nil {
		slog.Error("whether calls and mail are held is not known", "err", err)
	} else if h != nil {
		slog.Warn("calls, mail, timers and deadlines are held until an administrator lets them run", "why", h.Why, "since", h.At)
	}
	if roles["identity"] {
		serveIdentity(ctx, svc, st, []byte(secret))
		return
	}
	if !roles["api"] {
		// background services still expose health and metrics
		srv := &http.Server{Addr: envOr("ADDR", ":8081"), Handler: api.OpsHandler(), ReadHeaderTimeout: 10 * time.Second}
		go func() { <-ctx.Done(); _ = srv.Shutdown(context.Background()) }()
		_ = srv.ListenAndServe()
		return
	}

	go func() { // beside everything else: there may be many
		l, err := svc.DrawingProblems(ctx)
		for _, x := range l {
			slog.Warn(x)
		}
		if err != nil && ctx.Err() == nil {
			slog.Warn("not every published drawing was looked at", "err", err)
		}
	}()
	for _, p := range append(svc.TenantProblems(ctx), svc.SecretProblems(ctx)...) {
		slog.Warn(p)
	}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	srv := &http.Server{Addr: addr, Handler: apiServer(svc).Handler(),
		ReadHeaderTimeout: 10 * time.Second}
	var ending sync.WaitGroup
	ending.Go(func() {
		<-ctx.Done()
		sh, cancel := context.WithTimeout(context.Background(), 15*time.Second) // a write to another system takes up to 8
		defer cancel()
		_ = srv.Shutdown(sh)
	})
	ending.Go(func() {
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if err := svc.FlushAllTraffic(ctx); err != nil {
					slog.Error("traffic data", "err", err)
				}
			}
		}
	})
	slog.Info("listening", "addr", addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("server", "err", err)
		os.Exit(1)
	}
	ending.Wait() // requests that were still open belong into the log too
	end, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := svc.FlushAllTraffic(end); err != nil {
		slog.Error("traffic data", "err", err)
	}
}

// signInSet: without a sign-in anybody can claim to be anybody. With a real
// database that has to be asked for by name (AUTH=dev).
func signInSet() bool {
	auth := os.Getenv("AUTH")
	return os.Getenv("DATABASE_URL") == "" || os.Getenv("OIDC_ISSUER") != "" || strings.EqualFold(auth, "local") || strings.EqualFold(auth, "dev")
}

// apiServer picks the authentication: OIDC bearer tokens when OIDC_ISSUER is
// set (production), otherwise trusted X-User / X-Roles headers (development).
func apiServer(svc *app.Service) *api.Server {
	srv := &api.Server{S: svc, PublicURL: os.Getenv("PUBLIC_URL")}
	if strings.EqualFold(os.Getenv("AUTH"), "local") {
		srv.Local = true
		srv.Auth = srv.LocalAuth
		svc.EnsureFirstAdmin(context.Background())
		slog.Info("auth: built-in e-mail and password sign-in")
		if iss := os.Getenv("SSO_ISSUER"); iss != "" && os.Getenv("SSO_CLIENT_ID") != "" {
			key := sha256.Sum256(append([]byte("cm-oidc-state:"), svc.Secret...))
			srv.OIDCSignIn = &api.OIDCSignIn{
				Issuer: iss, InternalURL: os.Getenv("SSO_INTERNAL_URL"),
				ClientID: os.Getenv("SSO_CLIENT_ID"), ClientSecret: os.Getenv("SSO_CLIENT_SECRET"),
				Name: envOr("SSO_NAME", "single sign-on"), Scopes: strings.Fields(os.Getenv("SSO_SCOPES")),
				RolesClaim: os.Getenv("SSO_ROLES_CLAIM"), StateKey: key[:],
				Options: app.ExternalOptions{AutoCreate: os.Getenv("SSO_AUTO_CREATE") == "on",
					DefaultRoles: strings.Fields(strings.ReplaceAll(os.Getenv("SSO_DEFAULT_ROLES"), ",", " ")),
					SyncRoles:    os.Getenv("SSO_SYNC_ROLES") == "on"},
			}
			slog.Info("auth: outside sign-in", "issuer", iss, "client", os.Getenv("SSO_CLIENT_ID"))
		}
	} else if iss := os.Getenv("OIDC_ISSUER"); iss != "" {
		o := api.NewOIDC(iss, os.Getenv("OIDC_AUDIENCE"), os.Getenv("OIDC_ROLES_CLAIM"))
		o.RolePrefix = os.Getenv("OIDC_ROLE_PREFIX")
		srv.Auth = o.Auth
		slog.Info("auth: OIDC", "issuer", iss)
	} else {
		slog.Warn("auth: development headers (set AUTH=local or OIDC_ISSUER in production)")
		srv.DevLogin = true
	}
	return srv
}

var allRoles = []string{"api", "engine", "integration", "scheduler", "notify"}

// parseMode turns MODE into the set of services to run.
func parseMode(m string) (map[string]bool, error) {
	out := map[string]bool{}
	if strings.TrimSpace(m) == "" {
		m = "all"
	}
	for _, r := range strings.Split(m, ",") {
		switch r = strings.TrimSpace(r); r {
		case "all":
			for _, x := range allRoles {
				out[x] = true
			}
		case "worker":
			for _, x := range allRoles[1:] {
				out[x] = true
			}
		case "api", "engine", "integration", "scheduler", "notify", "identity":
			out[r] = true
		default:
			return nil, fmt.Errorf("unknown service %q (use %s, worker or all)", r, strings.Join(allRoles, ", "))
		}
	}
	return out, nil
}

func keys(m map[string]bool) string {
	var out []string
	for _, r := range allRoles {
		if m[r] {
			out = append(out, r)
		}
	}
	return strings.Join(out, ",")
}

// schedule runs timers and SLA checks on exactly one replica at a time:
// the others wait for the leader lock and take over if the leader dies.
func schedule(ctx context.Context, st store.Store, svc *app.Service) {
	run := func(ctx context.Context) {
		slog.Info("scheduler: active")
		done := make(chan struct{}, 15)
		go func() {
			loop(ctx, 5*time.Second, "timers", func(ctx context.Context) (int, error) { return svc.RunTimers(ctx) })
			done <- struct{}{}
		}()
		go func() {
			loop(ctx, 30*time.Second, "sla", func(ctx context.Context) (int, error) { return svc.RunSLA(ctx) })
			done <- struct{}{}
		}()
		go func() {
			if sc, ok := st.(store.Scaler); ok {
				if ms, err := sc.DailyMetrics(ctx, time.Now().AddDate(-2, 0, 0), time.Now(), ""); err == nil && len(ms) == 0 {
					_ = svc.RebuildRollup(ctx) // first start after an upgrade
				}
			}
			loop(ctx, 10*time.Minute, "rollup", func(ctx context.Context) (int, error) { return svc.RunRollup(ctx) })
			done <- struct{}{}
		}()
		go func() {
			loop(ctx, 15*time.Minute, "archive", func(ctx context.Context) (int, error) { return svc.RunArchive(ctx) })
			done <- struct{}{}
		}()
		go func() {
			loop(ctx, 10*time.Second, "alerts", func(ctx context.Context) (int, error) { return svc.RunAlerts(ctx) })
			done <- struct{}{}
		}()
		go func() {
			loop(ctx, time.Hour, "log retention", func(ctx context.Context) (int, error) {
				n, err := svc.RunLogRetention(ctx)
				_, err2 := svc.RunTrafficRetention(ctx)
				_, err3 := svc.RunSignInRetention(ctx)
				_, err4 := svc.RunSourceCallRetention(ctx)
				return n, errors.Join(err, err2, err3, err4, svc.RunClockRetention(ctx))
			})
			done <- struct{}{}
		}()
		go func() {
			loop(ctx, 10*time.Second, "audit chain", func(ctx context.Context) (int, error) { return svc.SealAudit(ctx) })
			done <- struct{}{}
		}()
		go func() {
			loop(ctx, time.Minute, "stand-ins", func(ctx context.Context) (int, error) {
				n, err := svc.RunStandIns(ctx)
				m, err2 := svc.RunAccessEnds(ctx) // people whose time in an app is over
				return n + m, errors.Join(err, err2)
			})
			done <- struct{}{}
		}()
		go func() { // alone: a system that does not answer must hold up nothing else
			loop(ctx, time.Minute, "source calls", func(ctx context.Context) (int, error) { return svc.RunSourceCalls(ctx) })
			done <- struct{}{}
		}()
		go func() {
			loop(ctx, time.Minute, "virus check", func(ctx context.Context) (int, error) { return svc.RunScans(ctx) })
			done <- struct{}{}
		}()
		go func() {
			loop(ctx, time.Hour, "privacy", func(ctx context.Context) (int, error) { return svc.RunPrivacy(ctx) })
			done <- struct{}{}
		}()
		go func() {
			loop(ctx, time.Hour, "sites", func(ctx context.Context) (int, error) { return svc.RunSites(ctx) })
			done <- struct{}{}
		}()
		go func() {
			loop(ctx, time.Hour, "audit check", func(ctx context.Context) (int, error) { return svc.RunAuditCheck(ctx) })
			done <- struct{}{}
		}()
		go func() {
			loop(ctx, time.Minute, "reports", func(ctx context.Context) (int, error) { return svc.RunReports(ctx) })
			done <- struct{}{}
		}()
		go func() { // on its own: many cases at once hold up nothing else
			loop(ctx, 30*time.Second, "clock", func(ctx context.Context) (int, error) { return svc.RunClock(ctx) })
			done <- struct{}{}
		}()
		for i := 0; i < 15; i++ {
			<-done
		}
		if ctx.Err() != nil {
			slog.Warn("scheduler: stepped down")
		}
	}
	l, ok := st.(store.Leader)
	if !ok {
		run(ctx)
		return
	}
	for ctx.Err() == nil {
		if err := l.Lead(ctx, "scheduler", run); err != nil && ctx.Err() == nil {
			slog.Error("scheduler: election", "err", err)
			time.Sleep(3 * time.Second)
		}
	}
}

// tenantKeys lists the tenants background work runs for (set in main).
var tenantKeys = func(ctx context.Context) []string { return []string{""} }

// unbroken: a fault in one piece of background work is written down and does not
// take the others with it.
func unbroken(ctx context.Context, name string, fn func(ctx context.Context) (int, error)) (n int, err error) {
	defer func() {
		if x := recover(); x != nil {
			slog.ErrorContext(ctx, "panic", "in", name, "err", x, "stack", string(debug.Stack()))
			err = fmt.Errorf("%s failed: %v", name, x)
		}
	}()
	return fn(ctx)
}

// loop runs fn every period for each tenant, at once again while there was work.
func loop(ctx context.Context, every time.Duration, name string, fn func(ctx context.Context) (int, error)) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		n, err := 0, error(nil)
		for _, tk := range tenantKeys(ctx) {
			c := ctx
			if tk != "" {
				c = store.WithTenant(ctx, tk)
			}
			k, e := unbroken(c, name, fn)
			n += k
			if e != nil {
				err = e
			}
		}
		if err != nil {
			slog.Error(name, "err", err)
		}
		if n > 0 && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func seed(ctx context.Context, svc *app.Service, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	b, err := importer.Parse(path, data, importer.Options{})
	if err != nil {
		return err
	}
	sys := app.SystemActor("seed", app.RoleAdmin)
	job, err := importer.Commit(ctx, svc, sys, b, path)
	if err != nil {
		return err
	}
	slog.Info("seed pack imported", "summary", job.Summary)
	// a seed is for a fresh install: publish what it brought so cases can start
	// (maker-checker is kept: a different system actor approves)
	maker := app.SystemActor("seed", app.RoleAdmin, app.RoleDesigner)
	checker := app.SystemActor("seed-approver", app.RoleApprover)
	vs, _ := job.Summary["versions"].([]string)
	for _, vid := range vs {
		for _, step := range []struct {
			a      app.Actor
			action string
		}{{maker, "submit"}, {checker, "approve"}, {checker, "publish"}} {
			if _, err := svc.Transition(ctx, step.a, vid, step.action); err != nil {
				slog.Warn("seed: could not publish", "version", vid, "step", step.action, "err", err)
				break
			}
		}
	}
	return nil
}

// serveIdentity runs the identity service on its own (MODE=identity). Every
// tenant has its own provider at /{tenant}/idp: its own issuer, signing key,
// sign-in sessions and accounts. IDP_ISSUER is a template with {tenant}
// (e.g. https://host/{tenant}/idp); IDP_CLIENTS may use {tenant} in addresses.
// serveRootIdentity is one provider for every organisation (IDP_ISSUER
// without {tenant}, e.g. https://host/idp): the organisation comes from the
// e-mail at sign-in; client addresses may hold {tenant}.
func serveRootIdentity(ctx context.Context, svc *app.Service, docs store.IdPDocs, issuer, clientsFile string, secrets, formKey []byte) {
	clients, err := idp.ParseClients([]byte(clientsFile), secrets)
	if err != nil {
		slog.Error("identity", "err", err)
		os.Exit(1)
	}
	pctx := store.WithTenant(ctx, store.PlatformTenant)
	p, err := idp.New(pctx, idp.Config{Issuer: issuer, Clients: clients, Docs: docs, Svc: svc, FormKey: formKey,
		Product: svc.Theme(ctx).Product, TrustedProxies: svc.TrustedProxies,
		TenantOf: func(ctx context.Context, email string) []idp.Org {
			var out []idp.Org
			for _, t := range svc.TenantsFor(ctx, email) {
				out = append(out, idp.Org{Key: t["key"], Name: t["name"]})
			}
			return out
		},
		Home: func(t string) string { return "/" + t + "/" },
	})
	if err != nil {
		slog.Error("identity", "err", err)
		os.Exit(1)
	}
	h := p.Handler()
	srv := &http.Server{Addr: envOr("ADDR", ":8090"), ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.WriteHeader(http.StatusOK)
			return
		}
		h.ServeHTTP(w, r.WithContext(store.WithTenant(r.Context(), store.PlatformTenant)))
	})}
	go func() { <-ctx.Done(); _ = srv.Shutdown(context.Background()) }()
	slog.Info("identity service", "issuer", issuer)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("identity", "err", err)
	}
}

func serveIdentity(ctx context.Context, svc *app.Service, st store.Store, secret []byte) {
	docs, ok := st.(store.IdPDocs)
	if !ok {
		slog.Error("identity: the store cannot keep its records")
		os.Exit(1)
	}
	issuerT := os.Getenv("IDP_ISSUER")
	clientsT, secrets := envOr("IDP_CLIENTS", "[]"), []byte(os.Getenv("IDP_CLIENT_SECRETS"))
	key := sha256.Sum256(append([]byte("cm-idp-form:"), secret...))
	if !strings.Contains(issuerT, "{tenant}") {
		serveRootIdentity(ctx, svc, docs, issuerT, clientsT, secrets, key[:])
		return
	}
	if _, err := idp.ParseClients([]byte(strings.ReplaceAll(clientsT, "{tenant}", "t")), secrets); err != nil {
		slog.Error("identity", "err", err)
		os.Exit(1)
	}
	var mu sync.Mutex
	providers := map[string]http.Handler{}
	get := func(rctx context.Context, tenant string) (http.Handler, error) {
		mu.Lock()
		defer mu.Unlock()
		if h, ok := providers[tenant]; ok {
			return h, nil
		}
		clients, err := idp.ParseClients([]byte(strings.ReplaceAll(clientsT, "{tenant}", tenant)), secrets)
		if err != nil {
			return nil, err
		}
		tctx := store.WithTenant(rctx, tenant)
		p, err := idp.New(tctx, idp.Config{Issuer: strings.ReplaceAll(issuerT, "{tenant}", tenant), Clients: clients, Docs: docs, Svc: svc,
			FormKey: key[:], Product: svc.Theme(tctx).Product, TrustedProxies: svc.TrustedProxies})
		if err != nil {
			return nil, err
		}
		providers[tenant] = p.Handler()
		return providers[tenant], nil
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.WriteHeader(http.StatusOK)
			return
		}
		tenant, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if !strings.HasPrefix(rest, "idp") || !svc.TenantActive(r.Context(), tenant) {
			http.NotFound(w, r)
			return
		}
		h, err := get(context.Background(), tenant)
		if err != nil {
			slog.Error("identity", "tenant", tenant, "err", err)
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		h.ServeHTTP(w, r.WithContext(store.WithTenant(r.Context(), tenant)))
	})
	srv := &http.Server{Addr: envOr("ADDR", ":8090"), Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	go func() { <-ctx.Done(); _ = srv.Shutdown(context.Background()) }()
	slog.Info("identity service", "issuer", issuerT)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("identity", "err", err)
	}
}
