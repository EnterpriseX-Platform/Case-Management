# Services

One backend image runs as several services, chosen with `MODE` (comma separated).
Each service scales on its own. All of them share one Postgres database.

| Service | `MODE` | Does | Scale by | Replicas |
|---|---|---|---|---|
| web | (frontend image) | User interface | users | 2+ |
| api | `api` | HTTP API: cases, work, studio | users | 2+ (autoscaled on CPU) |
| engine | `engine` | In-process jobs: decision tables | case volume | 2+ (autoscaled on CPU) |
| integration | `integration` | Calls to other systems (connectors, rules) | number/slowness of remote calls | 2+ |
| scheduler | `scheduler` | Timers, SLA goals/deadlines, escalations | — | 2 (one active, one standby) |
| notify | `notify` | E-mail delivery from the outbox, with retries | e-mail volume | 1+ |

`MODE=worker` runs engine, integration, scheduler and notify together, and
`MODE=all` (the default) runs everything in one process, which is handy for development.

## How work moves between services

- **Jobs** carry a queue (`engine` or `integration`). A worker only claims jobs of
  the queues it serves, using `FOR UPDATE SKIP LOCKED` with a lease, so any number
  of replicas share a queue. A slow remote system fills the integration queue but
  never holds up decision tables.
- **The scheduler** takes a Postgres advisory lock before it runs. Standby replicas
  retry every few seconds. If the active one dies, Postgres frees the lock and a
  standby takes over (about a second in the compose test).
- **E-mail** is written to an outbox in the same transaction as the case change.
  The notify service sends it, and retries with backoff up to 8 times before
  marking it failed. Without `SMTP_HOST`, messages are dropped; in-app
  notifications still work.
- **Schema migrations** run under an advisory lock and are recorded in
  `cm_migration`. Replicas that start later run no DDL at all, so they never
  wait on tables that other replicas are using.

## Running

```bash
docker compose up -d --scale engine=3 --scale integration=2
```

On Kubernetes, apply `deploy/k8s/case-management.yaml` once per environment. The
Jenkinsfile then rolls new image tags to every deployment.

Every background service serves `/healthz` and `/metrics` on port 8081.

## Large deployments

| Setting | What it does |
|---|---|
| `DATABASE_READ_URL` | Monitoring and report queries read from a Postgres replica |
| `CM_ARCHIVE_AFTER_DAYS` | The scheduler moves cases closed this many days ago, with their events and work items, to archive tables. Archived cases still open, read-only |
| (automatic) | Daily summary table `cm_metric_daily`, rebuilt on first start and refreshed every 10 minutes, feeds the overview at any volume |
| `EVENTS_NATS_URL` | Publish case events to NATS (JetStream when available). See [EXTENDING.md](EXTENDING.md) |
| `RATE_LIMIT` | Requests per second per user (default 30, burst 2×, 0 = off), per API replica |
| `LOG_FORMAT=json` | One JSON object per log line, each with the request's `trace_id` |

Every request carries a W3C `traceparent` (kept from the caller or created),
which follows it into background jobs and outgoing calls. Responses include
`X-Request-ID`.

Organisations: one deployment serves one tenant (`TENANT`). Several
organisations can share a database and a NATS server, with one set of
services each.

## Observability: event log, Explore, alert rules, reports

Every case event (started, stage changed, work created/completed,
incidents), delivery outcome, SLA escalation, alert and report becomes a
line in `cm_log`. Administrators pick which keys are **labels** (Admin →
Data sources); everything else stays in the JSON line and is reached with
`| json`. Lines are kept for the retention period (default 30 days).

Queries use a LogQL-compatible language:

- selectors `{case_type="claim", level=~"warn|error"}`
- line filters `|= "text"`, `!= "text"`, `|~ "regex"`, `!~ "regex"`
- parsers `| json`, `| logfmt`, `| pattern "<_> <field>"`, `| regexp "(?P<x>...)"`, `| unpack`
- field filters `| duration_ms > 500 and step != "pay"`
- formatting `| line_format "{{.case}} {{.msg}}"`, `| label_format`, `| drop`, `| keep`
- range functions `count_over_time`, `rate`, `bytes_over_time`, `sum/avg/min/max/stddev/quantile/first/last_over_time` (with `| unwrap field`), `absent_over_time`
- aggregations `sum/avg/min/max/count/stddev/topk/bottomk by (...)`, arithmetic and comparisons
- `[$__auto]` (panel step), `[$__range]` (whole time range)

