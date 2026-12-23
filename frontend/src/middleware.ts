// Addresses: every app page lives under its tenant, /{tenant}/home. This turns
// /{tenant}/x into the page /x (the page reads the tenant from the address),
// sends app addresses without a tenant to the last tenant used, and keeps the
// root pages (/ = sign-in entry, /admin = platform) outside every tenant.
// It also passes the client address on to the API behind the /api rewrite.
import { NextRequest, NextResponse } from "next/server";

// top-level app pages (an address starting with one of these has no tenant)
const APP = new Set(["home", "work", "cases", "studio", "designer", "dashboards", "explore", "alerts", "incidents",
  "notifications", "news", "ops", "profile", "my-data", "cookies", "public", "search", "signup", "supervisor", "login", "auth", "a"]);
// pages that exist inside an app (/{tenant}/a/{app}/{page}); "p" is a content page of the app
const IN_APP = new Set(["home", "work", "cases", "dashboards", "notifications", "news", "profile", "my-data", "search", "p"]);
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

/** Shows a page: rewrites when it stands at another address, with its headers. */
function page(req: NextRequest, to?: URL) {
  const nonce = btoa(crypto.randomUUID());
  const policy = csp(nonce);
  const h = new Headers(req.headers);
  h.set("x-nonce", nonce);
  h.set("content-security-policy", policy); // Next puts the nonce on its own scripts
  const res = to ? NextResponse.rewrite(to, { request: { headers: h } }) : NextResponse.next({ request: { headers: h } });
  res.headers.set("Content-Security-Policy", policy);
  res.headers.set("X-Content-Type-Options", "nosniff");
  res.headers.set("Referrer-Policy", "strict-origin-when-cross-origin");
  res.headers.set("Permissions-Policy", "camera=(self), geolocation=(self), microphone=(), payment=()");
  if (!process.env.FRAME_ANCESTORS) res.headers.set("X-Frame-Options", "SAMEORIGIN");
  return res;
}

function withClientIP(req: NextRequest) {
  const h = new Headers(req.headers);
  const ip = h.get("cf-connecting-ip") || h.get("x-real-ip") || (h.get("x-forwarded-for") ?? "").split(",")[0].trim();
  h.delete("x-client-ip"); // never trust one sent by the browser
  if (ip) h.set("x-client-ip", ip);
  return h;
}

export function middleware(req: NextRequest) {
  const { pathname, search } = req.nextUrl;
  if (pathname.startsWith("/api/")) return NextResponse.next({ request: { headers: withClientIP(req) } });
  const [, first = "", ...rest] = pathname.split("/");
  if (first === "admin" || first === "platform") { // the platform page
    const u = req.nextUrl.clone(); u.pathname = "/platform"; return page(req, u);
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
  u.pathname = "/" + (rest.join("/") || "home");
  u.search = search;
  const res = page(req, u);
  res.cookies.set("cm_tenant", first, { path: "/", sameSite: "lax" });
  return res;
}

export const config = { matcher: ["/((?!_next/|favicon.ico|.*\\.(?:png|svg|jpg|ico|css|js|woff2?)$).*)"] };
