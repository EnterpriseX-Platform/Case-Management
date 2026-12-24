"use client";
// What a person keeps at hand in an app: pinned entries and cases, and the
// cases opened last. The server keeps it, so it is there on every device.
import { useEffect, useState } from "react";
import { api } from "./api";
import { toIds } from "./href";
import { appHere } from "./tenant";

export type Place = { /** an entry of the menu (its key, or its address outside an app) or a case */ kind: "entry" | "case"; ref: string; label?: string };
export type Places = { pins: Place[]; recent: Place[] };

let now: { app: string; p?: Places } | undefined;
const subs = new Set<() => void>();
const put = (app: string, p?: Places) => { now = { app, p }; subs.forEach((f) => f()); };
const load = () => { const app = appHere(); api.get<Places>("/api/places").then((p) => put(app, p)).catch(() => {}); };

export function usePlaces(me?: string): Places | undefined {
  const [, set] = useState(0), app = appHere();
  useEffect(() => {
    const f = () => set((n) => n + 1);
    subs.add(f);
    if (me && now?.app !== app) { put(app); load(); }
    return () => { subs.delete(f); };
  }, [me, app]);
  return now?.app === app ? now.p : undefined;
}
export const pinned = (p: Places | undefined, x: Place) => !!p?.pins.some((y) => y.kind === x.kind && toIds(y.ref) === toIds(x.ref));
export const pin = (x: Place, on: boolean) => { const app = appHere(); return api.put<Places>("/api/places/pins", { kind: x.kind, ref: x.ref, on }).then((p) => put(app, p)); };
/** Notes a case as opened; that it cannot be noted is no reason to disturb anybody. */
export const visited = (id: string) => { api.put(`/api/places/recent/${encodeURIComponent(id)}`, {}).then(load).catch(() => {}); };
