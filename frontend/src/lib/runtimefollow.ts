// What is written to logs from now on. One copy is followed as a stream;
// several, or one whose stream does not get through, are asked every few
// seconds. It goes on over the end of a stream (the server ends each after a
// few minutes) and while the server itself is replaced.
import { trouble } from "./runtime.ts";
import { logPath, sse, type Ask, type LogPage, type Raw } from "./runtimelog.ts";

export type Following = {
  pods: string[]; ask: Ask; /** the time of the last line of each copy, kept up to date here */ next: Record<string, string | undefined>;
  get: (path: string) => Promise<LogPage>; open: (path: string, signal: AbortSignal) => Promise<Response>;
  /** nobody looks, or nobody is signed in: ask later */ quiet: () => boolean;
  lines: (more: { pod: string; lines: Raw[] }[], cut: boolean) => void; /** a copy is not in the cluster any more */ gone: (pod: string) => void; away: () => void;
  every?: number; draw?: number;
};

export function followLogs({ pods, ask, next, get, open, quiet, lines, gone, away, every = 3000, draw = 250 }: Following): () => void {
  let dead = false, timer: ReturnType<typeof setTimeout> | undefined, drawing: ReturnType<typeof setTimeout> | undefined, wait: Raw[] = [];
  const live = [...pods], stop = new AbortController(), later = (f: () => void, ms: number) => { timer = setTimeout(f, ms); };

  const poll = async () => {
    if (!quiet()) {
      const asked = [...live];
      const rs = await Promise.allSettled(asked.map((p) => get(logPath(p, { ...ask, lines: 2000, ...(next[p] ? { after: next[p] } : { since: "10s" }) }))));
      if (dead) return;
      const ok: LogPage[] = [];
      let none = false;
      rs.forEach((r, i) => {
        if (r.status === "fulfilled") { ok.push(r.value); if (r.value.lines.length) next[asked[i]] = r.value.next; return; }
        // only "not found" is an answer about the copy: "slow down" and the like pass
        if (trouble(r.reason).kind === "other" && r.reason?.status === 404) { live.splice(live.indexOf(asked[i]), 1); gone(asked[i]); } else none = true;
      });
      if (ok.length) lines(ok, ok.some((x) => x.cut)); else if (none) away();
    }
    if (live.length) later(poll, every);
  };

  const flush = () => { clearTimeout(drawing); drawing = undefined; const more = wait; wait = []; if (more.length && !dead) lines([{ pod: live[0], lines: more }], false); };
  const stream = async () => {
    const pod = live[0];
    let why = "broken";
    try {
      const r = await open(logPath(pod, { ...ask, after: next[pod] }, true), stop.signal), read = r.body!.getReader(), text = new TextDecoder();
      lines([], false); // it answers
      for (let rest = ""; ;) {
        const { done, value } = await read.read();
        if (done || dead) break;
        const x = sse(rest + text.decode(value, { stream: true }));
        rest = x.rest;
        for (const e of x.events) {
          const l = JSON.parse(e.data);
          if (e.event === "end") why = l.why; else { next[pod] = l.at; wait.push(l); }
        }
        if (wait.length) drawing ??= setTimeout(flush, draw); // many lines at once are drawn once
      }
    } catch { /* the plain questions find out what is wrong */ }
    if (dead) return;
    flush();
    if (why === "time" || why === "lines") later(stream, 100); else later(poll, why === "end" ? every : 0);
  };

  if (live.length === 1) void stream(); else if (live.length) later(poll, every);
  return () => { dead = true; stop.abort(); clearTimeout(timer); clearTimeout(drawing); };
}
