# Plan to bring Case Management to parity with Pega / IBM BAW

> Document status: draft for decision · 26 Nov 2026
> Scope: shared product (no customer data) · Go backend · Next.js frontend · IBM Carbon · English as the primary language

---

## 1. Summary

The system currently has a **working workflow core**: BPMN engine, yearly versions, role-based work, basic forms, import, and screens for all 5 roles (~7,300 lines of code).
But it is **not yet a case management platform** in the Pega / BAW sense, because it lacks 3 core pillars:

| Pillar | What is missing |
|---|---|
| **Case model** | Still a "process with a case number": no stage, case data model, documents, comments, relationships between cases, or user-chosen work (optional action) |
| **Low-code studio** | Tools are separate pages; nowhere to design data model, rules, decision tables, SLA, routing, integration, persona, and nowhere that brings the whole app together |
| **Monitor / operations** | Only a backlog table; no live process monitor, heatmap, SLA dashboard, error case handling, reports, or performance analysis |

This plan splits the work into **6 phases over ~24 weeks** (team of 3–4 or equivalent). Each phase delivers something usable and has clear acceptance criteria.

---

## 2. Reference capability study

### 2.1 Pega Platform (Infinity / Constellation)

| Area | Key capabilities |
|---|---|
| Case lifecycle | Case type made of **Stage → Process → Step** · primary / alternate stage · resolution stage · conditional stage skipping · optional action (user adds work along the way) · optional process |
| Case hierarchy | parent / child case · spin-off case · wait for child (all / any / specific) · related case · case dependency |
| Data | data object (case data model) · data reference / page list · data page (cached external data) · calculated field (declare expression) · validation rule |
| UI | Constellation: views composed from templates (form / details / table / tabs) · no HTML · persona-based portal · responsive · localization |
| Rules | When rule · decision table · decision tree · map value · declare expression · validate rule · rule versioning / ruleset |
| Assignment | routing to person / work queue / skill / workload (balanced) · get next work · pull/push · delegation · reassign · bulk action |
| SLA | goal / deadline / passed-deadline · urgency · escalation action (notify, move queue, raise urgency) · SLA at case / stage / step level |
| Collaboration | pulse (comments, @mention) · follow case · attachments with category · inbound email opens/continues a case · notification (email, in-app, push) |
| Integration | REST / SOAP connector · data page · service (expose REST) · queue processor · job scheduler |
| Studio | **App Studio** (business): case designer, data designer, UX, persona, channel · **Dev Studio** (technical) · branch / merge · test case / scenario test · deployment pipeline |
| Ops / Insight | **Insights** (drag-and-drop reports, chart, dashboard) · Process Mining · case explorer · broken process queue · Admin Studio (agents, queue, log) · PDC monitor |
| Security | access group · role · privilege · attribute-based access (ABAC) · field-level security · audit trail |

### 2.2 IBM Business Automation Workflow (BAW) + Case Manager

| Area | Key capabilities |
|---|---|
| Process | Full BPMN 2.0 · process app / toolkit (reusable) · snapshot = version · instance migration · process inspector (view tokens, edit data, retry, move) |
| Case | case type · **case property** · **case folder** (FileNet documents) · **discretionary task** (user-created work) · condition-started activity (precondition) · stage · case history / timeline |
| UI | **Coaches** (low-code screens from reusable views) · Process Portal · Workplace · built-in dashboard |
| Rules | ODM / decision service · BAW decision table |
| Ops | **Process Inspector** · **Performance Data Warehouse** · tracking group · team performance dashboard · SLA / KPI · process federation |
| Integration | REST / SOAP / JDBC / event emitter · external activity · Automation Services |
| Governance | process app versioning · track (branch) · approval before deploy · per-environment environment variables |

### 2.3 Capabilities both share (= the minimum for "full feature")

1. Case model with its own **stage** and **data model**
2. **One low-code studio** covering the whole app (case, data, UI, rule, SLA, routing, integration, persona)
3. **Work management**: work queue, get-next-work, skill / workload routing, delegation, bulk action
4. Multi-level **SLA + escalation**
5. **Documents + comments + notifications** on a case
6. **Process inspector**: fix stuck / errored instances
7. Built-in **monitor + report + dashboard**
8. **Versioning + migration + cross-environment deploy**
9. **Security** at role / attribute / field level + audit

