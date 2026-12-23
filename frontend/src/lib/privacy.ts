// Personal data: purposes, notices, consents, requests.
import { useEffect, useState } from "react";
import { api } from "./api";
import { appKey } from "./tenant";
import { useOutside } from "./outside";
import type { AppNotice, Text } from "./app";

export type Purpose = { key: string; name: Text; text: Text; basis: string; law?: string; recipients?: string; abroad?: string; keep?: string; onWithdraw?: string; no: number; off?: boolean; at: string };
export type Matter = { id: string; kind: string; app?: string; user: string; text: string; cases?: string[]; at: string; dueAt: string; state: "open" | "done" | "refused"; steps: { at: string; by: string; text: string; open?: boolean }[] | null;
  people?: number; risk?: string; reported?: string; told?: string };
export type MyData = {
  person: Record<string, any>; signIns: number;
  notices: { app?: string; title: Text; sum: string; at: string }[];
  consents: { app?: string; purpose: string; name: Text; text: string; given: boolean; at: string; then?: string; newer?: boolean; asked: number; yes: number }[];
  cases: { id: string; number: string; title: string; app?: string; type: string; status: string; createdAt: string; erased?: string }[];
};
export type Destruction = { id: string; process?: string; reason: string; status: "asked" | "running" | "refused" | "done"; askedBy: string; askedAt: string; decidedBy?: string; decidedAt?: string; answer?: string;
  cases: { id: string; number: string; process: string; closedAt: string; state?: string; files?: number }[] | null };
export type NoticeNow = { sum: string; app?: string; notice: AppNotice; since: string; acked?: string };

export const BASES: [string, string][] = [["consent", "Consent"], ["public", "Public task"], ["legal", "Duty by law"], ["contract", "Contract"], ["vital", "To protect life"], ["legitimate", "Legitimate interest"], ["archive", "Archive or research"]];
export const ASKS: [string, string][] = [["access", "See my data"], ["copy", "Get a copy"], ["correct", "Correct something"], ["erase", "Erase my data"], ["object", "Object to a use"], ["restrict", "Stop using it for now"]];
export const kindText = (k: string) => (k === "breach" ? "Breach of personal data" : ASKS.find(([x]) => x === k)?.[1] ?? k);

let cache: { app: string; data: Promise<Purpose[]> } | undefined;
export const purposesChanged = () => { cache = undefined; };
export function usePurposes(): Purpose[] | undefined {
  const out = useOutside();
  const [p, setP] = useState<Purpose[]>();
  useEffect(() => {
    if (out) return;
    const app = appKey();
    if (!cache || cache.app !== app) cache = { app, data: api.get<Purpose[]>("/api/purposes").then((x) => x ?? []) };
    cache.data.then(setP).catch(() => { cache = undefined; });
  }, []); // eslint-disable-line react-hooks/exhaustive-deps
  return out?.purposes ?? p;
}

/** The notice in force here, with whether the person confirmed it. */
export function useNotice(me?: string): [NoticeNow | null | undefined, (n: NoticeNow) => void] {
  const [n, setN] = useState<NoticeNow | null>();
  const app = typeof window === "undefined" ? "" : appKey();
  useEffect(() => { if (me) api.get<{ notice: NoticeNow | null }>("/api/notice").then((x) => setN(x.notice)).catch(() => setN(null)); }, [me, app]);
  return [n, setN];
}
