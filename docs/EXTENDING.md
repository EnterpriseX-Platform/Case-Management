# Connecting other systems

Case Management talks to other systems in six ways. None of them needs a
change to the core.

| Need | Use |
|---|---|
| Call another system from a flow step | Studio connector (REST, by hand or from an API description) |
| Tell other systems when something happens | Webhooks, or a message broker (NATS) |
| Let another system move a case forward | Signed inbound call, or `/api/messages` with a user token |
| Add a step that is not REST (a database, a file share, a device) | Extension step written in Go |
| Let another system open and work on cases of one app | An account of its own, and the description of the app's API (below) |
| Build your own screens or tools | REST API under `/api/v1/` (OpenAPI at `/api/openapi.yaml`), Go and TypeScript SDKs |

## Connecting and exporting: what can be set up on screens and what needs the operator

| What | On screens | Needs the operator of the server |
|---|---|---|
| Call another system from a step | Studio → Integrations: by hand, or from its API description. Try the call, choose which fields are sent and kept | The value of each secret (`CM_SECRET_…`). `CM_CONNECTOR_ALLOW` when only some hosts may be called |
| Tell other systems at once | Admin → Integrations: webhooks, their events, a test | The signing secret |
| Message broker | None | `EVENTS_NATS_URL` |
| Another system moves a case on | A step that waits for a message | `CM_SECRET_INBOUND_…`, and the secret given to the other side |
| Another system uses the API of an app | App → Connect other systems: its own account, rights and secret | Nothing |
| Report as a table of cases | Dashboards → Reports: PDF and Excel | Nothing |
| Written report with letterhead, text and charts | Dashboards → Reports: PDF, Word and Excel | Nothing |
| Report by e-mail every day, week or month | In the report: when, to whom, which files | The mail server, if it is not set up yet |
| Dashboard or list of cases as a file | On the page itself: PDF and Excel | Nothing |
| Rows for Excel, Power BI or a program | App → Data sets: OData, CSV and JSON, read with a secret of the app | Nothing |
| Open data for everybody | App → Data sets, after somebody else agrees: CSV and JSON | Nothing |
| Where uploaded files are kept | None | `CM_FILES_DIR`, or an S3 service with `CM_S3_…` |

What a connector cannot do yet: send or fetch files (`multipart/form-data`),
XML and SOAP, sign in in the name of a person, sign in with a certificate, sign
the content of a call, and read an answer that comes in several pages. A
report cannot be sent to another system by a schedule, only by e-mail.
Extension steps (below) are the way for these.

## Calling another system

A connector belongs to a version of a case type. A step of the kind
Automation calls it.

**From an API description.** Integrations → *Take from an API description*
reads OpenAPI 3.0, 3.1 and Swagger 2.0 as JSON, up to 5 MB. YAML is not read:
save it as JSON first. References to other files or addresses are not
followed, and nothing is called. Fields with the same name or label are
matched; everything else is chosen. The result is an ordinary connector that
remembers which description and operation it came from.

**What is sent.** Values in the address, after the `?`, in headers and in the
body, as JSON (with groups and lists of rows) or as a web form. A value in the
address stays one part of it: `12/2567` is sent as `12%2F2567`. A step whose
address needs a value that is empty does not call.

**Signing in.** A header or address value with `${secret:NAME}`, a user name
with password, or OAuth 2 client credentials. A token stays in the memory of
the server until it runs out and is never stored. What the test shows of a
call has the secrets hidden.

**When it fails.** A call waits 30 seconds unless the connector says
otherwise (at most 100), and is tried 5 times unless it says otherwise; then
it is an incident. When a yes/no field is chosen under *When the other system
says no*, the answers 400, 404, 409, 410 and 422 do not stop the case: the
field becomes false, the reason can be kept, and the next steps decide with
*Only when*. An answer `{"bpmnError": "CODE"}` still raises an error in the
flow.

**Which hosts.** Without `CM_CONNECTOR_ALLOW` a connector may call any host
the server reaches, also inside the network. Set it in production.

## The API of one app

`GET /api/apps/{id or key}/openapi.json` describes, as OpenAPI 3.1, what another
system can call in an app: opening a case of each type, the form of every
step, files, data sets, the webhooks and the messages the flows wait for. It is
made from the release in use, so it changes when a release changes a form.
Another system reads it with its own secret and finds only what its roles
reach. Builders and owners read it on the screen too, with examples: App →
Connect other systems (`?draft=1` for the draft, `?roles=a,b` as a system with
these roles). The secret itself is made under App → Who uses it.

What a system sends has to be of the kind described: a day as `2027-01-31`,
yes or no as `true` or `false`, a file as sending it answered. Until this was
described the server took such values unread.

What the description cannot say: a form somebody changed since a case was
opened (an older case keeps its form: read `form` in `GET /work/{id}`), and
rules across answers other than in words.

## Solution packs

A pack holds names and no ids: a form, a page or an app is known by its `key`,
and menus, flows and rules point at it by that. For a dashboard or a report the
field `id` is this name; without it the name of the file counts. What is there
already keeps its id when the pack is imported, what is new gets one; the `id`
of a form, page, list or app and every `uid` in a pack count for nothing. So the same pack can go into any organisation, any number
of times. Whoever needs the ids afterwards finds them in the answer of the
import (`ids`) or at `GET /api/ids`.

