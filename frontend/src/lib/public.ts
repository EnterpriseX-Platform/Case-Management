"use client";
// Services for people without an account. The code of a case is kept in this
// tab only, and never stands in an address.
import { useEffect, useState } from "react";
import { api, ApiError, FileLimits, FileMeta, FileRef, StageView } from "./api";
import { learn } from "./href";
import type { Issued } from "./letters";
import type { Point } from "@lowcode/forms/differences";
import type { NewsItem } from "./news";
import { publicFile } from "./publicfile";
import type { RoundState } from "./rounds";
import type { Matter, MyData, NoticeNow, Purpose } from "./privacy";
import type { DataRuleDef, Schema } from "./api";
import { tenant, tkey, withTenant } from "./tenant";
import type { Text } from "@lowcode/core/text";
import type { Theme } from "@lowcode/look/theme";
import { useLoad } from "@lowcode/core/useLoad";

export type Offer = { app: string; /** the ids are missing from an older server */ appId?: string; process: string; processId?: string; title: Text; intro: Text; days?: number; appName: Text; round?: RoundState };
export type PublicHome = { services: Offer[]; news: NewsItem[]; org: string; notice: NoticeNow | null };
export type PublicForm = Offer & { /** missing while no round is open */ schema: Schema | null; purposes: Purpose[]; notice: NoticeNow | null; limits: FileLimits; ticket: string; rules?: DataRuleDef[]; look?: Theme[] };
export type Receipt = { number: string; code: string; at: string; from: string; due?: string; mailed?: boolean };
export type PublicStep = { id: string; name: string; note?: string; due?: string; schema: Schema; data: Record<string, unknown>; purposes: Purpose[]; points?: Point[] };
export type PublicCase = {
  /** the app it was sent to */ app?: string; appId?: string; number: string; title: Text; status: string; at: string; from: string; due?: string; closed?: string; stages: StageView[]; steps: PublicStep[];
  files: { id: string; name: string; size: number; contentType: string; at: string }[]; letters?: Issued[]; consents: MyData["consents"]; matters: Matter[]; limits: FileLimits; look?: Theme[];
  /** missing: this service has no messages */ talk?: { id: string; at: string; mine: boolean; reply?: string; text: string; gone?: boolean; files?: { id: string; name: string; size: number }[] }[] | null;
};

// The page of a service has the look of its app on top of that of the portal.
let look: Theme[] | undefined;
const looks = new Set<() => void>();
export function usePublicLook(x?: Theme[]) { useEffect(() => { if (!x?.length) return; look = x; looks.forEach((f) => f()); return () => { look = undefined; looks.forEach((f) => f()); }; }, [x]); }
export function useLookNow(): Theme[] | undefined {
  const [, set] = useState(0);
  useEffect(() => { const f = () => set((n) => n + 1); looks.add(f); f(); return () => { looks.delete(f); }; }, []);
  return look;
}

const CODE = "cm.code";
export const myCode = () => { try { return sessionStorage.getItem(tkey(CODE)) ?? ""; } catch { return ""; } };
export const setMyCode = (c: string) => { try { if (c) sessionStorage.setItem(tkey(CODE), c); else sessionStorage.removeItem(tkey(CODE)); } catch { /* storage blocked */ } };

/** Puts the code where the site of an app looks for it, before the old page leads there. */
const codeToSite = (c: string) => { try { sessionStorage.setItem(`${tkey(CODE)}.site`, c); sessionStorage.removeItem(tkey(CODE)); return true; } catch { return false; } };
/** Goes on with this request on the site of its app; false: the app has none. */
export async function onSite(app: string | undefined, code: string): Promise<boolean> {
  if (!app || !(await (await import("./site")).hasSite(app)) || !codeToSite(code)) return false;
  location.replace(withTenant(`/site/${encodeURIComponent(app)}/track`)); // a full load: the site has another frame
  return true;
}

/** A form that is being filled in: with its ticket, so that files already sent stay with it. */
type Kept = { form: Pick<PublicForm, "ticket">; data: Record<string, unknown>; at: number };
const KEPT = "cm.public", DAY = 23 * 3600_000;
const keptKey = (o: { app: string; process: string }) => `${tkey(KEPT)}.${o.app}.${o.process}`;
export function kept(o: { app: string; process: string }): Kept | null {
  try { const k: Kept | null = JSON.parse(sessionStorage.getItem(keptKey(o)) ?? "null"); return k && Date.now() - k.at < DAY ? k : null; } catch { return null; }
}
export function keep(o: { app: string; process: string }, ticket: string, data: Record<string, unknown> | null, at: number) {
  try { if (data) sessionStorage.setItem(keptKey(o), JSON.stringify({ form: { ticket }, data, at })); else sessionStorage.removeItem(keptKey(o)); } catch { /* storage blocked */ }
}

/** Answers to a step of a request that are not sent yet. */
export const stepDraft = (work: string) => ({ app: "track", process: work });

let home: { t: string; data: Promise<PublicHome> } | undefined;
export function usePublicHome() {
  return useLoad(() => {
    const t = tenant();
    if (!home || home.t !== t) home = { t, data: api.get<PublicHome>("/api/public").then((x) => { for (const o of x.services ?? []) { learn("app", o.app, o.appId ?? ""); learn("process", o.process, o.processId ?? ""); } return x; }) };
    const h = home;
    h.data.catch(() => { if (home === h) home = undefined; });
    return h.data;
  });
}

/** Sends one file with a header that says whose it is. */
export async function sendFile(path: string, f: File, head: Record<string, string>): Promise<FileMeta> {
  const r = await fetch(`${path}?name=${encodeURIComponent(f.name)}`, { method: "POST", headers: { "X-CM": "1", "Content-Type": "application/octet-stream", ...head }, body: f });
  const d = await r.json().catch(() => null);
  if (!r.ok) throw new ApiError(r.status, d?.error || "error");
  return d as FileMeta;
}

export async function openPublicFile(f: FileRef) {
  const url = URL.createObjectURL(await publicFile(f.id));
  const a = document.createElement("a");
  a.href = url; a.download = f.name; a.click();
  setTimeout(() => URL.revokeObjectURL(url), 60_000);
}