Viewers only see lines from case types their access policy allows.

External Loki-compatible sources are added under Data sources (URL,
tenant, and a secret **name** whose value is `CM_SECRET_<NAME>`; hosts are
limited by `CM_CONNECTOR_ALLOW`). Queries are passed to the source as-is.

PostgreSQL sources take a secret **name** whose value is the connection
string. Queries are SQL, run read-only with a 30 s statement timeout and
at most 10,000 rows. Macros: `$__timeFilter(col)`, `$__timeGroup(col)`,
`$__timeFrom`, `$__timeTo`, `$__interval`. A `time` column gives time
series (text columns become labels, number columns values); a `line` column
gives log lines; otherwise each row is one value labelled by its text
columns.

Alert rules run in the scheduler (every 10 s check, each rule at its own
interval), go pending, fire after their period, notify contact points
(e-mail, webhook) and write `alert.firing` / `alert.resolved` lines.
Silences mute matching rules.

Dashboards can e-mail a text summary daily, weekly or monthly
(`CM_PUBLIC_URL` adds a link to the live dashboard), with the dashboard as
PDF and its tables as Excel attached when chosen (`report.formats`). Reports
are worked out with the owner's access.

API: `POST /api/logs/query`, `POST /api/logs/parse`, `GET /api/logs/labels`,
`GET /api/logs/variable`, `GET /api/logs/context`, `GET|PUT /api/logs/sources`,
`GET|PUT /api/observability`, `GET /api/alerts`, `PUT|DELETE /api/alerts/{id}`,
`POST /api/alerts/preview`, `PUT /api/alerts-contacts`, `PUT /api/alerts-silences`,
`POST /api/dashboards/{id}/report`.

## Reports and exports (PDF, Excel)

Everything is generated in the API service in pure Go, so the distroless
image needs nothing extra: Excel with excelize, PDF with gopdf and the
embedded Sarabun font (`backend/assets/fonts`, SIL Open Font License 1.1),
which covers Latin and Thai. Thai lines break between syllable clusters (a
consonant keeps its marks and vowels); marks use the font's own placement,
so stacked marks are acceptable rather than typeset to print standard.
Charts in server PDFs are drawn from the same numbers the screen plots
(bars and lines). In the browser, Print on a dashboard (or list) uses a print
stylesheet that hides the app chrome, for "Save as PDF" of exactly what is on
screen; the server PDF is what scheduled e-mails carry.

- **Case list**: Cases (workspace) and Operations > Cases export the current
  filters to Excel or PDF with chosen columns (case number, title, type,
  stage, status, created, updated, due, assignee, created by, age, cycle
  time, organisation when a case type has an organisation field, any data
  field). Only cases the person may view are included; data fields are
  redacted as on screen. Up to 20 000 rows.
- **Dashboards**: PDF of all panels with title, time range and variable
  values; Excel of all table data (one sheet per panel) or of one panel.
- **Report templates** (Dashboards > Reports): admins define a case type,
  period (relative), filters, columns, grouping (opened/closed per day, week
  or month, case type, stage, status, assignee, organisation, a data field)
  and summed columns, and share them with roles. Anyone it is shared with can
  run it on screen for any period and export it; each person sees only the
  cases they may view. A schedule e-mails it (daily, weekly, monthly) with
  PDF and/or Excel attached, run as the template's owner. Templates are
  stored as documents (`cm_doc` kind `report_template`); no migration.
- Attachments travel in the outbox message; the notify service sends a
  multipart e-mail (`SMTP_*` as for other mail).

API: `GET /api/exports/columns`, `POST /api/exports/cases?format=xlsx|pdf`
(body: filter and `columns`), `GET /api/dashboards/{id}/export?format=pdf|xlsx`
(`from`, `to`, `process`, `panel`, `var-<name>`), `GET /api/report-templates`,
`GET|PUT|DELETE /api/report-templates/{id}`, `POST /api/report-templates/{id}/run`
(JSON, or a file with `format`; `preview` as the id runs an unsaved template
from the body, admins only), `POST /api/report-templates/{id}/send`.

