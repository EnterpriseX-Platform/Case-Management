"use client";
// The app of the current address: its menu, first page and look, as the
// person sees them. Loaded once per app.
import { useEffect, useState } from "react";
import { api, SESSION_BACK } from "./api";
import { appKey, draftOf, setDraft } from "./tenant";
import { tx, type Text } from "./text";
import type { Theme } from "./theme";
import type { Screen } from "./api";
import type { Dash } from "../app/dashboards/model";

export type { Text };
export { part, tx, withPart } from "./text";
export type AppMenu = { key: string; label: Text; group?: Text; kind: "home" | "work" | "cases" | "new" | "dashboard" | "page" | "news" | "link"; ref?: string; roles?: string[] };
export type AppHome = { roles?: string[]; kind: "page" | "dashboard" | "work"; ref?: string };
export type AppNotice = { title: Text; body: Text; url?: string };
export type AppRole = { key: string; name: Text; roles?: string[] };
export type AppRule = { role: string; create?: boolean; see?: "" | "org" | "all"; manage?: boolean };
export type AppPart = { process: string; versionId: string; versionNo?: number; prefix?: string; rules?: AppRule[]; public?: PublicService };
/** A micro app offered on the web to people without an account. */
export type PublicService = { title: Text; intro: Text; days?: number; email?: string; name?: string };
export type AppContent = {
  name: Text; description?: string; parts?: AppPart[]; roles?: AppRole[]; menu?: AppMenu[]; homes?: AppHome[]; theme?: Theme; notice?: AppNotice;
  /** in a release: the copies it runs with */ screens?: Screen[]; dashboards?: Dash[];
};
export type AppView = {
  key: string; name: Text; description?: string; release: number; preview?: boolean; paused?: boolean; menu: AppMenu[]; home?: AppHome;
  parts: { process: string; name: string; create?: boolean }[]; roles: AppRole[]; theme?: Theme; notice?: AppNotice; mayEdit?: boolean; allRoles?: AppRole[];
};
export type MyApp = { key: string; name: Text; description?: string; theme?: Theme; work: number; duties?: string[] };

/** Where a menu entry leads. */
export function menuHref(m: AppMenu): string {
  const r = encodeURIComponent(m.ref ?? "");
  switch (m.kind) {
    case "work": return "/work";
    case "cases": return "/cases";
    case "new": return `/cases/new?type=${r}`;
    case "dashboard": return `/dashboards/${r}`;
    case "page": return `/p/${r}`;
    case "news": return "/news";
    case "link": return m.ref ?? "/home";
    default: return "/home";
  }
}

type State = { id: string; app: AppView | null; error?: string };
let state: State = { id: "", app: null };
const subs = new Set<() => void>();
const idNow = () => { const k = appKey(); const d = k ? draftOf(k) : null; return k ? `${k}|${d ? "draft" : ""}|${d?.as ?? ""}` : ""; };

const told = () => subs.forEach((f) => f());
/** again: the same app once more; what is shown stays until the answer comes. */
function load(again = false) {
  const id = idNow();
  if (state.id === id && !again) return;
  if (state.id !== id) state = { id, app: null };
  if (!id) return;
  const as = draftOf()?.as;
  api.get<AppView>(`/api/app${as ? `?as=${encodeURIComponent(as)}` : ""}`)
    .then((app) => { if (state.id === id) { state = { id, app }; told(); } })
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

/** A role as people read it: the name the app gave it, else its key. */
export function roleText(role?: string): string {
  if (!role) return "";
  const m = /^a:([^:]+):(.+)$/.exec(role);
  const key = m ? m[2] : role;
  return (m && state.app?.key === m[1] && tx(state.app.allRoles?.find((r) => r.key === key)?.name)) || key;
}

/** What the menu of the app calls a page, so that its heading says the same; the usual heading outside. */
export function useMenuLabel(kind: AppMenu["kind"], ref: string | undefined, usual: string): string {
  const { app } = useApp();
  return tx(app?.menu.find((m) => m.kind === kind && (!ref || m.ref === ref))?.label) || usual;
}
