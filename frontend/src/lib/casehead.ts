// The top of the page of a case, its tabs, and what its blocks work out from
// the answers. Pure: the server decided already what the reader may see.
import type { DataFieldDef } from "@lowcode/core/types";
import type { Text } from "@lowcode/core/text";
import { t } from "./i18n.ts";

// ---- as the case type keeps it
export type HeadCard = { field?: string; from?: string; to?: string; span?: string[]; label?: Text; icon?: string; tone?: string };
export type CaseHead = {
  tags?: { field: string; /** {} stands for the value */ text?: Text }[]; facts?: string[]; cards?: HeadCard[]; strip?: { label: Text; stages: string[] }[];
  /** the work of the reader stands as buttons beside the title */ actions?: boolean; /** a report made of this one case */ print?: { report: string; label?: Text };
};
export type CaseTab = { key: string; label?: Text; roles?: string[]; stages?: string[] };
export const TABS: { value: string; label: string }[] = [
  { value: "page", label: "Overview" }, { value: "timeline", label: "History" }, { value: "data", label: "Data" }, { value: "files", label: "Files" }, { value: "talk", label: "Discussion" },
  { value: "scores", label: "Points given" }, { value: "related", label: "Related" }, { value: "copies", label: "Copies kept" }, { value: "flow", label: "Flow diagram" },
];
/** What stands on every case beside its data; the names a list uses, too. */
export const OWN: { value: string; label: string }[] = [
  { value: "number", label: "Case no." }, { value: "caseType", label: "Case type" }, { value: "organisation", label: "Organisation" }, { value: "fiscalYear", label: "Fiscal year" }, { value: "stage", label: "Stage" }, { value: "status", label: "Status" },
  { value: "step", label: "Now at" }, { value: "assignee", label: "With" }, { value: "dueAt", label: "Due" }, { value: "createdAt", label: "Opened" }, { value: "createdBy", label: "Opened by" }, { value: "updatedAt", label: "Last updated" }, { value: "ageDays", label: "Days open" },
];

const MORE = ["title", "late", "cycleDays", "progress"]; // the others the server knows
/** How a head names a field of the data: with "data." only where a column of every case has the same name. */
export const refOf = (key: string) => (MORE.includes(key) || OWN.some((x) => x.value === key) ? `data.${key}` : key);
/** The same field by one name, whichever way it was written. */
export const oneRef = (k = "") => (k.startsWith("data.") ? refOf(k.slice(5)) : k);

// ---- as the server tells it to one reader
/** data: a field of the case, whose name and value the page has anyway. */
export type HeadValue = { key: string; data?: boolean; label?: string; type?: string; value?: unknown; text?: Text };
export type HeadStep = { label: Text; state: "done" | "now" | "later" };
export type HeadView = {
  tags?: HeadValue[]; facts?: HeadValue[]; cards?: { label?: Text; icon?: string; tone?: string; kind: "field" | "days" | "span"; of: HeadValue[] }[];
  strip?: HeadStep[]; actions?: boolean; print?: { report: string; label?: Text };
};
export type TabView = { key: string; label?: Text; count?: number; of?: number };
/** The parts of a form; draft: what the reader wrote and did not send yet. */
export type CaseForm = { name: string; parts: CasePart[]; draft?: Record<string, unknown> };
export type CasePart = { key: string; title: string; fields: string[]; counts?: { field: string; label: string; count: number }[]; first?: string[]; missing?: string[]; done: boolean };

/** How much is on a tab, behind its name. Files and messages are counted when there are none, too. */
export const tabCount = (x: TabView) => (x.key === "scores" ? (x.of ? ` (${x.count ?? 0}/${x.of})` : "") : ["files", "talk"].includes(x.key) ? ` (${x.count ?? 0})` : "");

/** Where a case stands among the named steps: the one it is at, or the last one done. 0 when it is nowhere. */
export const stepNow = (s: HeadStep[]) => s.findIndex((x) => x.state === "now") + 1 || s.filter((x) => x.state === "done").length;

/** The stage whose name says how a case stands. One that is over is not called by a step of the way it happened to end at. */
export const toldBy = <S extends { kind: string; state: string }>(status: string, stages: S[]): S | undefined => {
  const now = stages.find((s) => s.state === "current");
  return now && (status === "running" || (status === "completed" && now.kind !== "primary")) ? now : undefined;
};

// ---- days
const day = (v: unknown) => { const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(String(v ?? "")); return m ? { y: +m[1], m: +m[2], d: +m[3] } : undefined; };

/** The time two days enclose, both of them counted: from 1 October until 30 September is one year. */
export function spanOf(from: unknown, to: unknown): { years: number; months: number; days: number } | undefined {
  const a = day(from), b = day(to);
  if (!a || !b) return undefined;
  const end = Date.UTC(b.y, b.m - 1, b.d + 1), last = new Date(end);
  if (end <= Date.UTC(a.y, a.m - 1, a.d)) return undefined;
  // so many months later, on the last day of a month that is shorter
  const later = (n: number) => Date.UTC(a.y, a.m - 1 + n, Math.min(a.d, new Date(Date.UTC(a.y, a.m + n, 0)).getUTCDate()));
  let months = (last.getUTCFullYear() - a.y) * 12 + last.getUTCMonth() + 1 - a.m;
  if (later(months) > end) months--;
  const days = Math.round((end - later(months)) / 86400000);
  return { years: Math.floor(months / 12), months: months % 12, days };
}
const some = (n: number, one: string) => `${n} ${t(n === 1 ? one : one + "s")}`;
/** "1 year 0 months"; the days only of what is shorter than a year. */
export function spanWords(from: unknown, to: unknown): string {
  const x = spanOf(from, to);
  if (!x) return "-";
  if (x.years) return `${some(x.years, "year")} ${some(x.months, "month")}`;
  return [x.months && some(x.months, "month"), x.days && some(x.days, "day")].filter(Boolean).join(" ");
}

