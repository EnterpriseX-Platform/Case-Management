"use client";
// The app of the current address: its menu, first page and look, as the
// person sees them. Loaded once per app.
import type { PartPick } from "./pick";
import { useEffect, useState } from "react";
import { api, SESSION_BACK } from "./api";
import { learn } from "./href";
import { appHere, draftOf, setDraft, siteNow } from "./tenant";
import { tx, type Text } from "@lowcode/core/text";
import { orgRoleName } from "./rolenames";
import { type Theme } from "@lowcode/look/theme";
import { type Dataset } from "./datasets";
import type { Screen } from "./api";
import type { CaseView } from "@lowcode/tables/caselist";
import type { Period } from "./period";
import type { Dash } from "@lowcode/dashboards/model";
import type { SiteSettings } from "./sitemodel";
import type { Linked, Need } from "./linked";

export type { Text };
export { part, tx, withPart } from "@lowcode/core/text";
export type AppMenu = { key: string; label: Text; group?: Text; kind: "home" | "work" | "cases" | "list" | "new" | "dashboard" | "report" | "page" | "news" | "documents" | "calendar" | "link"; ref?: string; roles?: string[]; icon?: string; /** the number beside it: "work", "own" (its own list), "none" or a list */ count?: string };
export type AppHome = { roles?: string[]; kind: "page" | "dashboard" | "work"; ref?: string };
export type AppNotice = { title: Text; body: Text; url?: string };
export type AppRole = { key: string; name: Text; roles?: string[] };
export type AppRule = { role: string; create?: boolean; see?: "" | "org" | "below" | "all"; manage?: boolean; /** rights taken away: export, print, delete */ without?: string[] };
export type AppPart = { process: string; versionId: string; versionNo?: number; prefix?: string; rules?: AppRule[]; /** other versions, by rules */ pick?: PartPick; public?: PublicService; /** what differs from the look of the app */ theme?: Theme };
/** A micro app offered on the web to people without an account. */
export type PublicService = { title: Text; intro: Text; days?: number; email?: string; name?: string };
export type AppContent = {
  name: Text; /** for the bar at the top, where the name does not fit */ short?: Text; description?: string; parts?: AppPart[]; roles?: AppRole[]; menu?: AppMenu[]; homes?: AppHome[]; theme?: Theme; notice?: AppNotice; /** what other systems and the public read */ datasets?: Dataset[];
  /** in a release: the copies it runs with */ screens?: Screen[]; dashboards?: Dash[];
  /** lists of cases of the app */ lists?: CaseView[];
  /** the app works by year */ period?: { by: string; ahead?: number };
  /** its site on the web, for everyone */ site?: SiteSettings;
  /** what it wants from systems outside, and the tables of them it works with */ needs?: Need[]; linked?: Linked[];
};
export type AppView = {
  /** missing from an older server */ id?: string; key: string; name: Text; short?: Text; description?: string; release: number; preview?: boolean; paused?: boolean; menu: AppMenu[]; home?: AppHome;
  parts: { process: string; processId?: string; name: string; create?: boolean; theme?: Theme }[]; roles: AppRole[]; theme?: Theme; notice?: AppNotice; mayEdit?: boolean; allRoles?: AppRole[]; /** sees what is for every role */ all?: boolean; period?: Period; /** by entry of the menu: what its number counts, where that is another list */ counted?: Record<string, Text>;
};
export type MyApp = { id?: string; key: string; name: Text; description?: string; theme?: Theme; work: number; duties?: string[] };

/** Where a menu entry leads. */
export function menuHref(m: AppMenu): string {
  const r = encodeURIComponent(m.ref ?? "");
  switch (m.kind) {
    case "work": return "/work";
    case "cases": return "/cases";
    case "list": return `/cases?list=${r}`;
    case "new": return `/cases/new?type=${r}`;
    case "dashboard": return `/dashboards/${r}`;
    case "report": return `/dashboards/reports/${r}`;
    case "page": return `/p/${r}`;
    case "news": return "/news";
    case "documents": return "/documents";
    case "calendar": return m.ref ? `/calendar?id=${r}` : "/calendar";
    case "link": return m.ref ?? "/home";
    default: return "/home";
  }
}

type State = { id: string; app: AppView | null; error?: string };
let state: State = { id: "", app: null };
const subs = new Set<() => void>();
const idNow = () => { const k = appHere(); const d = k ? draftOf() : null; return k ? `${k}|${d ? "draft" : ""}|${d?.as ?? ""}` : ""; };

const told = () => subs.forEach((f) => f());
/** again: the same app once more; what is shown stays until the answer comes. */
function load(again = false) {
  const id = idNow();
  if (state.id === id && !again) return;
  if (state.id !== id) state = { id, app: null };
  if (!id || siteNow()) return; // the pages for the public have what they need from the site
  const as = draftOf()?.as;
  api.get<AppView>(`/api/app${as ? `?as=${encodeURIComponent(as)}` : ""}`)
    .then((app) => { learn("app", app.key, app.id ?? ""); if (state.id === id) { state = { id, app }; told(); } })
    .catch((e) => {
      if (state.id !== id) return;
      if (e.status === 401) return; // the sign-in on top of the page asks again
      if (draftOf()) { setDraft(null); load(); told(); return; } // not theirs to preview: the app as people use it
      state = { id, app: null, error: e.message || " " };
      told();
    });
}
if (typeof window !== "undefined") window.addEventListener(SESSION_BACK, () => load(true));

/** The current app; `app` is null outside every app and while it loads. */
export function useApp(signedIn = true): { inApp: boolean; app: AppView | null; error?: string } {
  const [, set] = useState(0);
  const id = typeof window === "undefined" ? "" : idNow();
  useEffect(() => {
    const f = () => set((n) => n + 1);
    subs.add(f);
    if (signedIn) { load(); f(); }
    return () => { subs.delete(f); };
  }, [id, signedIn]);
  return { inApp: !!id, app: state.id === id ? state.app : null, error: state.id === id ? state.error : undefined };
}

/** A role as people read it: the name the app or the organisation gave it, else its key. */
export function roleText(role?: string): string {
  if (!role) return "";
  const m = /^a:([^:]+):(.+)$/.exec(role);
  const key = m ? m[2] : role;
  // a role of the organisation that it gave no name goes by the one the app has for it
  const here = !m || state.app?.key === m[1] ? tx(state.app?.allRoles?.find((r) => r.key === key)?.name) : "";
  return (m ? here : orgRoleName(role) || here) || key;
}

/** Says which case type a page is about, so that the micro app's own look is shown while the page stands. */
let about = "";
export function useAbout(process?: string) {
  useEffect(() => {
    if (!process) return;
    about = process; told();
    return () => { if (about === process) { about = ""; told(); } };
  }, [process]);
}
/** The look of the micro app the current page is about. */
export const partLook = (app: AppView | null) => (about ? app?.parts.find((p) => p.process === about)?.theme : undefined);

/** What the menu of the app calls a page, so that its heading says the same; the usual heading outside. */
export function useMenuLabel(kind: AppMenu["kind"], ref: string | undefined, usual: string): string {
  const { app } = useApp();
  return tx(app?.menu.find((m) => m.kind === kind && (!ref || m.ref === ref))?.label) || usual;
}
