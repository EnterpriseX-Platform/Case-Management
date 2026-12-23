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
tenant, and a secret **name** whose value is `CM_SECRET_<NAME>`, or
`CM_SECRET_<ORGANISATION>__<NAME>` outside the home organisation; hosts are
limited by `CM_CONNECTOR_ALLOW`). Queries are passed to the source as-is.

PostgreSQL sources take a secret **name** whose value is the connection
string; every host in it must be allowed by `CM_CONNECTOR_ALLOW` too. Queries are SQL, run read-only with a 30 s statement timeout and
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
- neither: development headers, with account picking on the sign-in page. With
  `DATABASE_URL` set this mode has to be asked for (`AUTH=dev`); otherwise the
  server does not start.

Sessions of `AUTH=local`: pages get the session in a cookie that scripts cannot
read (`HttpOnly`, `SameSite=Strict`, one per organisation; `Secure` when
`PUBLIC_URL` is https). A change asked for with the cookie needs the header
`X-CM`, which other sites cannot send. Programs sign in at
`POST /api/auth/login` and send the token as `Authorization: Bearer …`.

Every page has a Content-Security-Policy: only the application's own scripts
run. `FRAME_ANCESTORS` (web app) lists other sites that may show the application
inside their pages, separated by spaces; none by default.

A person's e-mail address is for messages only and never decides who they are.
A new address counts after the link sent to it is opened. Accounts of an outside
sign-in are tied by issuer and subject on the first sign-in; Users → Untie single
sign-on starts over. When a second factor is required, the outside sign-in has to
confirm one (`amr`), or an administrator accepts it without under Security.

## Audit trail

An action and its audit entry are written in one transaction: when the entry
cannot be written, the action does not happen, and a file or a field whose
viewing is logged is not shown.

## Conditions on forms

Conditions are worked out by the page and again by the server. The page reads the
expression itself (`frontend/src/lib/expr.ts`) and never runs it as a script. Both
sides are held to the same examples,
`backend/pkg/engine/testdata/expressions.json`:
`go test ./pkg/engine` and `npm test` in `frontend`.

## Attachments

Files are uploaded on a task form (a `file` field; one file when the field's
`max` is 1, otherwise several) or on the case page (Files tab).

- Storage: PostgreSQL `bytea` in `cm_file` by default. `CM_FILES_DIR` keeps the
  content in a directory, `CM_S3_BUCKET` in an S3 bucket (`CM_S3_ENDPOINT`,
  `CM_S3_ACCESS_KEY`, `CM_S3_SECRET_KEY`); details stay in the database. Files
  written before a change are still read from where they are.
- Encryption: with `CM_DATA_KEY` set, each file has its own key, itself locked
  with the data key. Losing the data key loses the files: keep a copy of it
  apart from the backups. The text taken out of files for searching and the
  search index are not encrypted by the application.
- Virus check: with `CM_CLAMD` (`host:3310`) every upload is checked by clamd.
  When clamd does not answer the file waits and cannot be opened until it was
  checked. A file whose content is not what its extension says is refused.
- Versions: a file of a case can be replaced by a newer version; the earlier
  ones stay. A file is internal, public or confidential; the text of a
  confidential one is not found by searching.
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
`POST /api/files/{id}/version`, `PUT /api/files/{id}/class`,
`POST /api/files/{id}/delete` `{reason}`, `GET /api/files/limits`.

## Audit trail

Every change and its audit entry are written in one transaction. Entries are
numbered and sealed in a chain, so a changed, missing or later added entry is
found by the check (Admin > Audit log, and by itself every day). Values of
fields marked as personal are locked with the key of the case; destroying the
case destroys the key. Read by administrators and the right `cm:auditor`;
owners, auditors and data protection officers of an app read that of the app.

## Computer traffic data

Every call to `/api/` is noted: account, address, method, path without its
query, result, program, first and last time and how often. Batches are written
every 10 seconds (and at shutdown), can only be added, and form a chain that
Admin > Audit log > Computer traffic data checks. They are kept 90 to 730 days
(Admin > Sign-in security). Pages served by the web server and what the ingress
or firewall sees are not in here: keep those logs too, and keep the servers'
clocks on standard time.

## Confirming who one is before an important step