---

## 3. Capability comparison (gap)

Legend: ✅ complete · 🟡 partial · ❌ none

| # | Capability | Pega | BAW | Ours | Current status notes |
|---|---|---|---|---|---|
| 1 | BPMN engine (token, gateway, event, sub-process, MI, call) | 🟡 | ✅ | ✅ | All MVP nodes pass tests |
| 2 | Stage (case lifecycle) | ✅ | ✅ | ❌ | Flow only |
| 3 | Case data model (typed fields, shared by all forms) | ✅ | ✅ | ❌ | Stored as free-form vars |
| 4 | Calculated field / validation rule | ✅ | ✅ | ❌ | |
| 5 | Parent / child / related case | ✅ | ✅ | 🟡 | Call activity + parent id exist; no UI to create/link |
| 6 | Optional action / discretionary task | ✅ | ✅ | ❌ | |
| 7 | Drag-and-drop form designer + layout + section | ✅ | ✅ | 🟡 | Can add fields; no drag-and-drop/section/tab |
| 8 | Reusable view / screen (template) | ✅ | ✅ | 🟡 | 12-column screen layout exists |
| 9 | Persona portal (role-based home page) | ✅ | ✅ | 🟡 | Role-based menu but fixed home page |
| 10 | Decision table / when rule | ✅ | ✅ | ❌ | Only gateway expressions and calls to an external rule engine |
| 11 | Routing: queue / skill / workload / get-next | ✅ | ✅ | 🟡 | Role queue + claim only |
| 12 | Delegation / out-of-office | ✅ | ✅ | ❌ | |
| 13 | Bulk action | ✅ | ✅ | ❌ | |
| 14 | SLA goal / deadline / escalation | ✅ | ✅ | 🟡 | SLA → due date; no goal / escalation |
| 15 | Business calendar (holidays / working hours) | ✅ | ✅ | ❌ | SLA counts calendar time |
| 16 | Attachments + document categories + preview | ✅ | ✅ | ❌ | Forms store file name only |
| 17 | Comments / @mention / follow | ✅ | 🟡 | ❌ | |
| 18 | Notifications (email / in-app) | ✅ | ✅ | ❌ | |
| 19 | Full case search + saved filters | ✅ | ✅ | 🟡 | 3 filters |
| 20 | Integration designer (REST connector, data page) | ✅ | ✅ | 🟡 | Service task can call a URL; no design/mapping screen |
| 21 | Expose API / outbound webhook | ✅ | ✅ | 🟡 | REST yes · webhook no |
| 22 | All-in-one App Studio | ✅ | ✅ | ❌ | Separate tools |
| 23 | Test flows in studio (run / step-through) | ✅ | ✅ | ❌ | |
| 24 | Version + approval + migration | ✅ | ✅ | ✅ | diff / dry-run / mapping available |
| 25 | Cross-environment promote (export/import app) | ✅ | ✅ | 🟡 | Pack import exists; no app export |
| 26 | Live process monitor on the diagram | ✅ | ✅ | ❌ | |
| 27 | Process inspector (fix instance / retry / edit data) | ✅ | ✅ | 🟡 | Can move step + cancel |
| 28 | Error / incident queue | ✅ | ✅ | ❌ | Instances fail silently |
| 29 | SLA dashboard / workload / throughput / cycle time | ✅ | ✅ | ❌ | Backlog table only |
| 30 | Report builder + export | ✅ | ✅ | ❌ | |
| 31 | Process mining (variants, bottlenecks) | ✅ | 🟡 | ❌ | |
| 32 | RBAC + ABAC + field-level security | ✅ | ✅ | 🟡 | Roles only |
| 33 | Complete audit trail | ✅ | ✅ | ✅ | |
| 34 | Multi-tenant | ✅ | 🟡 | 🟡 | Schema supports it; not truly isolated yet |
| 35 | Localization (multiple languages) | ✅ | ✅ | ❌ | English only |
| 36 | Import from other systems (BPMN / Pega / Excel) | — | 🟡 | 🟡 | BPMN, pack, CSV, XLSX |
| 37 | On-premise install (container, HA, backup) | ✅ | ✅ | ❌ | |

