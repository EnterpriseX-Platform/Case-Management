// The tenant is the first segment of every address: /{tenant}/home, /{tenant}/cases/…
// Pages are written without it; links, navigation and API calls add it here.
import { quiet } from "./idle.ts";
import { placeOf, SITE_PAGES, siteHref, siteLocal, type Place } from "./siteaddr.ts";

const ROOT_PAGES = new Set(["", "admin", "platform", "start", "idp", "welcome"]); // addresses outside every tenant
/** Whether this page stands outside every tenant, also while it talks to one. On the domain of a site no page does: its "/" is the site. */
export const outside = () => typeof window !== "undefined" && !siteNow() && ROOT_PAGES.has(window.location.pathname.split("/")[1] ?? "");

let override = "";

/** Used by pages outside a tenant (the platform page) to talk to the home tenant. */
export function setTenantOverride(t: string) { override = t; }

/** The site of an app this page belongs to, or null. On a domain of its own the address does not
 *  say which: the layout writes it on <html> (the middleware told it). */
export function siteNow(): Place | null {
  if (typeof window === "undefined") return null;
  const { siteTenant, siteApp } = document.documentElement.dataset;
  return siteTenant && siteApp ? { tenant: siteTenant, app: siteApp, own: true } : placeOf(window.location.pathname);
}

/** The tenant of the current address ("" outside a tenant). */
export function tenant(): string {
  if (typeof window === "undefined") return override;
  const at = siteNow();
  if (at) return at.tenant;
  const seg = window.location.pathname.split("/")[1] ?? "";
  return ROOT_PAGES.has(seg) ? override : seg;
}

// pages that exist inside an app: /{tenant}/a/{app}/{page}
const IN_APP = new Set(["home", "work", "cases", "documents", "calendar", "dashboards", "notifications", "news", "profile", "my-data", "search", "p", "look"]);
const page = (href: string) => href.split(/[/?#]/)[1] ?? "";

/** The app of the current address ("" outside every app). */
export function appKey(): string {
  if (typeof window === "undefined" || !tenant()) return "";
  const at = siteNow();
  if (at) return at.app;
  const [, , a, key] = window.location.pathname.split("/");
  return a === "a" ? key ?? "" : "";
}

/** The app of a path without its tenant, and the rest: /a/dbis/work → ["dbis", "/work"]. */
export function splitApp(path: string): [string, string] {
  const m = /^\/a\/([^/?#]+)(.*)$/.exec(path);
  return m ? [m[1], m[2] || "/home"] : ["", path];
}

/** An app address with the tenant in front: /cases/1 → /acme/cases/1. Inside an
 *  app its own pages stay in it: /acme/a/dbis/cases/1; on the site of an app
 *  the pages of the site (siteaddr.ts). */
export function tp(href: string): string {
  const at = siteNow();
  if (at) return siteHref(at, href);
  const app = appKey();
  return withTenant(app && href.startsWith("/") && IN_APP.has(page(href)) ? `/a/${app}${href}` : href);
}

/** Whether a finished address stands in another frame than this page: the site of an app has its own, the pages of the system have theirs. */
export function otherFrame(href: string): boolean {
  if (typeof window === "undefined" || !href.startsWith("/")) return false;
  const at = siteNow(), to = placeOf(href);
  if (!at) return !!to;
  return at.own ? !SITE_PAGES.has(page(href)) : !to || to.tenant !== at.tenant || to.app !== at.app;
}

/** An address outside every app, also when the current page is in one. */
export function withTenant(href: string): string {
  const t = tenant();
  if (!t || !href.startsWith("/") || href.startsWith("//") || href.startsWith(`/${t}/`) || href === `/${t}` || href.startsWith("/api/")) return href;
  return `/${t}${href}`;
}

// Looking at the draft of an app: this tab only.
const DRAFT = "cm.appDraft";
type Draft = { app: string; as?: string };
export function draftOf(app = appKey()): Draft | null {
  if (typeof window !== "undefined" && window.name === `cm-draft:${app}`) return { app }; // the preview beside the designer
  try { const d: Draft = JSON.parse(sessionStorage.getItem(DRAFT) ?? "null"); return d && d.app === app ? d : null; } catch { return null; }
}
export function setDraft(d: Draft | null) {
  try { if (d) sessionStorage.setItem(DRAFT, JSON.stringify(d)); else sessionStorage.removeItem(DRAFT); } catch { /* storage blocked */ }
}

/** The address without the tenant and the app: /acme/a/dbis/cases/1 → /cases/1. */
export function stripTenant(path: string): string {
  const at = siteNow();
  if (at) return siteLocal(at, path);
  const t = tenant();
  if (t && (path === `/${t}` || path.startsWith(`/${t}/`))) return splitApp(path.slice(t.length + 1) || "/")[1];
  return path;
}

/** The current address without the tenant, the app included: where to come back to. */
export function herePath(): string {
  if (siteNow()) return stripTenant(location.pathname) + location.search;
  const app = appKey();
  return (app ? `/a/${app}` : "") + stripTenant(location.pathname) + location.search;
}

/** Browser storage key of this tenant (sessions are per tenant, and visitors of a site have their own). */
export function tkey(base: string): string {
  const t = tenant();
  return t ? `${base}.${t}${siteNow() ? ".site" : ""}` : base;
}

// Every same-site API call carries the tenant (X-Tenant), whoever makes it.
if (typeof window !== "undefined" && !(window as any).__cmTenantFetch) {
  (window as any).__cmTenantFetch = true;
  const orig = window.fetch.bind(window);
  window.fetch = (input: RequestInfo | URL, init?: RequestInit) => {
    const url = typeof input === "string" ? input : input instanceof URL ? input.pathname : input.url;
    const t = tenant();
    if (t && (url.startsWith("/api/") || url.startsWith(window.location.origin + "/api/"))) {
      const h = new Headers(init?.headers ?? (input instanceof Request ? input.headers : undefined));
      if (!h.has("X-Tenant")) h.set("X-Tenant", t);
      const app = appKey();
      if (app && !h.has("X-App")) { h.set("X-App", app); if (draftOf(app)) h.set("X-App-Draft", "1"); }
      if (siteNow()) h.set("X-Site", "1"); // the session of a visitor, not that of the organisation
      if (quiet()) h.set("X-Idle", "1"); // the page asks by itself
      return orig(input, { ...init, headers: h });
    }
    return orig(input, init);
  };
}
