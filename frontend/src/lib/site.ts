"use client";
// The site of an app on the web: what a visitor may know of it, the account
// of a visitor, the domains. The shapes are in sitemodel.ts, addresses in siteaddr.ts.
import { useEffect, useState } from "react";
import { api, ApiError, getSession, Screen, setSession, SESSION_BACK } from "./api";
import { keyOf, learn, setIds } from "./href";
import { t } from "./i18n";
import { clearLocal } from "./localAuth";
import { setMyCode, type PublicCase } from "./public";
import type { Site, SiteRequest } from "./sitemodel";
import { appHere, siteNow, stripTenant, tenant, withTenant } from "./tenant";

export * from "./siteaddr";
export * from "./sitemodel";

// ---- the domains of a site, for administrators
export type SiteDomain = {
  host: string; /** waiting: the record was never seen; lost: it was there and is gone */ state: "waiting" | "proven" | "lost";
  /** the TXT record that proves it: _case-site.{host} */ name: string; value: string;
  /** when it was asked last, when it was proven, since when it is lost, when it is switched off */ checked?: string; proven?: string; lost?: string; off?: string;
};
const domains = (app: string) => `/api/apps/${encodeURIComponent(app)}/domains`;
export const siteDomains = {
  all: (app: string) => api.get<SiteDomain[]>(domains(app)).then((x) => x ?? []),
  add: (app: string, host: string) => api.post<SiteDomain>(domains(app), { host }),
  check: (app: string, host: string) => api.post<SiteDomain>(`${domains(app)}/${encodeURIComponent(host)}/check`, {}),
  drop: (app: string, host: string) => api.del(`${domains(app)}/${encodeURIComponent(host)}`),
};

// ---- the account of a visitor
export type MySite = { name: string; email: string; requests: SiteRequest[]; /** begun and not sent */ drafts?: { process: string; processId?: string; at: string }[] };
export type SiteDraft = { data: Record<string, unknown>; ticket?: string; at: string };
const mine = (id: string) => `/api/me/site/${encodeURIComponent(id)}`, draft = (process: string) => `/api/me/site/drafts/${encodeURIComponent(process)}`;
export const mySite = {
  all: () => api.get<MySite>("/api/me/site"),
  /** Another name; the account shows it at once. */
  rename: async (name: string) => { await api.put("/api/me/site", { name }); const s = getSession(); if (s) setSession({ ...s, name }); },
  one: (id: string) => api.get<PublicCase>(mine(id)),
  /** the same calls as for a code (/api/public/track/…), with the account instead */
  act: (id: string, what: "send" | "ask" | "consent" | "talk", body: object) => api.post<PublicCase>(`${mine(id)}/${what}`, body),
  tick: (id: string, work: string, point: string, done: boolean) => api.post(`${mine(id)}/point`, { work, point, done }),
  files: (id: string) => `${mine(id)}/files`,
  file: (id: string, file: string) => api.download(`${mine(id)}/file`, { file }),
  claim: (code: string) => api.post<{ id: string }>("/api/me/site/claim", { code }),
  draft: (process: string) => api.get<SiteDraft | null>(draft(process)).catch((x: ApiError) => { if (x.status === 404) return null; throw x; }),
  keep: (process: string, x: Pick<SiteDraft, "data" | "ticket">) => api.put(draft(process), x),
  forget: (process: string) => api.del(draft(process)).catch(() => {}),
  /** Name, e-mail, password and the notice that was shown; the answer never says whether the address is known. */
  signUp: (x: { name: string; email: string; password: string; notice: string }) => api.post("/api/public/site/signup", x),
};

/** What the page of a person looks like, for the preview in the designer. */
export function exampleRequests(site?: Site): MySite {
  const day = (n: number) => new Date(Date.now() - n * 86_400_000).toISOString(), of = (i: number) => site?.services[i % (site.services.length || 1)]?.title ?? t("Example");
  return { name: t("Somchai (example)"), email: "", requests: [
    { id: "1", number: "0012/2570", service: of(0), title: "", status: "running", stage: t("Documents are missing"), todo: true, updatedAt: day(1) },
    { id: "2", number: "0009/2570", service: of(1), title: "", status: "running", stage: t("In review"), todo: false, updatedAt: day(4) },
    { id: "3", number: "0003/2570", service: of(2), title: "", status: "completed", todo: false, updatedAt: day(30) }] };
}

// ---- the site this page belongs to
type State = { of: string; site?: Site; error?: string; off?: boolean };
let state: State = { of: "" };
let told: { site: Site; pages: Record<string, Screen> } | undefined; // in the preview of the designer: the draft, as it is typed
const subs = new Set<() => void>();
const say = () => subs.forEach((f) => f());
const inPreview = () => typeof window !== "undefined" && window.parent !== window && window.name.startsWith("cm-draft:");