**Summary:** complete 3 / 37 · partial 15 / 37 · none 19 / 37

---

## 4. Target architecture

```
                 ┌──────────────── Next.js (Carbon) ────────────────┐
                 │ App Studio │ Workspace (persona) │ Monitor │ Admin │
                 └──────────────────────┬───────────────────────────┘
                                        │ REST + SSE (live)
┌───────────────────────────── Go API ──┴─────────────────────────────────┐
│ Studio svc   │ Case svc     │ Work svc      │ Monitor svc │ Admin svc   │
│ (model,ver,  │ (stage,data, │ (queue,route, │ (metrics,   │ (tenant,IAM,│
│  test-run)   │  docs,notes) │  SLA,deleg.)  │  inspector) │  env,export)│
├──────────────┴──────────────┴───────────────┴─────────────┴─────────────┤
│ Case engine = Stage layer ▸ BPMN token engine (existing) ▸ Rule engine  │
│ Event bus (outbox in Postgres → LISTEN/NOTIFY / NATS)                   │
│ Workers: timer · SLA · connector retry · notification · metrics rollup  │
├─────────────────────────────────────────────────────────────────────────┤
│ PostgreSQL (case, work, event, metric) · Object store (S3/MinIO)        │
│ Full-text search (Postgres FTS → OpenSearch later)                      │
└─────────────────────────────────────────────────────────────────────────┘
```

Principles:
- **Case engine wraps the BPMN engine**: stage is the upper layer; each stage can have ≥ 1 process (BPMN) running on the existing engine, not rewritten
- **Everything designed in the studio is a versioned "artifact"**: case type, data type, view, rule, SLA, routing, connector combine into a single **Application version** using the existing draft → review → publish cycle
- **Event outbox**: every case and work change writes an event to a table, used for live monitor, reports, notifications, webhooks and process mining from one source
- **Monitor does not query live work tables**: a worker rolls up per-minute/hour/day metrics into metric tables

---

## 4.1 Our own workflow engine (decided: no Temporal / Camunda / Flowable)

### Why build our own
- **No vendor lock-in** on license (Camunda 8 went commercial), infra (Temporal needs a cluster + Cassandra/Postgres + workers) or authoring style (Temporal writes flows as code, which conflicts with low-code)
- **Case management needs more than BPMN**: stage, optional action, discretionary task, CMMN-style sentry, multi-level SLA, human instance repair. No off-the-shelf engine covers all of it; we would have to write the upper layer anyway
- **Easy on-premise install for government customers**: a single Go binary + Postgres, no extra broker or cluster
- The existing core already works (token engine, all MVP nodes pass tests); extending it is cheaper than migrating

**Avoid locking into ourselves too:** flow definitions are stored as **standard BPMN 2.0** (+ `cm:` attributes) and can always be imported/exported with other tools

### Design principles
1. **Engine is a pure function**: `(definition, instance, trigger) → (instance', effects)`; it never touches the DB or network itself, so it can be tested, simulated, replayed and moved to other storage (this structure already exists)
2. **Every outbound task is an async job**: service task, connector, email, webhook no longer run inside the case transaction
3. **Exactly-once per step internally, at-least-once + idempotency key externally**
4. **Append-only event log** per instance is the source of truth; snapshot is only a cache
5. **No irreplaceable dependencies**: Go stdlib + pgx + an expression evaluator behind our own interface

### Engine layers
```
┌ Case layer ─────────────────────────────────────────────┐
│ stage · sentry (entry/exit conditions) · optional action │
│ · discretionary task · child case · case-level SLA       │
├ Process runtime (BPMN token engine) ────────────────────┤
│ token · scope · gateway · event · MI · compensation      │
├ Definition compiler ────────────────────────────────────┤
│ BPMN XML → validated graph + cache by checksum           │
├ Job executor ───────────────────────────────────────────┤
│ connector · long script · notification · retry/backoff · │
│ incident · lease + heartbeat · SKIP LOCKED               │
├ Scheduler ──────────────────────────────────────────────┤
│ timer · SLA · business calendar · cycle                  │
├ Persistence ────────────────────────────────────────────┤
│ instance snapshot (+revision) · event log · job · timer  │
│ · outbox (all in Postgres, in a single transaction)      │
└─────────────────────────────────────────────────────────┘
```

