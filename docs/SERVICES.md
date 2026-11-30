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
