"use client";
// The lines of one or several copies, and what is written after them
// (lib/runtimefollow.ts).
import { useEffect, useRef, useState } from "react";
import { api, openStream, sessionEnded } from "@/lib/api";
import { trouble, Trouble } from "@/lib/runtime";
import { followLogs } from "@/lib/runtimefollow";
import { add, Ask, Line, LogPage, logPath } from "@/lib/runtimelog";

export type Query = { since: string; search: string; previous: boolean; container?: string };
type Said = { lines: Line[]; /** which question they answer */ of?: string; cut?: boolean; note?: string; trouble?: Trouble; /** copies that are gone */ gone: string[]; /** following: no answer just now */ away?: boolean };

export function useLog(pods: string[], q: Query, follow: boolean, turn: number): Said {
  const [s, set] = useState<Said>({ lines: [], gone: [] });
  const next = useRef<Record<string, string | undefined>>({}), key = JSON.stringify([pods, q, turn]);
  const ask: Ask = { search: q.search || undefined, container: q.container };

  useEffect(() => {
    let dead = false;
    if (!pods.length) { set({ lines: [], gone: [], of: key }); return; }
    Promise.allSettled(pods.map((p) => api.get<LogPage>(logPath(p, { ...ask, lines: 2000, since: q.since || undefined, previous: q.previous })))).then((rs) => {
      if (dead) return;
      const ok = rs.flatMap((r) => (r.status === "fulfilled" ? [r.value] : [])), no = rs.flatMap((r, i) => (r.status === "rejected" ? [{ pod: pods[i], e: trouble(r.reason) }] : []));
      next.current = Object.fromEntries(ok.map((x) => [x.pod, x.next]));
      const lines = add([], ok);
      set({ of: key, lines, gone: no.map((x) => x.pod), cut: ok.some((x) => x.cut) || ok.reduce((a, x) => a + x.lines.length, 0) > lines.length, note: ok.find((x) => x.note)?.note, trouble: ok.length ? undefined : no[0]?.e });
    });
    return () => { dead = true; };
  }, [key]); // eslint-disable-line react-hooks/exhaustive-deps

  const loaded = s.of === key && !s.trouble;
  useEffect(() => {
    if (!follow || !loaded || q.previous) return;
    return followLogs({
      pods: pods.filter((p) => !s.gone.includes(p)), ask, next: next.current, get: (p) => api.get<LogPage>(p), open: openStream, quiet: () => document.hidden || sessionEnded(),
      lines: (more, cut) => set((x) => { const lines = add(x.lines, more); return lines === x.lines && !x.away && !cut ? x : { ...x, lines, away: false, cut: x.cut || cut }; }),
      gone: (pod) => set((x) => ({ ...x, gone: [...x.gone, pod] })), away: () => set((x) => ({ ...x, away: true })),
    });
  }, [key, loaded, follow]); // eslint-disable-line react-hooks/exhaustive-deps
  return s;
}
