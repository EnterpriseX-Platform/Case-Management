"use client";
// Services for people without an account. The code of a case is kept in this
// tab only, and never stands in an address.
import { api, ApiError, FileLimits, FileMeta, FileRef, fetchBlob, StageView } from "./api";
import type { Issued } from "./letters";
import type { NewsItem } from "./news";
import type { Matter, MyData, NoticeNow, Purpose } from "./privacy";
import type { DataRuleDef, Schema } from "./api";
import { tenant, tkey } from "./tenant";
import type { Text } from "./text";
import { useLoad } from "./useLoad";

export type Offer = { app: string; process: string; title: Text; intro: Text; days?: number; appName: Text };
export type PublicHome = { services: Offer[]; news: NewsItem[]; org: string; notice: NoticeNow | null };
export type PublicForm = Offer & { schema: Schema; purposes: Purpose[]; notice: NoticeNow | null; limits: FileLimits; ticket: string; rules?: DataRuleDef[] };
export type Receipt = { number: string; code: string; at: string; from: string; due?: string; mailed?: boolean };
export type PublicStep = { id: string; name: string; note?: string; due?: string; schema: Schema; data: Record<string, unknown>; purposes: Purpose[] };
export type PublicCase = {
  number: string; title: Text; status: string; at: string; from: string; due?: string; closed?: string; stages: StageView[]; steps: PublicStep[];
  files: { id: string; name: string; size: number; contentType: string; at: string }[]; letters?: Issued[]; consents: MyData["consents"]; matters: Matter[]; limits: FileLimits;
};

const CODE = "cm.code";
export const myCode = () => { try { return sessionStorage.getItem(tkey(CODE)) ?? ""; } catch { return ""; } };
export const setMyCode = (c: string) => { try { if (c) sessionStorage.setItem(tkey(CODE), c); else sessionStorage.removeItem(tkey(CODE)); } catch { /* storage blocked */ } };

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

let home: { t: string; data: Promise<PublicHome> } | undefined;
export function usePublicHome() {
  return useLoad(() => {
    const t = tenant();
    if (!home || home.t !== t) home = { t, data: api.get<PublicHome>("/api/public") };
    const h = home;
    h.data.catch(() => { if (home === h) home = undefined; });
    return h.data;
  });
}

/** Sends one file with a header that says whose it is. */
export async function sendFile(path: string, f: File, head: Record<string, string>): Promise<FileMeta> {
  const r = await fetch(`${path}?name=${encodeURIComponent(f.name)}`, { method: "POST", headers: { "X-CM": "1", "Content-Type": "application/octet-stream", ...head }, body: f });
  const d = await r.json().catch(() => null);
  if (!r.ok) throw new ApiError(r.status, d?.error ?? r.statusText);
  return d as FileMeta;
}

export async function openPublicFile(f: FileRef) {
  const url = URL.createObjectURL(await fetchBlob(`/api/public/files/${f.id}`));
  const a = document.createElement("a");
  a.href = url; a.download = f.name; a.click();
  setTimeout(() => URL.revokeObjectURL(url), 60_000);
}
