# Connecting other systems

Case Management talks to other systems in five ways. None of them needs a
change to the core.

| Need | Use |
|---|---|
| Call another system from a flow step | Studio connector (REST, with field mapping and retries) |
| Tell other systems when something happens | Webhooks, or a message broker (NATS) |
| Let another system move a case forward | Signed inbound call, or `/api/messages` with a user token |
| Add a step that is not REST (a database, a file share, a device) | Extension step written in Go |
| Build your own screens or tools | REST API under `/api/v1/` (OpenAPI at `/api/openapi.yaml`), Go and TypeScript SDKs |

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
            "title": "…", "status": "completed", "stage": "closed" },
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