/** What a site says of its own ids; an older server says nothing. */
const know = (site: Site) => { if (site.ids) setIds(site.ids); learn("app", site.app, site.appId ?? ""); };

function load(again = false) {
  const at = siteNow(), of = at ? `${at.tenant}/${appHere()}` : ""; // the same site when its address turns to the id
  if (!of || (state.of === of && !again)) return;
  if (state.of !== of) state = { of };
  api.get<Site>("/api/public/site").then((site) => { if (state.of === of) { know(site); state = { of, site }; say(); } })
    .catch((x: ApiError) => { if (state.of === of) { state = { of, off: x.status === 404, error: x.message || " " }; say(); } });
}
if (typeof window !== "undefined") {
  window.addEventListener(SESSION_BACK, () => load(true));
  if (inPreview()) {
    window.addEventListener("message", (e) => {
      if (e.origin !== location.origin || e.source !== window.parent || !e.data?.cmSite) return;
      told = e.data.cmSite; if (told) know(told.site); say();
    });
    window.parent.postMessage({ cmSitePlease: true }, location.origin);
  }
}

/** What the site shows. off: there is no site at this address. In the designer it is the draft. */
export function useSite(): { site?: Site; error?: string; off?: boolean; /** shown inside the designer */ preview: boolean; again: () => void } {
  const [, set] = useState(0);
  useEffect(() => {
    const f = () => set((n) => n + 1);
    subs.add(f); load(); f();
    return () => { subs.delete(f); };
  }, []);
  return { ...(told ? { site: told.site } : state), preview: inPreview(), again: () => load(true) };
}

/** One page of the site: its own copy in the designer, else from the server. */
export function sitePage(ref: string): Promise<Screen> {
  if (!told) return api.get<Screen>(`/api/public/site/pages/${encodeURIComponent(ref)}`);
  const page = told.pages[keyOf("screen", ref)]; // kept by name
  return page ? Promise.resolve(page) : Promise.reject(new ApiError(404, ""));
}

/** Whether an app has a site, for the old addresses that lead to it; asked once. */
const have = new Map<string, Promise<boolean>>();
export function hasSite(app: string): Promise<boolean> {
  const k = `${tenant()}/${app}`;
  if (!have.has(k)) have.set(k, fetch("/api/public/site", { headers: { "X-App": app } }).then((r) => r.ok).catch(() => { have.delete(k); return false; }));
  return have.get(k)!;
}

/** An old address of the pages for everyone leads to the site of its app, when it has one. undefined: not known yet; true: on the way there. */
export function useSiteInstead(app: string | undefined, path: string): boolean | undefined {
  const [go, set] = useState<boolean>();
  useEffect(() => {
    if (!app) return;
    let on = true;
    // a full load: the site has another frame than this page
    void hasSite(app).then((yes) => { if (!on) return; set(yes); if (yes) location.replace(withTenant(`/site/${encodeURIComponent(app)}${path}`)); });
    return () => { on = false; };
  }, [app, path]);
  return go;
}

// ---- who is here
export type Visitor = { id: string; name: string };
/** Who is signed in; undefined until it is known, null for nobody. */
export function useVisitor(): Visitor | null | undefined {
  const [v, set] = useState<Visitor | null>();
  useEffect(() => {
    const f = () => { const s = getSession(); set((old) => (s ? (old?.id === s.id && old.name === s.name ? old : { id: s.id, name: s.name || s.id }) : null)); };
    f();
    for (const x of ["cm-session", "storage", SESSION_BACK]) window.addEventListener(x, f);
    return () => { for (const x of ["cm-session", "storage", SESSION_BACK]) window.removeEventListener(x, f); };
  }, []);
  return v;
}

/** A page may still know a name whose sign-in ended meanwhile (too long ago, the account was closed). It is taken away without a word: on a computer that several people use, nobody should see who was here. The pages of one's own requests ask for the sign-in instead, so nothing typed there is lost. */
export async function forgetEnded() {
  const was = getSession();
  if (!was || /^\/(me|s)(\/|$)/.test(stripTenant(location.pathname))) return;
  try {
    const r = await fetch("/api/me/site", { headers: { "X-CM": "1" } });
    if (r.status === 401 && getSession()?.id === was.id) { clearLocal(); setSession(null); }
  } catch { /* offline: known again when there is a connection */ }
}

/** Signs out here and on the server; nothing of the person stays in this tab. */
export async function leaveSite() {
  try { await fetch("/api/auth/logout", { method: "POST", headers: { "X-CM": "1" } }); } catch { /* offline */ }
  clearLocal(); setMyCode(""); setSession(null);
}