## Sign-in

Three modes, chosen at start:

- `AUTH=local`: built-in e-mail and password accounts (bcrypt hashes, signed
  server-side sessions, 15-minute lock after 5 wrong passwords or codes). The first
  administrator is created from `ADMIN_EMAIL` / `ADMIN_PASSWORD` on the first
  start and gets the first sign-in role mapped to administrator rights
  (`CM_ADMIN_ROLES`). Administrators add accounts with temporary passwords
  (changed at the first sign-in) under Users & queues → Sign-in, and can open
  self sign-up with the roles new accounts get.
- `OIDC_ISSUER=...`: any OpenID Connect provider.
- neither: development headers, with account picking on the sign-in page.

## Attachments

Files are uploaded on a task form (a `file` field; one file when the field's
`max` is 1, otherwise several) or on the case page (Files tab).

- Storage: PostgreSQL `bytea` in `cm_file` by default; set `CM_FILES_DIR` to keep
  content in a directory instead (metadata stays in the database).
- Limits: Admin > Files sets the largest size (default 25 MB) and accepted
  extensions (default office, PDF, image, text, CSV, zip). Empty files are refused.
- Each file keeps a SHA-256 checksum, size, uploader and time. Delete is soft and
  needs a reason.
- Access follows the case: whoever may view the case may list, open and upload.
  A file uploaded from a form before it belongs to a case is visible to the
  uploader only until the case data references it.
- Every preview and download is written to the audit log (person, time, IP).
  Upload and delete are audited too.

API: `POST /api/files` (multipart `file` parts, optional `caseId`),
`GET /api/cases/{id}/files`, `GET /api/files/{id}` (`?preview=1` shows PDF and
images inline, everything else is an attachment), `GET /api/files/{id}/info`,
`POST /api/files/{id}/delete` `{reason}`, `GET /api/files/limits`.

## Search

`GET /api/search?q=&caseType=&status=&from=&to=` (dates `yyyy-mm-dd`, `to`
inclusive) and the search box in the top bar.

- Indexed per case in `cm_search`: number, title, every text value of the case
  data, remarks recorded with steps, file names and extracted file text (plain
  text, CSV, DOCX, XLSX shared strings; PDF text drawn with simple fonts only,
  other PDFs are found by file name).
- Matching is by substring on a `pg_trgm` trigram GIN index, so words in scripts
  written without spaces match partially. Query syntax: words are ANDed,
  `"quoted phrase"`, `a OR b`, `-exclude`.
- Ranking: trigram word similarity plus recency. Results show a snippet with the
  matches marked.
- Only cases the person may view are returned; fields hidden from them are left
  out of matching and snippets.
- The index catches up on its own: each search first re-indexes cases whose
  revision changed (up to 2000 per call). The in-memory store has a simple
  substring fallback.

### Organisations

Admin → Organisations keeps the organisations people belong to: code, name,
type (categories set on the Types tab), active, effective from / to. Other
records refer to an organisation by its **code**, never by an internal id, so
a code keeps its meaning across effective periods. Import a CSV with the
header `code,name,type,active,effectiveFrom,effectiveTo` (dates
`YYYY-MM-DD`; only code and name are required); "Check" validates the file
and nothing is written while any row has a problem.

Each person belongs to exactly one organisation (`organization` on the
profile, set by administrators under Users & queues or at registration).
A new case records its requester's organisation (`organization` on the
case; child cases started by the system inherit the parent's).

Access by organisation is an access-policy option, not a fixed rule: in
Admin → Access an entry can be limited to "Own organisation's cases"
(`ownOrganization: true` on the entry, combinable with other conditions).
Give external roles such an entry and internal staff roles an entry without
it; external people then see only their organisation's cases (403 on
others).

The system right **Organisation administrator** (`orgadmin` in Access →
System roles, mapped to your own role name) lets a person approve
registrations and manage the people of their own organisation only (Admin →
Organisation users: active, user type, contact details, second-factor
reset). They cannot change people who hold another system right.

