// Lines of logs as the page keeps them: joined from several copies, the
// newest 5,000 of them, drawn in pieces so that a new line draws one piece.
export type Raw = { at: string; text: string };
export type Line = Raw & { /** counts up and never changes: the place in the page */ id: number; pod: string; /** says that something went wrong */ bad: boolean };
export type LogPage = { pod: string; container: string; containers: string[]; lines: Raw[]; next?: string; cut?: boolean; note?: string };
export const MOST = 5000, PIECE = 100;

const LEVEL = /"(?:level|severity|lvl)"\s*:\s*"?(\w+)|\b(?:level|severity|lvl)=(\w+)/i;
const SERIOUS = /^(err|error|fatal|panic|crit|critical|alert|emerg)/i;
const WORDS = /\b(ERROR|FATAL|PANIC|CRITICAL|EMERG)\b|\b(panic|fatal|fatal error):|\b\w*(Error|Exception)\b:|\bUnhandled|\bOOM/;
const MORE = /^(\s{2,}|\t|goroutine \d|Caused by:)/;
/** Whether a line tells an error. What says its level is believed; a line that goes on (a stack) belongs to the one before. */
export function isBad(text: string, before = false): boolean {
  const l = LEVEL.exec(text);
  if (l) return SERIOUS.test(l[1] ?? l[2]);
  return WORDS.test(text) || (before && MORE.test(text));
}

/** Adds lines below those that are there; what came from several copies is put in the order of time. */
export function add(have: Line[], more: { pod: string; lines: Raw[] }[], most = MOST): Line[] {
  const last = new Map<string, boolean>();
  for (const x of have) last.set(x.pod, x.bad);
  const fresh = more.flatMap(({ pod, lines }) => lines.map((x) => { const bad = isBad(x.text, last.get(pod)); last.set(pod, bad); return { ...x, pod, bad }; }));
  if (!fresh.length) return have;
  if (more.length > 1) fresh.sort((a, b) => time(a.at) - time(b.at) || (a.at < b.at ? -1 : a.at > b.at ? 1 : 0)); // stable: lines of one moment stay in order
  let id = have.length ? have[have.length - 1].id : -1;
  const all = have.concat(fresh.map((x) => ({ ...x, id: ++id })));
  return all.length > most ? all.slice(-most) : all;
}
const time = (s: string) => new Date(s).getTime();

/** Pieces of the lines shown; a piece keeps its number, so only the last one changes when a line comes. */
export function pieces(lines: Line[]): { key: number; lines: Line[] }[] {
  const out: { key: number; lines: Line[] }[] = [];
  for (const x of lines) {
    const key = Math.floor(x.id / PIECE), p = out[out.length - 1];
    if (p?.key === key) p.lines.push(x); else out.push({ key, lines: [x] });
  }
  return out;
}
export const samePiece = (a: Line[], b: Line[]) => a.length === b.length && a[0] === b[0] && a[a.length - 1] === b[b.length - 1];

/** A line cut where the text that was searched stands: every second part is a hit. */
export function hits(text: string, find: string): string[] {
  if (!find) return [text];
  const low = text.toLowerCase(), f = find.toLowerCase();
  if (low.length !== text.length) return [text]; // letters that change their length: no marks rather than wrong ones
  const out: string[] = [];
  let from = 0;
  for (let i = low.indexOf(f); i >= 0; i = low.indexOf(f, from)) { out.push(text.slice(from, i), text.slice(i, i + f.length)); from = i + f.length; }
  return [...out, text.slice(from)];
}

/** "cm-api-7f6b5c9d48-x2x4z" of the part cm-api: "x2x4z". */
export const shortPod = (pod: string) => pod.slice(pod.lastIndexOf("-") + 1);
export const asText = (lines: Line[], several: boolean) => lines.map((x) => `${x.at} ${several ? `${x.pod} ` : ""}${x.text}`).join("\n");

/** Server-sent events in what was read so far, and the rest that is not whole yet. */
export function sse(buffer: string): { events: { event: string; data: string }[]; rest: string } {
  const blocks = buffer.replace(/\r\n/g, "\n").split("\n\n"), rest = blocks.pop() ?? "";
  const events = blocks.map((b) => {
    const at = (k: string) => b.split("\n").filter((l) => l.startsWith(k + ":")).map((l) => l.slice(k.length + 1).replace(/^ /, "")).join("\n");
    return { event: at("event") || "message", data: at("data") };
  }).filter((e) => e.data);
  return { events, rest };
}

export type Ask = { lines?: number; since?: string; after?: string; previous?: boolean; search?: string; container?: string };
export function logPath(pod: string, q: Ask, follow = false): string {
  const v = new URLSearchParams();
  for (const [k, x] of Object.entries(q)) if (x) v.set(k, x === true ? "1" : String(x));
  return `/api/platform/runtime/pods/${encodeURIComponent(pod)}/log${follow ? "/follow" : ""}?${v}`;
}