## Webhooks

Set them up in **Admin → Integrations**: URL, events, case types, and the
name of the signing secret. The secret's value is never stored; set it on the
server as `CM_SECRET_<NAME>`. For example, the name `erp_hook` is read from
`CM_SECRET_ERP_HOOK`. A delivery whose secret is not set fails and is tried
again; it is never sent unsigned.

### Whose secret it is

`CM_SECRET_<NAME>` belongs to the home organisation (`TENANT`). Every other
organisation reads only `CM_SECRET_<ORGANISATION>__<NAME>`, with two
underscores between its key and the name: `erp_hook` of the organisation
`health-dept` is `CM_SECRET_HEALTH_DEPT__ERP_HOOK`. A name with two
underscores beside each other is refused, so nobody can type their way to the
secret of somebody else. `-` and `.` count as `_`; letters are capitals. The
same holds for connectors (`${secret:NAME}`), data sources and inbound calls.

When the server starts it writes a warning for every organisation that names
a secret nobody has set, with the variable it looks for. **After an upgrade**
from a version where every organisation read `CM_SECRET_<NAME>`, set the
variables it lists.

Events: `case.started`, `case.stage_changed`, `case.completed`,
`case.cancelled`, `work.created`, `work.completed`, `incident.raised`.

Each delivery is a `POST` with a JSON body:

```json
{ "event": "case.completed", "at": "2026-11-27T10:15:00Z", "id": "…",
  "case": { "id": "…", "number": "CLAIM-2026-00012", "processKey": "insurance-claim",
            "processId": "…", "app": "claims", "appId": "…",
            "title": "…", "status": "completed", "stage": "closed", "fiscalYear": 2027 },
  "data": { "…": "case data, when the webhook includes it" } }
```

Headers:

- `X-CM-Event`: the event name.
- `X-CM-Delivery`: a unique id. A delivery can be retried, so drop ids you have already handled.
- `X-CM-Timestamp`: unix seconds.
- `X-CM-Signature`: `sha256=` followed by the hex HMAC-SHA256 of `timestamp + "." + body`, keyed with the secret.
- `traceparent`: the W3C trace of the request that caused the event.

Events are written in the same database transaction as the change and
delivered by the notify service. A receiver that is down gets the event later:
failed deliveries are retried with backoff, 8 times, and then shown as failed
in Admin → Integrations. Order is not guaranteed, so use `at` and the case
`status` instead of arrival order.

Verifying a delivery (Node.js):

```js
import crypto from "node:crypto";
function verify(req, rawBody, secret) {
  const ts = req.headers["x-cm-timestamp"];
  if (Math.abs(Date.now() / 1000 - Number(ts)) > 300) return false;
  const want = "sha256=" + crypto.createHmac("sha256", secret).update(ts + "." + rawBody).digest("hex");
  return crypto.timingSafeEqual(Buffer.from(want), Buffer.from(req.headers["x-cm-signature"] || ""));
}
```

## Message broker

With `EVENTS_NATS_URL=nats://…` every event is also published to NATS, on
subject `<tenant>.cm.<event>` (for example `default.cm.case.completed`). When
the server has JetStream, events are kept in a stream for 7 days, so a
subscriber can replay what it missed.

## Inbound calls

Another system can send a message to waiting cases without a user account.
It signs the call with the secret `CM_SECRET_INBOUND_<NAME>` (outside the home
organisation `CM_SECRET_<ORGANISATION>__INBOUND_<NAME>`, and the address begins
with the organisation: `/health-dept/api/v1/inbound/…`):

```
POST /api/v1/inbound/payment-received
X-CM-Timestamp: 1764230000
X-CM-Signature: sha256=<hex HMAC-SHA256(secret, timestamp + "." + body)>

{ "correlationKey": "INV-2026-0042", "vars": { "paidAmount": 125000 } }
```

The message name (`payment-received`) and correlation key match a receive
task or message event in the flow, exactly like `/api/messages`. Requests
older than 5 minutes are refused.

## Extension steps (Go)

For work that is not a REST call, write a step in Go and compile it into the
server:

```go
package mysteps

import (
	"context"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func init() {
	app.RegisterAction("archive.store", func(ctx context.Context, s *app.Service, c *store.Case, in map[string]string) (map[string]any, error) {
		// in holds the step's cm:* attributes with ${field} already filled in
		ref, err := storeDocument(ctx, in["folder"], c.Number)
		return map[string]any{"archiveRef": ref}, err
	})
}
```

Import the package from `cmd/server` (`import _ ".../mysteps"`), then use it
in a flow as a service task with `cm:action="archive.store"` and any
`cm:<name>` inputs. The step runs on the integration service with the usual
retries, and its result is merged into the case data. An error raises an
incident that operators can retry.

`email.send` is built in: set `cm:to`, `cm:subject` and `cm:body` (all of
them may use `${field}`). The e-mail is delivered by the notify service.

## Tracing

Send a `traceparent` header and the same trace id appears in every log line
for the request, in background jobs it starts, and in calls to connectors and
webhooks. Every response carries `X-Request-ID`.