// ---- blocks
type Vars = Record<string, unknown>;
type RowOf = Record<string, unknown>;
export const filled = (v: unknown) => v !== undefined && v !== null && v !== "" && !(Array.isArray(v) && !v.length);
export const rowsOf = (v: unknown): RowOf[] => (Array.isArray(v) ? v.filter((x): x is RowOf => !!x && typeof x === "object" && !("size" in x && "id" in x)) : []);
const num = (v: unknown) => { const n = typeof v === "number" ? v : typeof v === "string" && v.trim() ? Number(v.replace(/,/g, "")) : NaN; return Number.isFinite(n) ? n : undefined; };
const field = (fs: DataFieldDef[], k?: string) => fs.find((f) => f.key === k);

/** A part of a form in one line: what stands in its tables, else its first answers. value: an answer in words. */
export function partLine(p: CasePart, value: (key: string) => string): string {
  if (p.counts?.length) return p.counts.slice(0, 3).map((c) => `${c.label} ${c.count}`).join(" · ");
  return (p.first ?? []).map(value).filter((x) => x && x !== "-").join(" · ");
}

export type AmountPart = string | { field: string; label?: Text; /** how many rows of a table belong to it: those whose column is this value */ table?: string; column?: string; is?: string };
export type AmountOf = { field?: string; unit?: Text; rows?: Text; parts?: AmountPart[]; top?: { table?: string; label?: string; figure?: string; count?: number } };
export type Bar = { key: string; def: DataFieldDef; label?: Text; value: number; /** of the whole amount, in percent */ share: number; rows?: number };
/** One amount and what it is made of. What the reader does not see is not in the fields and so not here. */
export function amountOf(w: AmountOf, fs: DataFieldDef[], vars: Vars): { def?: DataFieldDef; value?: number; rows?: number; bars: Bar[]; top: { name: unknown; nameDef?: DataFieldDef; value: number; def?: DataFieldDef }[] } {
  const def = field(fs, w.field), bars: Bar[] = [];
  for (const p of w.parts ?? []) {
    const x = typeof p === "string" ? { field: p } as Exclude<AmountPart, string> : p, d = field(fs, x.field);
    if (!d) continue;
    const rows = x.table && field(fs, x.table) ? rowsOf(vars[x.table]).filter((r) => !x.column || String(r[x.column] ?? "") === (x.is ?? "")).length : undefined;
    bars.push({ key: x.field, def: d, label: x.label, value: num(vars[x.field]) ?? 0, share: 0, rows });
  }
  const value = def && num(vars[def.key]), whole = value && value > 0 ? value : bars.reduce((n, b) => n + Math.max(0, b.value), 0);
  for (const b of bars) b.share = whole > 0 ? Math.min(100, Math.max(0, Math.round((b.value / whole) * 100))) : 0;
  const tb = field(fs, w.top?.table), rows = tb ? rowsOf(vars[tb.key]) : undefined, cols = tb?.columns ?? [], fig = w.top?.figure;
  const top = rows && fig && field(cols, fig) ? rows.map((r) => ({ name: r[w.top!.label ?? ""], nameDef: field(cols, w.top!.label), value: num(r[fig]) ?? 0, def: field(cols, fig) })).filter((r) => r.value > 0).sort((a, b) => b.value - a.value).slice(0, w.top!.count ?? 5) : [];
  return { def, value, rows: rows?.length, bars, top };
}

export type SeriesOf = { table?: string; series?: { label?: Text; unit?: Text; tone?: string }[]; groups?: { label?: Text; of?: string[] }[] };
/** The figures of a small chart: for each group one of each series, with its height against the largest of the same unit. */
export function seriesOf(w: SeriesOf, fs: DataFieldDef[], vars: Vars): { label?: Text; of: { value?: number; share: number }[] }[] {
  const tb = field(fs, w.table), rows = tb ? rowsOf(vars[tb.key]) : [];
  const at = (k?: string) => {
    if (!w.table) return field(fs, k) ? num(vars[k!]) : undefined;
    const xs = field(tb?.columns ?? [], k) ? rows.map((r) => num(r[k!])).filter((x): x is number => x !== undefined) : [];
    return xs.length ? Math.round(xs.reduce((a, b) => a + b, 0) * 1e6) / 1e6 : undefined;
  };
  const vals = (w.groups ?? []).map((g) => (w.series ?? []).map((_, i) => at(g.of?.[i]))), unit = (i: number) => JSON.stringify(w.series![i].unit ?? "");
  const most = (w.series ?? []).map((_, i) => Math.max(0, ...vals.flatMap((v) => v.filter((_, j) => unit(j) === unit(i)).map((x) => x ?? 0))));
  return (w.groups ?? []).map((g, n) => ({ label: g.label, of: vals[n].map((value, i) => ({ value, share: most[i] > 0 ? Math.max(0, Math.round(((value ?? 0) / most[i]) * 100)) : 0 })) }));
}
