// Addresses: every app page lives under its tenant, /{tenant}/home. This turns
// /{tenant}/x into the page /x (the page reads the tenant from the address),
// sends app addresses without a tenant to the last tenant used, and keeps the
// root pages (/ = sign-in entry, /admin = platform) outside every tenant.
// It also passes the client address on to the API behind the /api rewrite.
// A domain bound to the site of an app shows that site at its root
// (lib/siteaddr.ts says which address leads where).
import { NextRequest, NextResponse } from "next/server";
import { Host, hostAnswer, hostMemory, ownRoute, Place, plainHost, platformHosts, SITE_HEADER, siteById, siteByKey, siteTell } from "./lib/siteaddr";

// top-level app pages (an address starting with one of these has no tenant)
const APP = new Set(["home", "work", "cases", "documents", "calendar", "studio", "designer", "dashboards", "explore", "alerts", "incidents",
  "notifications", "news", "ops", "profile", "my-data", "cookies", "public", "search", "look", "signup", "supervisor", "login", "auth", "a", "site"]);
// pages that exist inside an app (/{tenant}/a/{app}/{page}); "p" is a content page of the app
const IN_APP = new Set(["home", "work", "cases", "documents", "calendar", "dashboards", "notifications", "news", "profile", "my-data", "search", "p", "look"]);
const ROOT = new Set(["", "start", "idp", "admin", "platform", "welcome"]);

// What a page may load. Scripts run only with the nonce of this answer, so
// text that slips into a page as markup cannot run. Styles stay inline: the
// pages set widths and colours on elements. FRAME_ANCESTORS lists other
// sites that may show the application inside their own pages.
function csp(nonce: string) {
  const dev = process.env.NODE_ENV !== "production";
  let issuer = "";
  try { issuer = process.env.NEXT_PUBLIC_OIDC_ISSUER ? new URL(process.env.NEXT_PUBLIC_OIDC_ISSUER).origin : ""; } catch { /* not an address */ }
  return [
    "default-src 'self'",
    `script-src 'self' 'nonce-${nonce}' 'strict-dynamic'${dev ? " 'unsafe-eval'" : ""}`,
    "style-src 'self' 'unsafe-inline'",
    "font-src 'self' data:",
    "img-src 'self' data: blob: https:",
    `connect-src 'self' ${issuer}${dev ? " ws:" : ""}`.trim(),
    "frame-src 'self' blob: https:", // steps may open a screen of another system
    "object-src 'none'", "base-uri 'none'", "form-action 'self'",
    `frame-ancestors 'self' ${process.env.FRAME_ANCESTORS ?? ""}`.trim(),
  ].join("; ");
}

// The API at its internal address, as the rewrites of next.config reach it.
const API = process.env.API_URL || "http://localhost:8080";
const MAIN = (process.env.PUBLIC_WEB_URL ?? "").replace(/\/+$/, "");
/** The names of the system itself; it is not asked for these. */
const itself = platformHosts(MAIN, process.env.PLATFORM_HOSTS);
/** The server counts by the address of the visitor: without it all of them would share what one may ask. */
const askHost = async (q: string, ip: string, head: Record<string, string> = {}) =>
  hostAnswer(await fetch(`${API}/api/public/host?${q}`, { headers: { ...head, ...(ip ? { "X-Forwarded-For": ip } : {}) }, cache: "no-store", signal: AbortSignal.timeout(1500) }));
const siteOf = hostMemory((host, ip) => askHost(`host=${encodeURIComponent(host)}`, ip));
/** The site of an app by "tenant/key", for an address that does not hold the id yet. */
const appOf = hostMemory((at, ip) => { const [t, app] = at.split("/"); return askHost(`app=${encodeURIComponent(app)}`, ip, { "X-Tenant": decode(t) }); });

/** Shows a page: rewrites when it stands at another address, with its headers. */
function page(req: NextRequest, to?: URL, site?: Place) {
  const nonce = btoa(crypto.randomUUID());
  const policy = csp(nonce);
  const h = new Headers(req.headers);
  h.set("x-nonce", nonce);
  h.delete(SITE_HEADER); // only this file says which site a page belongs to
  if (site) h.set(SITE_HEADER, siteTell(site));
  h.set("content-security-policy", policy); // Next puts the nonce on its own scripts
  const res = to ? NextResponse.rewrite(to, { request: { headers: h } }) : NextResponse.next({ request: { headers: h } });
  res.headers.set("Content-Security-Policy", policy);
  res.headers.set("X-Content-Type-Options", "nosniff");
  res.headers.set("Referrer-Policy", "strict-origin-when-cross-origin");
  res.headers.set("Permissions-Policy", "camera=(self), geolocation=(self), microphone=(), payment=()");
  if (!process.env.FRAME_ANCESTORS) res.headers.set("X-Frame-Options", "SAMEORIGIN");
  return res;
}

