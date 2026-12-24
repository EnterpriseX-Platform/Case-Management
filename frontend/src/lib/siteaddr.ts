// Where the site of an app stands. The same pages have two addresses:
//   under the address of the system   /{tenant}/site/{app}/services
//   on a domain of their own          https://fund.go.th/services
// Pages and blocks write their links without either (/services); siteHref
// puts the right thing in front. The middleware uses this too: it imports
// nothing that needs a browser.
import { isId } from "./href.ts";

export type Place = { tenant: string; app: string; /** the other name of the app: its id beside its key, or the key beside the id */ also?: string; /** the site stands at the root of a domain of its own */ own: boolean };

/** First parts of the addresses a site has itself; "" is its first page. */
export const SITE_PAGES = new Set(["", "p", "services", "s", "track", "news", "data", "verify", "login", "signup", "me", "privacy", "cookies"]);
/** The header with which the middleware tells the layout that a page belongs to a site. */
export const SITE_HEADER = "x-cm-site";

const first = (href: string) => href.split(/[/?#]/)[1] ?? "";
const e = encodeURIComponent;
const d = (x: string) => { try { return decodeURIComponent(x); } catch { return x; } }; // an address may hold anything
/** One slash in front: two of them would be the name of another computer. */
const one = (path: string) => path.replace(/^[/\\]+/, "/");

/** An address that came with a request (?next=…), as the browser will read it, when it stays in this
 *  system; else "". It drops tabs and walks "..", so "/me/..//x.org" and "/\t/x.org" would both leave. */
export function inside(asked: string): string {
  if (!/^\/(?![/\\])/.test(asked)) return "";
  try {
    const u = new URL(asked, "http://here.invalid");
    return u.host === "here.invalid" && !u.pathname.startsWith("//") ? u.pathname + u.search + u.hash : "";
  } catch { return ""; }
}

/** Whether a word names this app: by its key or by its id. */
export const isApp = (p: Pick<Place, "app" | "also">, x: string) => x === p.app || (!!p.also && x === p.also);

export const siteTell = (p: Place) => `${e(p.tenant)} ${e(p.app)} ${p.own ? "own" : "under"}${p.also ? ` ${e(p.also)}` : ""}`;
export function siteTold(h: string | null | undefined): Place | null {
  const [tenant, app, how, also] = (h ?? "").split(" ");
  return tenant && app && how ? { tenant: d(tenant), app: d(app), ...(also ? { also: d(also) } : {}), own: how === "own" } : null;
}

/** The site an address of the system belongs to: /acme/site/fund/track. */
export function placeOf(path: string): Place | null {
  const m = /^\/([^/?#]+)\/site\/([^/?#]+)(?=$|[/?#])/.exec(path);
  return m ? { tenant: d(m[1]), app: d(m[2]), own: false } : null;
}

/** What stands in front of every page of the site. */
export const siteBase = (p: Place) => (p.own ? "" : `/${e(p.tenant)}/site/${e(p.app)}`);
/** That of an address written out in full, by either name of the app; undefined: it is no page of this site. */
const fullBase = (p: Place, href: string) => [p.app, p.also].flatMap((app) => (app ? [siteBase({ ...p, app, own: false })] : [])).find((b) => href.startsWith(b) && /^(?:$|[/?#])/.test(href.slice(b.length)));

/** An old address (/public/…) as a page of the site of this app; undefined when it is about another app. */
export function fromPublic(app: string, href: string, also?: string): string | undefined {
  const m = /^\/public(?=$|[/?#])(\/[^?#]*)?(.*)$/.exec(href);
  if (!m) return undefined;
  const [, what = "", of = "", ...rest] = (m[1] ?? "").split("/"), tail = m[2];
  if (!what) return "/" + tail;
  if (what === "s" || what === "data") {
    if (!of) return (what === "s" ? "/services" : "/data") + tail;
    return isApp({ app, also }, d(of)) ? `/${what}/${rest.join("/")}${tail}` : undefined;
  }
  return SITE_PAGES.has(what) ? `/${[what, of, ...rest].filter(Boolean).join("/")}${tail}` : "/" + tail;
}

/** The address of a link written on a page of the site. */
export function siteHref(p: Place, href: string): string {
  if (!href.startsWith("/") || /^\/[/\\]/.test(href) || href.startsWith("/api/")) return href;
  const base = siteBase(p), under = fullBase(p, href), sys = `/${e(p.tenant)}`;
  if (under) { // written out in full
    const rest = href.slice(under.length);
    return p.own ? (rest.startsWith("/") ? rest : "/" + rest) : href;
  }
  if (href === sys || href.startsWith(sys + "/")) return href;
  if (first(href) === "staff") return p.own ? "/staff" : `${sys}/a/${e(p.app)}/home`;
  if (first(href) === "public") { const x = fromPublic(p.app, href, p.also); return x === undefined ? sys + href : siteHref(p, x); }
  if (first(href) === "home") return base || "/";
  if (SITE_PAGES.has(first(href))) return href === "/" ? base || "/" : /^\/[?#]/.test(href) && base ? base + href.slice(1) : base + href;
  return sys + href; // a page of the system itself
}

/** The path of the site alone: /acme/site/fund/track → /track. */
export function siteLocal(p: Place, path: string): string {
  const base = fullBase(p, path);
  return base ? path.slice(base.length) || "/" : path;
}

/** What the web server does with an address asked for at a domain that belongs to a site. */
export type OwnRoute = { do: "api" } | { do: "show"; page: string } | { do: "go"; to: string } | { do: "main"; to: string };
export function ownRoute(at: Omit<Place, "own">, asked: string): OwnRoute {
  const path = one(asked), [, top = "", ...rest] = path.split("/"), sys = "/" + e(at.tenant), p: Place = { ...at, own: true };
  if (top === "api") return { do: "api" };
  if (top === "staff") return { do: "main", to: `${sys}/a/${e(at.app)}` };
  if (SITE_PAGES.has(top)) return { do: "show", page: `/site/${e(at.app)}${path === "/" ? "" : path}` };
  if (top === "public") return { do: "go", to: one(fromPublic(at.app, path, at.also) ?? "/services") };
  if (d(top) === at.tenant) {
    if (rest[0] === "api") return { do: "api" };
    if (rest[0] === "site" && isApp(at, d(rest[1] ?? ""))) return { do: "go", to: one(siteLocal(p, path)) };
    if (rest[0] === "public") return { do: "go", to: one(fromPublic(at.app, "/" + rest.join("/"), at.also) ?? "/services") };
    return { do: "main", to: path }; // a page of the system: it stands at its own address
  }
  return { do: "show", page: `/site/${e(at.app)}${path}` }; // says "no such page" in the frame of the site
}

// ---- whose domain is this
/** Whether a name is one of the system itself, by the rule of the server (platformHost in domains.go):
 *  whole names, and ".example.go.th" for every name below it and the name itself. */
export function platformHosts(main: string | undefined, more: string | undefined): (host: string) => boolean {
  const m = (main ?? "").trim().replace(/^https?:\/\//, "").replace(/[:/].*$/, "").toLowerCase();
  const names = [m, ...(more ?? "").toLowerCase().split(/[\s,]+/)].filter(Boolean);
  return (h) => names.some((n) => n === h || (n.startsWith(".") && (h.endsWith(n) || h === n.slice(1))));
}
export type Host = { tenant: string; app: string; /** an older server does not say it */ appId?: string; /** the address of the system itself */ main?: string };

/** This visitor asked too often: that says nothing about what was asked for. */
export class Busy extends Error {}
/** The answer of GET /api/public/host; null: nobody has a site there. */
export async function hostAnswer(r: Pick<Response, "status" | "ok" | "json">): Promise<Host | null> {
  if (r.status === 404) return null;
  if (r.status === 429) throw new Busy();
  if (!r.ok) throw new Error(String(r.status));
  const x = (await r.json()) as Host | null;
  return x?.tenant && x.app ? x : null;
}

/** What an app can be called, as the server has it (appKeyRe in appadmin.go). */
const APP_KEY = /^[a-z][a-z0-9-]{1,38}[a-z0-9]$/;
/** The site of an address that says its app by the key; undefined when it holds the id already, or a word no app can have. */
export function siteByKey(path: string): Place | undefined {
  const p = placeOf(path);
  return p && !isId(p.app) && APP_KEY.test(p.app) ? p : undefined;
}
/** The same address with the id of its app; undefined while nobody knows that. */
export const siteById = (path: string, at: Host | null): string | undefined => (at?.appId && isId(at.appId) ? path.replace(/^(\/[^/]+\/site\/)[^/]+/, (_, front: string) => front + at.appId) : undefined);

/** Names that are never the domain of a site: the server refuses them as well. */
export function plainHost(raw: string | null | undefined): string {
  const h = (raw ?? "").split(",")[0].trim().toLowerCase().replace(/:\d+$/, "").replace(/\.$/, "");
  return !h.includes(".") || h.endsWith(".localhost") || /^[\d.]+$/.test(h) || !/^[a-z0-9.-]{4,253}$/.test(h) ? "" : h;
}

/** The domain somebody typed: a whole address may be pasted, and Thai letters are written the way DNS holds them. */
export function typedHost(raw: string): string {
  try { return plainHost(new URL(/^https?:\/\//i.test(raw.trim()) ? raw.trim() : `https://${raw.trim()}`).hostname); } catch { return ""; }
}

/**
 * Remembers for a minute which app a domain leads to, misses too. When the
 * server cannot be asked, what was known last goes on counting, and an unknown
 * name is taken for the system's own; it is asked again after a few seconds.
 * Anybody can ask for any name: names that lead nowhere make room first, so
 * that nobody pushes the real domains out with made-up ones.
 * The server counts how often a visitor (ip) asks. A refusal for that reason
 * is his alone: it is not remembered, nobody else waits for his question, and
 * he gets a Busy unless the site is known from before.
 */
export function hostMemory(ask: (host: string, ip: string) => Promise<Host | null>, { ttl = 60_000, retry = 5_000, most = 500, now = Date.now } = {}) {
  const kept = new Map<string, { at: number; of: Host | null }>(), asking = new Map<string, Promise<Host | null>>();
  const put = (h: string, at: number, of: Host | null) => {
    kept.delete(h);
    kept.set(h, { at, of });
    while (kept.size > most) {
      let out = kept.keys().next().value!;
      for (const [k, v] of kept) if (!v.of) { out = k; break; }
      kept.delete(out);
    }
  };
  return async (host: string, ip = ""): Promise<Host | null> => {
    const old = kept.get(host), who = `${ip} ${host}`;
    if (old && now() < old.at) return old.of;
    let p = asking.get(who);
    if (!p) {
      p = ask(host, ip).then((of) => { put(host, now() + ttl, of); return of; }, (x: unknown) => {
        if (x instanceof Busy) { if (old?.of) return old.of; throw x; }
        put(host, now() + retry, old?.of ?? null);
        return old?.of ?? null;
      }).finally(() => asking.delete(who));
      asking.set(who, p);
    }
    return p;
  };
}