API: `GET /api/organizations?q=`, `PUT|DELETE /api/organizations/{code}`,
`POST /api/organizations/import` (`{csv, dryRun}`),
`GET|PUT /api/organization-settings`, `GET /api/org/users`,
`PUT /api/org/users/{id}`.

### Self-registration

Users & queues → Sign-in → Self sign-up:

- **New accounts**: active at once (the earlier behaviour), active after
  e-mail confirmation (`approval: "auto"`), or e-mail confirmation then
  approval (`approval: "approval"`).
- **User types**: the choices registrants see, each mapped to roles.
- **Organisation required**: registrants pick their organisation (searched
  by code or name; only organisations in effect are offered).

Registrants give name, e-mail, phone, position, user type, organisation and
a password. A confirmation link (valid 48 hours) is sent through the outbox.
With approval, the organisation's administrators and the system
administrators get a notification and decide under Admin → Registrations;
the registrant is e-mailed the result. Accounts stay inactive until then.

API (public): `GET /api/auth/signup-options`, `GET /api/auth/organizations?q=`,
`POST /api/auth/signup`, `POST /api/auth/verify` (`{token}`).
API: `GET /api/registrations?status=`, `POST /api/registrations/{email}/approve|reject`.

### Second factor (built-in sign-in)

Admin → Sign-in security → Second factor: off, optional, or required (for
everyone or for chosen roles).

- **Authenticator app** (RFC 6238 TOTP: SHA-1, 6 digits, 30 seconds, one
  step of clock drift either side, each code accepted once). People set it
  up on My profile by scanning the QR code (drawn in the browser, no
  third-party service) and confirming a code; they get 8 single-use recovery
  codes, stored only as hashes.
- **Codes by e-mail** (when the setting is on): a 6-digit code valid for 10
  minutes, sent through the outbox.

Sign-in asks for the code after the password. Wrong codes count towards the
same lock-out as wrong passwords (5 attempts, 15 minutes). When the second
factor is required and not yet set up, the session reaches only the set-up
routes until it is done. Administrators (and organisation administrators,
for their own people) can reset someone's second factor; the reset is in
the audit log.

API (public, with the `ticket` from the login reply): `POST /api/auth/mfa`
(`{ticket, method: totp|recovery|email, code}`), `POST /api/auth/mfa-code`.
API: `GET /api/auth/mfa/status`, `POST /api/auth/mfa/totp/start|confirm|remove`,
`POST /api/auth/mfa/recovery`, `POST /api/auth/mfa/email`,
`POST /api/users/{id}/mfa-reset`.

With `OIDC_ISSUER` the second factor is the identity provider's job:
configure it there (most providers can require it per application or per
group). A national digital identity service that speaks OpenID Connect is
connected the same way as any other provider: register this system as a
client, set `OIDC_ISSUER`, the client id and redirect URL, and map the
provider's role or group claim to sign-in roles. Ask for the assurance
level your services need (for example through `acr_values`) and keep the
people's organisation on their profile, since the provider usually does
not send it.

### Sessions, password policy, sign-in log

Admin → Sign-in security also sets:

- **Sessions**: idle timeout (default 30 minutes) and absolute lifetime
  (default 12 hours). Sessions are kept on the server, so signing out ends
  them (`POST /api/auth/logout`).
- **Password policy**: minimum length (default 8), required character
  classes (of lower case, upper case, digits, symbols), number of earlier
  passwords that may not be reused, expiry in days (an expired password must
  be changed at the next sign-in).
- **Trusted proxies**: addresses or CIDR ranges whose `X-Forwarded-For` is
  believed for the client address; otherwise the direct peer address is used.

Admin → Sign-in log lists every attempt (success, wrong password, locked,
code requested, wrong code, inactive account) with time, e-mail, address and
browser; filter by e-mail, address, result and dates, and export CSV
(`GET /api/signins?email=&ip=&result=&from=&to=&format=csv`). Stored in
table `cm_signin` (migration 020).

Every response carries `X-Content-Type-Options: nosniff`,
`X-Frame-Options: DENY`, `Referrer-Policy: strict-origin-when-cross-origin`
and a content security policy (`default-src 'none'; frame-ancestors 'none'`
for the API); `Strict-Transport-Security` is added when the request came
over HTTPS (directly or `X-Forwarded-Proto: https`).
