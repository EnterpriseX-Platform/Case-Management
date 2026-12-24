# The site of an app: addresses, domains, accounts

An app can have a site of its own for people outside the organisation. It is
switched on and laid out in the designer of the app (tab "Site") and goes out
with the next release, like everything else of the app.

## Addresses

| Where | Address |
| --- | --- |
| Under the system | `https://{system}/{organisation}/site/{app}` |
| On a domain of its own | `https://{domain}/` |

Both work at the same time and show the same pages. Once a domain is proven,
letters, e-mails and the "official address" of the pages use it.

`{app}` is the id of the app; pages and services behind it have theirs too.
An address with the key goes on working and turns into the one with the id.
`GET /api/public/host?app={id or key}` answers `{tenant, app, appId, main}`
for an app whose site is open, `404` for any other. The entries of the news
feed link by id; their `guid` keeps the address with the key, by which readers
know what they have shown already.

## A domain of its own

1. An administrator writes the name down under Site, Domains. The page shows
   a TXT record:

   ```
   _case-site.service.example.go.th.  TXT  "<token>"
   ```

2. Whoever runs the DNS of the domain adds this record, and points the domain
   itself at the system (CNAME to the name of the system, or A/AAAA to its
   reverse proxy).
3. "Check now" looks at DNS. From then on the domain shows the site.

The record has to stay. The server looks every hour whether a check of a day
ago has to be made again. When the record is gone the administrators are told;
after seven days without it the domain is switched off, because by then it may
belong to somebody else. Letters stop leading there at once: their links carry
the keys to accounts. When DNS does not answer nothing is changed.

A name is only written down until it is proven, so nobody can block a domain
by typing it. When two organisations claim one, the one with the record in DNS
gets it.

### What the operator sets up

The system does not order certificates and does not change the reverse proxy.
For each bound domain:

- **Certificate**: the proxy or ingress in front of the system needs one for
  the domain (for example cert-manager with one more host in the Ingress, or
  on-demand certificates in the proxy; ask `GET /api/public/host?host={name}`
  first: 200 = a proven domain, 404 = unknown, order nothing).
- **Forward to the web service** (not to the API), the same as the main
  address, with `Host` unchanged or `X-Forwarded-Host` set to the name the
  browser asked for. The proxy must overwrite an `X-Forwarded-Host` that
  comes from outside.
- **HTTPS only**, with a redirect from HTTP: sessions are `Secure` cookies.

Environment, the same for the API and the web service:

| Variable | Use |
| --- | --- |
| `PUBLIC_WEB_URL` | The main address. Needed: `/staff` of a site and the staff sign-in lead there |
| `PLATFORM_HOSTS` | Further names of the system itself, separated by commas; `.example.go.th` = every name below. No app can take one as its domain |
| `API_URL` (web) | Inner address of the API, also at run time: the middleware asks it whose domain a name is, and keeps the answer for a short while |

The API needs to reach a DNS resolver.

## Accounts of the public

A site has none, offers them, or needs them to send anything in. They need
e-mail (SMTP) and `AUTH=local`. They are not people of the organisation: they
are kept apart from the list of users, sign in only on the site with a session
of their own, and reach only the routes listed in
`backend/internal/api/outside.go`. A test walks through every route there is.
The same e-mail address may belong to an official and to a visitor, with
different passwords.

A request sent without an account can be taken into one with its code. A
request is in one account at most.

`GET /api/site-accounts` lists the accounts, `PUT /api/site-accounts/{id}`
with `{"active": false}` closes one at once (administrators). The id is the one
of the list; inside, and in the audit trail, it has `web:` in front, which is
accepted as well.

The link of the letter opens an account only together with the password that
was typed when it was asked for: anybody can ask with the address of somebody
else. Wrong passwords lock an address for a while whether it has an account or
not, so that nobody learns which ones have.

Sign-ups that were never confirmed go after 48 hours, forms begun and not sent
after 90 days.