### Current engine weaknesses to fix (checked against actual code)
| # | Problem | Impact | Fix |
|---|---|---|---|
| E1 | Case saved as a whole blob with no revision check | Two users submitting work on the same case at once lose data | `revision` + `UPDATE … WHERE revision = $n` · auto-retry on conflict |
| E2 | Service task makes HTTP calls inside the transaction | Long-held transactions, duplicate calls on rollback, slow external systems slow the whole system | Change to a job: token waits in `job` state → worker runs it → result returns as a trigger |
| E3 | Non-BPMN errors mark the whole instance `failed` | Case dies permanently | Create an **incident** on that token; the rest of the case continues · retry / edit data / skip |
| E4 | History stored inside the instance (grows unbounded) | Long cases get slow | Move to a separate event log table |
| E5 | Cross-case messages delivered by scanning every case | Slow with many cases | Subscription table (message name + correlation key → token) |
| E6 | No compensation, transaction, complex gateway, event sub-process yet | BPMN incomplete | Do in phases 1–2 by priority |
| E7 | No benchmark | Limits unknown | Set targets and measure every release |

### Engine quality criteria
- **Conformance**: pass the BPMN MIWG sample suite for import/export and per-node scenario tests for every node declared supported
- **Durability**: kill the process mid-job / mid-transaction and the case must continue correctly, no duplicates, no loss (chaos test in CI)
- **Concurrency correctness**: test 100 goroutines submitting work on the same case → 1 succeeds, the rest get a conflict
- **Performance (1 node, standard Postgres)**: ≥ 200 steps/second · timer drift ≤ 10 seconds · with 1 million cases in the database, work still opens in < 300 ms
- **Replay**: rebuilding an instance from the event log always matches the snapshot (property test)