const decode = (x: string) => { try { return decodeURIComponent(x); } catch { return x; } };

const clientIP = (h: Headers) => h.get("cf-connecting-ip") || h.get("x-real-ip") || (h.get("x-forwarded-for") ?? "").split(",")[0].trim();

function withClientIP(req: NextRequest) {
  const h = new Headers(req.headers), ip = clientIP(h);
  h.delete("x-client-ip"); // never trust one sent by the browser
  if (ip) h.set("x-client-ip", ip);
  return h;
}

/** An address asked for at the domain of a site. */
function ownDomain(req: NextRequest, at: Host) {
  const site = { tenant: at.tenant, app: at.app, also: at.appId }, to = ownRoute(site, req.nextUrl.pathname), u = req.nextUrl.clone();
  if (to.do === "api") { // this domain is about this app and no other
    const h = withClientIP(req);
    h.set("x-tenant", at.tenant); h.set("x-app", at.app);
    h.set("x-own-domain", "1"); // what the server says about our own names is not for this one
    return NextResponse.next({ request: { headers: h } });
  }
  if (to.do === "show") { u.pathname = to.page; return page(req, u, { ...site, own: true }); }
  const main = (at.main || MAIN).replace(/\/+$/, "");
  if (to.do === "main" && main) return NextResponse.redirect(main + to.to + req.nextUrl.search);
  u.pathname = to.do === "go" ? to.to : "/";
  return NextResponse.redirect(u);
}

export async function middleware(req: NextRequest) {
  const { pathname, search } = req.nextUrl;
  const host = plainHost(req.headers.get("x-forwarded-host") || req.headers.get("host"));
  if (host && !itself(host)) {
    let at: Host | null;
    try { at = await siteOf(host, clientIP(req.headers)); } catch { return new NextResponse("Too many requests. Try again in a moment.", { status: 429, headers: { "Retry-After": "2" } }); } // whose name it is stays open: this visitor asked too often
    if (at) return ownDomain(req, at);
  }
  if (pathname.startsWith("/api/")) return NextResponse.next({ request: { headers: withClientIP(req) } });
  const [, first = "", ...rest] = pathname.split("/");
  if (first === "admin" || first === "platform") { // the platform page
    const u = req.nextUrl.clone(); u.pathname = rest[0] === "runtime" ? "/platform/runtime" : "/platform"; return page(req, u);
  }
  if (first === "" || first === "welcome") { // the product page
    const u = req.nextUrl.clone(); u.pathname = "/welcome"; return page(req, u);
  }
  if (first === "idp") return NextResponse.next({ request: { headers: withClientIP(req) } }); // the identity service (next.config rewrite)
  if (first === "start") { // old sign-in entry
    const u = req.nextUrl.clone(); u.pathname = "/idp"; u.search = ""; return NextResponse.redirect(u);
  }
  if (APP.has(first)) { // an app address without its tenant
    const t = req.cookies.get("cm_tenant")?.value;
    const u = req.nextUrl.clone();
    u.pathname = t ? `/${t}${pathname}` : "/idp";
    return NextResponse.redirect(u);
  }
  if (ROOT.has(first)) return page(req);
  // /{tenant}/api/… and /{tenant}/idp/… go to the services (next.config rewrites)
  if (rest[0] === "api" || rest[0] === "idp") return NextResponse.next({ request: { headers: withClientIP(req) } });
  const u = req.nextUrl.clone();
  if (rest[0] === "a") {
    const [, app = "", ...tail] = rest;
    if (!app || (tail[0] && !IN_APP.has(tail[0]))) { // a page that is outside every app
      u.pathname = `/${first}/${app ? tail.join("/") : "home"}`;
      return NextResponse.redirect(u);
    }
    rest.splice(0, 2);
  }
  if (rest[0] === "platform") { // belongs to no organisation: its own address, its own bar
    u.pathname = rest[1] === "runtime" ? "/platform/runtime" : "/platform"; return NextResponse.redirect(u);
  }
  if (rest[0] === "site" && !rest[1]) { u.pathname = `/${first}/public`; return NextResponse.redirect(u); } // the site of which app?
  const byKey = siteByKey(pathname);
  if (byKey) { // an old address of a site: on to the one with the id, for this once (a browser would keep a 308 for good)
    const to = siteById(pathname, await appOf(`${first}/${byKey.app}`, clientIP(req.headers)).catch(() => null));
    if (to) { u.pathname = to; return NextResponse.redirect(u, 307); }
  }
  u.pathname = "/" + (rest.join("/") || "home");
  u.search = search;
  const res = page(req, u, rest[0] === "site" ? { tenant: decode(first), app: decode(rest[1]), own: false } : undefined);
  res.cookies.set("cm_tenant", first, { path: "/", sameSite: "lax" });
  return res;
}

export const config = { matcher: ["/((?!_next/|favicon.ico|.*\\.(?:png|svg|jpg|ico|css|js|woff2?)$).*)"] };