A step can ask whoever sends it to prove again who they are ("Ask who sends it
to confirm again" in the stages, or on Screens & routing). With a password
here: the password, and the code of the authenticator app when one is set up.
Signed in elsewhere: a code by e-mail. `/complete` answers 428 without it. The
proof holds five minutes and for that work only; wrong tries count as failed
sign-ins; the code goes to the address an administrator or the sign-in provider
gave, not to one the person chose since. Other systems and the public cannot
send such a step. The audit entry of the step says how and when it was
confirmed. A published version cannot lose the setting.

## E-mail of an organisation

Admin > E-mail sets the sender's name, the address for answers and the words of
each kind of e-mail. `From` may be another address only when its domain is in
`SMTP_FROM_DOMAINS`, which whoever runs the platform sets after preparing SPF
and DKIM of that domain. Each domain belongs to one organisation:
`agency-a.go.th,agency-b=agency-b.go.th` gives the first to the home
organisation and the second to `agency-b`. The server and its account
(`SMTP_*`) are one for the platform. E-mails about signing in keep fixed words.

## On the home screen of a phone

The site, or the app that is open, can be installed (profile page, or the
browser's own menu) with its name, colours and logo. Nothing is kept on the
device: without a connection it does not open.

## Evidence for assessments

Admin > Evidence shows what the system finds about its own measures, takes the
organisation's word on what no system can see, and reads in the checklist of a
standard (Excel or CSV: standard, number, question) to answer line by line. It
never says that a standard is met.

## Backup, and practising the restore

`deploy/backup/backup.sh` writes the database, the files kept in a folder, and
checksums. It needs a database account that may read every row (superuser or
`BYPASSRLS`): the application's own account cannot make a whole backup, because
the database shows it one organisation at a time. Keep `CALLBACK_SECRET` and
`CM_DATA_KEY` apart from the backups; without them files and personal data in
the audit trail cannot be read. Files in a bucket need versioning and
replication of the bucket.

`deploy/backup/restore-check.sh` restores the newest backup into an empty
database on another server and runs `cm check-restore` on it: the audit trail
must be whole, a sample of files must open and be what was sent in, and no
table may be empty that has rows in the real system. The result is kept in the
real system for the evidence set. Run it on a schedule, for example monthly.

## Personal data

Admin > Personal data: requests (30 days) and breaches (72 hours), the register
of purposes, the notice, the record of processing and the destruction of old
cases. A field says that it is personal and for which purpose (Studio > Case
data); a form asks with a "Question for consent". A consent belongs to the case
it was asked in. Taking it back puts the values away, erases them, or leaves it
to an officer, as the purpose says. This reaches the letters issued in the
case too; of a table with the rounds of a step only the column concerned goes
blank, and its heading says why. The letter's entry in the audit trail stays;
new entries name the letters that changed or got it back. Saying yes again, in "my
data" or in a form of the case, brings back what was put away, but not what
another consent still forbids. Destroying needs a second person, skips
cases on legal hold and leaves the number, the dates and the register entry.
The sign-in log is kept 365 days (Admin > Sign-in security, at least 90).

## Public services

A micro app with a public form can be opened to people without an account
(App > Micro apps). They send it in at `/{organisation}/public` and get a code
that follows the case: where it is, what is asked of them, results, their
consents and questions about their data. The code and the ticket of a form are
sent in a body or header, never in an address, so they stay out of logs.
Sending, uploading and wrong codes are limited per address.

## Rights that end, and going through them

App > Who uses it: a person let in by name can have a last day. The right ends
at that moment; within a minute the person is taken off the list and the work
they held goes back to the role. The same page shows when each person was last
here, and the owner confirms the list ("I have checked who is listed here"). It
asks again after six months. Both are in the audit trail, with the list as it was.

## Letters

Studio > Letters holds templates: text with `{{field}}` where the data of the
case goes, and `{{case.number}}`, `{{case.title}}`, `{{case.created}}`,
`{{letter.no}}`, `{{letter.date}}`, `{{letter.by}}`, `{{org.name}}`. A letter is
issued on the case (Files tab) once everything it names is filled in. It gets a
number and keeps its values when the case changes. Nobody can issue or open a
letter that holds a field hidden or masked for them.

Each letter carries a QR code for `/{organisation}/public/verify`. The check
tells the number, the date, whether the letter still counts and the fields
chosen in the template. Letters of test cases have no code. A letter is printed
from the browser. It is not an electronic signature.

## What keeps a version from running

`GET /api/versions/{id}/problems` lists it with the place to put it right; the
Studio shows the same list. A version with problems cannot be submitted,
approved or published.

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
`POST /api/auth/signup`, `POST /api/auth/verify` (`{token}`) (on a site `{token, password}`, which signs in).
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

### Forgotten password

With SMTP and the web address set (`PUBLIC_WEB_URL`, else `CM_PUBLIC_URL`) the
sign-in page offers a link by e-mail: valid 30 minutes, once, and at most one
every two minutes to an address. The answer never says whether the address is
known. The address of the link comes from the setting only, never from the
request. A new password ends every session of the person; the second factor is
still asked.

### Other systems

The owner of an app lets another system in at App > Who uses it > Other systems:
a name, roles of the app and an end within a year. The secret (`cms_…`) is
shown once and kept only as a hash. The system sends it as
`Authorization: Bearer …` and reaches `/api/cases`, `/api/work` and `/api/files`
of that app only. What it does stands in the audit trail under its own name.
Ending it works at once.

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