### What we do not build ourselves
- Expression evaluator: use an existing library (expr-lang) behind an `Evaluator` interface; can switch to FEEL later
- Database: Postgres only, no Kafka/NATS required (can be added later via outbox)
- BPMN modeler: bpmn-js (open source, bpmn.io's MIT-like license), frontend only

---

## 4.2 UX/UI: usable by both business users and developers

### Concept: one studio, two modes, on the same model
Both modes edit **the same set of artifacts** (case type, data, view, rule, connector), not two systems. Business users draft, developers extend, with no conversion back and forth (same approach as Pega App Studio / Dev Studio)

| | **Business mode** (default) | **Developer mode** |
|---|---|---|
| Users | process owners, BA | developers, architects |
| Case / flow | Stage bar + drag-and-drop step cards · add steps from a ready-made menu (approve, fill form, forward, wait for document, call system) | Full BPMN with every element · XML editable · view token path |
| Data | Field table in plain language (name, type, required) | Complex types, references, calculated expressions, search indexes |
| UI | Drag fields into templates (form, details, tabs) · preview by persona | Define components, inject custom widgets (React) via SDK |
| Rule | Spreadsheet-style decision table · menu-built conditions ("amount greater than 1,000,000") | Expression editor + autocomplete + test cases |
| Integration | Pick a ready-made connector → map fields by drawing lines | Custom REST/GraphQL, pre/post-call scripts, secrets, retry policy |
| Quality | Completeness checklist ("this step has no assignee yet") | lint, unit/scenario test, diff, branch, CI |
| Publishing | "Submit for approval" button | export/import app, cross-environment pipeline, API |

### UX principles for business users
1. **No BPMN knowledge needed**: they see only stages and steps in business language; the system converts to BPMN
2. **Configure from menus, no expression typing**: conditions, assignees and SLA are picked from lists that reference the real data model
3. **Instant feedback**: persona-based screen preview and a **Run** button to simulate a case inside the studio
4. **Catch mistakes before publishing**: automatic completeness checks; cannot publish while red flags remain
5. **Always reversible**: undo/redo, per-artifact edit history, drafts separate from what is live
6. **Start from templates**: approval request, complaint, procurement, onboarding, etc.
7. **Carbon + existing rules**: system dropdowns/drag-and-drop boxes, no loading spinners, no how-to text on screens

### Developer tools
- **CLI `cm`**: pull/push the app as files (YAML + BPMN) → stored in git, reviewable
- **SDK**: Go (custom connector, job handler) · TypeScript (custom widget, embed work screens in other systems)
- **Complete API + OpenAPI spec** · outbound webhooks · event stream
- **Local dev**: `docker compose up` runs the whole system · hot reload of apps edited in the studio
- **Test framework**: scenario tests written in YAML/Go, run in CI

---

## 4.3 Architecture for high workload

### Targets (tested before announcing)
| Metric | 1 node | cluster (3–5 nodes) |
|---|---|---|
| Steps processed by the engine | ≥ 200 / second | ≥ 2,000 / second |
| Concurrent open cases (active) | 1 million | 10 million+ |
| Concurrent users | 2,000 | 20,000 |
| Open worklist / case page | p95 < 300 ms | p95 < 300 ms |
| Timer drift | < 10 seconds | < 10 seconds |

### Principles
1. **Stateless API** → scale replicas horizontally behind a load balancer
2. **Split processes by role** (one codebase, mode chosen at runtime): `api` · `engine-worker` · `job-worker` · `scheduler` · `projector` (builds read/metric tables) — scale each part to its actual load
3. **Partition by case id**: work for the same case runs on the same worker in order (hash partition + lease) → no conflicts, no broad locks
4. **CQRS**: write to write tables (instance, event) · read from read tables built by the projector (worklist, case list, metric) → fast screens without lock contention with the engine
5. **Postgres first, scale later**: partition large tables by month (event, history) · read replicas for reports · archive closed cases to cold storage · connection pool (pgbouncer)
6. **Outbox → event bus when needed**: start with Postgres LISTEN/NOTIFY · switch to NATS JetStream / Kafka under high load without changing the engine
7. **Backpressure + rate limit**: job queue has a per-connector cap · slow external systems do not drag down the whole system (circuit breaker)
8. **Cache**: compiled definitions, data pages, user permissions (in-memory + invalidation via events)
9. **Observability**: OpenTelemetry (trace across api → engine → job → connector) · Prometheus metrics · structured logs · system dashboard in Admin
10. **HA**: every process has multiple replicas · scheduler/partition use leases in Postgres (if one dies another takes over in < 30 seconds) · zero-downtime deploy (backward-compatible migrations)

### Proof
- **Load test** (k6) every release: create case, submit work, search, dashboard in realistic usage proportions
- **Soak test** 24 h to check memory/connection leaks
- **Failover test**: kill a node under load; no work may be lost/duplicated
- Results stored in the repo and compared against every past release

---

## 5. New data model (in addition to existing)

| Table | Purpose |
|---|---|
| `cm_app` / `cm_app_version` | application (group of case types) + combined version · replaces per-process versions |
| `cm_case_type` | stage, optional action, case-level SLA, child case rule, data types used |
| `cm_data_type` | data definition: field, type, required, default value, calculated expr, validation, ref to another data type / list |
| `cm_view` | low-code screen (form / details / table / tabs) referencing fields from a data type |
| `cm_rule` | when rule, decision table, validation rule (versioned) |
| `cm_sla` | goal / deadline / passed-deadline + escalation action + business calendar |
| `cm_calendar` | working days, working hours, holidays |
| `cm_routing` | work assignment rules: queue, skill, workload, round-robin, variable |
| `cm_queue` / `cm_queue_member` / `cm_skill` | work queues, members, user skills |
| `cm_delegation` | delegation / out-of-office |
| `cm_connector` | REST connector: URL, auth, request/response mapping, retry |
| `cm_case_data` | typed case data (jsonb per data type) + indexes on searchable fields |
| `cm_document` | documents: category, file (object store), version, uploader |
| `cm_note` | comments, @mention |
| `cm_follow` / `cm_notification` | case following, notification inbox |
| `cm_event` | event outbox (case.created, stage.entered, work.created/completed, sla.breached, error …) |
| `cm_metric_*` | per-period rollups: throughput, cycle time, backlog, SLA |
| `cm_incident` | errored / stuck instances: cause, step, retry count, resolution status |
| `cm_report` / `cm_dashboard` | user-built reports and saved dashboards |
| `cm_saved_search` | saved filters |
| `cm_access_policy` | ABAC: conditions for viewing / editing cases and fields |

---

## 6. Target screens (by persona)

### 6.1 App Studio (Designer)
1. **App overview**: case types, data, personas, version status, completeness check results
2. **Case type designer**: Pega-style horizontal stage bar · each stage has processes/steps · set optional actions, child cases, per-stage SLA · switch to full BPMN editing
3. **Data model designer**: field table, types, relationships (compact ER), calculated fields, validation
4. **View designer**: drag fields from the data model into regions (form / details / table / tabs / section) · preview by persona and screen size
5. **Rule designer**: spreadsheet-style decision table · when rule · test rules on the same page
6. **SLA & calendar designer**
7. **Routing & queue designer**
8. **Integration designer**: create REST connectors, test calls, map request/response to the data model
9. **Persona & portal designer**: home page, menu, widgets for each persona
10. **Test run**: run a simulated case step by step, view data and tokens, save as a scenario test
11. **Versions & deploy**: diff, approval, publish, cross-environment export/import app

### 6.2 Workspace (workers / requesters)
12. **My work**: my work + **Get next work** + saved filters
13. **Case view**: header (stage bar), data, current work, optional actions, documents, comments, related cases, timeline
14. **Create case**: pick a case type → first-step form immediately
15. **Search**: full search + facets
16. **Notifications** + **Delegation settings**

### 6.3 Monitor (supervisors / operations)
17. **Operations dashboard**: backlog, throughput, cycle time, SLA (on-time / at-risk / breached), workload per person/queue · selectable time range · live view
18. **Process monitor**: flow diagram + numbers on each step (pending, average time, SLA breached) + bottleneck heatmap · click a step to see its cases
19. **Case explorer**: search cases by stage / step / SLA / assignee · bulk reassign / move / cancel
20. **Process inspector**: open a single case to see tokens, variables, work, timers · edit data / retry / move / skip / cancel (all audited)
21. **Incident queue**: errored cases / failed connectors / stuck timers · retry individually or in bulk
22. **SLA monitor**: cases near and past breach, by stage / step / queue
23. **Team workload**: work per person, reassignment
24. **Reports**: report builder (choose fields, groups, chart) · export Excel/CSV/PDF · scheduled delivery
25. **Process analytics**: variants of the paths cases actually take, rework loops, version comparison

### 6.4 Admin
26. Users / roles / skills / queues (synced from IAM)
27. Access policy (ABAC / field-level)
28. Tenants
29. Environments & connectors credentials
30. Import / export / migration (exists)
31. System health: worker, timer, event lag, storage
32. Audit log (exists)

---

## 7. Phased plan

| Phase | Name | Weeks | Deliverables |
|---|---|---|---|
| **0** | Platform foundation | 1–2 | event outbox, Postgres as default + tests, IAM (OIDC), docker-compose, CI, i18n (EN/TH) |
| **1** | Case model | 3–6 | stage, data model, typed case data, calculated / validation, optional action, child / related case, new case view (stage bar, timeline) |
| **2** | App Studio | 7–12 | App + app version, case type designer, data designer, view designer (drag-and-drop), rule designer (decision table), integration designer, persona, test run |
| **3** | Work management | 13–15 | work queue, routing (skill / workload / round-robin), get next work, delegation, bulk action, SLA goal/deadline/escalation, business calendar, notification |
| **4** | Monitor & operations | 16–19 | metric rollup, operations dashboard, process monitor + heatmap, case explorer, process inspector, incident queue, SLA monitor, team workload (live via SSE) |
| **5** | Collaboration & documents | 20–21 | documents (object store, category, preview, version), comments/@mention, follow, full search |
| **6** | Reports, analytics, enterprise | 22–24 | report builder + export + scheduling, process analytics (variant), ABAC/field security, true multi-tenant, cross-environment export/import app, HA / backup / installation guide |

This order follows dependencies: phase 1 must come before the studio (the studio designs stages/data), and the monitor needs events (phase 0) and SLA/queues (phase 3) first.
For faster visible results, a **slim phase 4** (dashboard + process monitor + inspector + incident) can run in parallel with phase 2, since it only needs the event outbox from phase 0.

---

## 8. Phase details

### Phase 0: Foundation
- **Engine hardening (E1–E5 in section 4.1)**: revision lock, job executor + retry + incident, separate event log table, message subscription table, chaos test + benchmark
- **Process modes** (api / engine-worker / job-worker / scheduler / projector) + partition by case id + lease (section 4.3)
- **OpenTelemetry + Prometheus** and an initial k6 load test suite
- **Event outbox** `cm_event` written in the same transaction as the case change · workers fan out (SSE, notification, webhook, metric)
- **Postgres as primary**: the full integration test suite runs on Postgres (testcontainers) · memory store kept for unit tests
- **IAM**: OIDC (authorization code + PKCE) · map group → role · header auth kept for dev only
- **i18n**: EN / TH dictionary · labels in designed artifacts (field, step) support multiple languages
- **docker-compose** (api, web, postgres, minio) · Dockerfile · Jenkinsfile → QA
- **Acceptance criteria**: all tests pass on Postgres · login via real OIDC · `docker compose up` yields a working system

### Phase 1: Case model
- **Stage layer**: case type = list of stages (primary / alternate / resolution) · a stage has ≥ 1 process (existing BPMN), entry/skip conditions, per-stage SLA · stage moves by action or automatically when the stage's process ends
- **Data model**: data type + fields (text, number, money, date, bool, enum, reference, list, attachment, user, org) · a case has a primary data type · forms reference fields instead of storing free keys
- **Calculated field / validation rule** using the same expressions as the engine
- **Optional action**: button on the case page that starts a sub-process or single step (e.g. "Request more information", "Change assignee")
- **Child / related case**: create children from a step or an action · wait for all / any children · link related cases
- **New case view**: stage bar on top · tabs: Overview / Data / Documents / Notes / Related / Timeline
- **Migration**: existing cases mapped into a single stage ("Default")
- **Acceptance criteria**: create a 4-stage case type with an alternate stage and an optional action · parent continues once all child cases complete · typed data validated server-side

### Phase 2: App Studio
- Carbon studio shell with two modes, Business / Developer, per section 4.2 (left nav: Case types / Data / Views / Rules / Integrations / Personas / Settings · right panel: properties)
- **Case type designer**: drag stages, add steps (user / approval / automation / sub-process / child case), set conditions, open full BPMN
- **View designer**: field palette from the data model · region / section / tab / repeating table · visible / required / read-only rules by condition and persona · preview desktop / tablet / mobile
- **Rule designer**: decision table (conditions × results, overlap / gap check), when rule, test with sample data
- **Integration designer**: REST connector (method, URL, header, auth via secret reference), test calls, map JSON ↔ data model, retry policy, timeout
- **Persona designer**: home page, menu, widgets
- **Test run**: create a simulated case in a sandbox, step through, view data / tokens / rules invoked, save as a scenario test run in CI
- **App version**: publish the whole app at once · artifact-level diff · export `.cmapp`
- **Developer tooling**: CLI `cm` (pull/push app as files in git), OpenAPI, Go/TS SDK, custom widget
- **Acceptance criteria**: a non-developer builds a complete procurement request app (3 stages, 2 views, decision table, 1 connector) without touching BPMN XML or code, within 1 hour following the demo script

### Phase 3: Work management
- **Work queue** + members · **routing**: to person / queue / skill / lowest workload / round-robin / by expression
- **Get next work**: pull the next item by urgency and SLA from the user's queues
- **Urgency** (0–100) computed from SLA + configured values
- **SLA**: goal → deadline → passed-deadline · escalation actions: notify, raise urgency, move queue, assign to supervisor, start process
- **Business calendar**: working hours, holidays (SLA counted in working days)
- **Delegation / out-of-office** · **bulk action** (reassign, transfer, cancel)
- **Notification**: in-app + email (template) · per-user settings
- **Acceptance criteria**: workload-based assignment balanced within ±1 · SLA counts across holidays correctly · escalation fires on time when the clock is advanced in tests

### Phase 4: Monitor & operations
- **Metric rollup worker** from events: backlog, arrivals, completions, cycle time (p50/p90), wait time, SLA status per app / case type / stage / step / queue / person
- **Operations dashboard** (Carbon charts): KPI tiles, trends, SLA donut, top bottlenecks · filter by time range / case type / version · live updates (SSE)
- **Process monitor**: BPMN / stage diagram + number overlay + heatmap · click a step → pre-filtered case explorer
- **Case explorer**: Carbon table with filter / sort / multi-select · bulk action
- **Process inspector**: token tree, variables (editable with a reason), work items, timers, recent connector calls · actions: retry, skip, move, cancel, add timer
- **Incident queue**: capture connector / script / timer / migration errors · status open → resolved · retry individually or in bulk · notify administrators
- **SLA monitor** + **team workload**
- **Acceptance criteria**: with 10,000 cases the dashboard opens within 2 seconds · forcing a connector failure sends the case to the incident queue, and after retry it continues · process monitor numbers match direct database queries

### Phase 5: Collaboration & documents
- Documents: drag-and-drop upload, categories per case type, version, preview (PDF / image), stored in object store (S3 / MinIO)
- Comments with @mention, attachments, notifications to mentioned users and followers
- Full-text search with Postgres FTS (Thai + English) covering case data, comments and document names
- **Acceptance criteria**: Thai words in comments are found by search · 50 MB files upload successfully · document view permissions follow policy

### Phase 6: Reports, analytics, enterprise
- Report builder: choose case type → field → group / aggregate → table / chart · save / share / schedule email · export XLSX / CSV / PDF
- Process analytics: path variants, rework, time per variant, version comparison
- ABAC + field-level security (hide / read-only by condition)
- True multi-tenant (row-level security in Postgres)
- Cross-environment export / import app with per-environment variables
- HA + failover test, complete CQRS read model, large-table partitioning, archive, load/soak tests against section 4.3 targets, backup / restore, installation guide
- **Acceptance criteria**: users build reports themselves without writing SQL · tenant A cannot see tenant B's data (tested) · fresh install from the guide within 1 hour

---

## 9. Standards for every phase

- **UI**: IBM Carbon (g10) · our own components, no native select / choose file · no loading spinners · no how-to text on screens · no rounded number badges
- **ID**: CUID everywhere, including in URLs · lowercase URLs
- **API**: REST + JSON · PUT/DELETE may be sent via POST + `X-HTTP-Method-Override`
- **Customer data**: never in the repo · sample sets in the repo are generic (e.g. procurement request)
- **Quality**: every feature has Go tests · open every page in a browser before delivery · deploy via Jenkins → QA before UAT

---

## 10. Risks and mitigation

| Risk | Impact | Mitigation |
|---|---|---|
| Large scope (the studio is a product in itself) | Delays | Build each phase's "demo script" first, then fill in · cut anything outside acceptance criteria |
| Stage layer conflicts with existing BPMN | Engine complexity | Stage controls processes as black boxes, token engine unchanged · migration for existing data |
| Monitor performance | Slow dashboard | metric rollup + indexes · load test 10k / 100k cases from phase 4 |
| Drag-and-drop view designer is hard | Poor UX | Use dnd-kit · stick to Constellation-style region templates instead of free placement |
| Thai in FTS | Search misses | Word segmentation with ICU on the Go side before saving |

---

## 11. Decisions needed before starting

1. **Phase order**: as in the section 7 table, or pull the monitor (slim phase 4) in parallel with phase 2
2. ~~Workflow engine~~ **Decided: build our own engine** (section 4.1) · phase 0 extended to 3 weeks to include engine hardening
3. **Object store**: built-in MinIO, or the organization's existing object store
4. **IAM**: standard OIDC (recommended, works for every customer) or direct integration with an in-house IAM
5. **Language**: EN primary + TH in phase 0 (recommended) or EN only
