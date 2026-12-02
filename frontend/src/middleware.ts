// Addresses: every app page lives under its tenant, /{tenant}/home. This turns
// /{tenant}/x into the page /x (the page reads the tenant from the address),
// sends app addresses without a tenant to the last tenant used, and keeps the
// root pages (/ = sign-in entry, /admin = platform) outside every tenant.
// It also passes the client address on to the API behind the /api rewrite.
import { NextRequest, NextResponse } from "next/server";

// top-level app pages (an address starting with one of these has no tenant)
const APP = new Set(["home", "work", "cases", "studio", "designer", "dashboards", "explore", "alerts", "incidents",
  "notifications", "ops", "profile", "search", "signup", "supervisor", "login", "auth"]);
const ROOT = new Set(["", "start", "idp", "admin", "platform", "welcome"]);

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
    const u = req.nextUrl.clone(); u.pathname = "/platform"; return NextResponse.rewrite(u);
  }
  if (first === "" || first === "welcome") { // the product page
    const u = req.nextUrl.clone(); u.pathname = "/welcome"; return NextResponse.rewrite(u);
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
  if (ROOT.has(first)) return NextResponse.next();
  // /{tenant}/api/… and /{tenant}/idp/… go to the services (next.config rewrites)
  if (rest[0] === "api" || rest[0] === "idp") return NextResponse.next({ request: { headers: withClientIP(req) } });
  const u = req.nextUrl.clone();
  u.pathname = "/" + (rest.join("/") || "home");
  u.search = search;
  const res = NextResponse.rewrite(u);
  res.cookies.set("cm_tenant", first, { path: "/", sameSite: "lax" });
  return res;
}

export const config = { matcher: ["/((?!_next/|favicon.ico|.*\\.(?:png|svg|jpg|ico|css|js|woff2?)$).*)"] };
