// Query language helpers shared by Explore, dashboard panels and alert
// rules: the query tree returned by the server, a serialiser back to text,
// time ranges ("now-7d"), variable substitution and value formatting.
import { fiscal, locale, t } from "@/lib/i18n";
import { api } from "./api";

export type Matcher = { name: string; op: string; value: string };
export type Stage = { kind: string; op?: string; name?: string; value?: string; names?: string[] };
export type LogQuery = { matchers: Matcher[]; stages: Stage[] | null };
export type Expr = {
  kind: "range" | "agg" | "binary" | "number"; fn?: string; param?: number; hasParam?: boolean; log?: LogQuery; range?: string;
  by?: string[]; without?: boolean; op?: string; bool?: boolean; l?: Expr; r?: Expr; inner?: Expr; value?: number;
};
export type Query = { log?: LogQuery; metric?: Expr };

export type Row = { at: string; labels: Record<string, string>; fields?: Record<string, string>; line: string };
export type Point = { t: number; v: number };
export type Series = { labels: Record<string, string>; points: Point[] };
export type LogResult = {
  kind: "logs" | "matrix"; rows?: Row[]; series?: Series[]; volume?: Series[]; scanned: number; matched: number;
  truncated?: boolean; stepMs: number; patterns?: { pattern: string; count: number; sample: string }[]; tookMs: number;
};
export type LabelInfo = { name: string; values: Record<string, number> };

export const RANGE_FNS = [
  { value: "count_over_time", label: "Count lines", unwrap: false }, { value: "rate", label: "Lines per second", unwrap: false },
  { value: "bytes_over_time", label: "Bytes", unwrap: false }, { value: "bytes_rate", label: "Bytes per second", unwrap: false },
  { value: "sum_over_time", label: "Sum of field", unwrap: true }, { value: "avg_over_time", label: "Average of field", unwrap: true },
  { value: "min_over_time", label: "Minimum of field", unwrap: true }, { value: "max_over_time", label: "Maximum of field", unwrap: true },
  { value: "quantile_over_time", label: "Percentile of field", unwrap: true }, { value: "stddev_over_time", label: "Std deviation of field", unwrap: true },
  { value: "first_over_time", label: "First value of field", unwrap: true }, { value: "last_over_time", label: "Last value of field", unwrap: true },
  { value: "absent_over_time", label: "Absent (no lines)", unwrap: false },
];
export const AGG_OPS = ["sum", "avg", "min", "max", "count", "stddev", "topk", "bottomk"];
export const MATCH_OPS = ["=", "!=", "=~", "!~"];
export const LINE_OPS = [{ value: "|=", label: "contains" }, { value: "!=", label: "does not contain" }, { value: "|~", label: "matches regex" }, { value: "!~", label: "does not match regex" }];
export const FIELD_OPS = ["=", "!=", "=~", "!~", ">", ">=", "<", "<="];
export const PARSERS = ["json", "logfmt", "pattern", "regexp", "unpack"];

const q = (s: string) => JSON.stringify(s);

/** Puts values into the {places} of a translated sentence. */
export const put = (s: string, v: Record<string, string | number>) => s.replace(/\{(\w+)\}/g, (all, k) => (k in v ? String(v[k]) : all));

export function logToString(lq: LogQuery): string {
  let s = "{" + lq.matchers.map((m) => `${m.name}${m.op}${q(m.value)}`).join(", ") + "}";
  for (const st of lq.stages ?? []) {
    switch (st.kind) {
      case "line":
        s += ` ${st.op} ${q(st.value ?? "")}` + (st.names ?? []).map((n) => ` or ${q(n)}`).join("");
        break;
      case "parser":
        if (st.name === "regexp" || st.name === "pattern") s += ` | ${st.name} ${q(st.value ?? "")}`;
        else s += ` | ${st.name}` + ((st.names ?? []).length ? " " + (st.names ?? []).map((n) => (n.includes("=") ? `${n.split("=")[0]}=${q(n.slice(n.indexOf("=") + 1))}` : n)).join(", ") : "");
        break;
      case "label": {
        const v = st.value ?? "";
        const bare = /^-?\d+(\.\d+)?([a-zA-Z]+)?$/.test(v) && /[<>]/.test(st.op ?? "");
        s += ` | ${st.name} ${st.op} ${bare ? v : q(v)}`;
        break;
      }
      case "line_format": s += ` | line_format ${q(st.value ?? "")}`; break;
      case "label_format": s += ` | label_format ` + (st.names ?? []).join(", "); break;
      case "drop": case "keep": s += ` | ${st.kind} ` + (st.names ?? []).join(", "); break;
      case "decolorize": s += " | decolorize"; break;
      case "unwrap": s += ` | unwrap ` + (st.op ? `${st.op}(${st.name})` : st.name); break;
    }
  }
  return s;
}

export function exprToString(e: Expr): string {
  switch (e.kind) {
    case "number": return String(e.value ?? 0);
    case "range": {
      const p = e.hasParam ? `${e.param}, ` : "";
      return `${e.fn}(${p}${logToString(e.log!)} [${e.range}])`;
    }
    case "agg": {
      const g = e.by?.length ? ` ${e.without ? "without" : "by"} (${e.by.join(", ")})` : "";
      const p = e.hasParam ? `${e.param}, ` : "";
      return `${e.fn}${g} (${p}${exprToString(e.inner!)})`;
    }
    case "binary": {
      const side = (x: Expr) => (x.kind === "binary" ? `(${exprToString(x)})` : exprToString(x));
      return `${side(e.l!)} ${e.op}${e.bool ? " bool" : ""} ${side(e.r!)}`;
    }
  }
}

export const queryToString = (x: Query) => (x.log ? logToString(x.log) : x.metric ? exprToString(x.metric) : "");

export const parseQuery = (query: string) => api.post<Query>("/api/logs/parse", { query });

// ---- time ranges

export type TimeRange = { from: string; to: string }; // "now-1h" | ISO
export const RELATIVE = [
  { from: "now-5m", label: "Last 5 minutes" }, { from: "now-15m", label: "Last 15 minutes" }, { from: "now-30m", label: "Last 30 minutes" },
  { from: "now-1h", label: "Last 1 hour" }, { from: "now-3h", label: "Last 3 hours" }, { from: "now-6h", label: "Last 6 hours" },
  { from: "now-12h", label: "Last 12 hours" }, { from: "now-24h", label: "Last 24 hours" }, { from: "now-2d", label: "Last 2 days" },
  { from: "now-7d", label: "Last 7 days" }, { from: "now-30d", label: "Last 30 days" }, { from: "now-90d", label: "Last 90 days" },
  { from: "now/d", label: "Today", to: "now" }, { from: "now-1d/d", label: "Yesterday", to: "now/d" },
  { from: "now/w", label: "This week", to: "now" }, { from: "now/M", label: "This month", to: "now" },
  { from: "now-1M/M", label: "Previous month", to: "now/M" }, { from: "now/y", label: "This year", to: "now" }, { from: "now/f", label: "This budget year", to: "now" }, { from: "now-1y/f", label: "Last budget year", to: "now/f" },
];
const UNIT: Record<string, number> = { s: 1e3, m: 6e4, h: 36e5, d: 864e5, w: 6048e5 };

/** Resolves "now", "now-7d", "now/d", "now-1M/M" or an ISO date. */
export function resolveTime(s: string, now = new Date()): Date {
  if (!s.startsWith("now")) {
    const d = new Date(s.includes("T") || s.length > 10 ? s.replace(" ", "T") : s);
    return isNaN(+d) ? now : d;
  }
  const m = /^now(?:([+-])(\d+)([smhdwMy]))?(?:\/([smhdwMyf]))?$/.exec(s);
  if (!m) return now;
  let d = new Date(now);
  if (m[2]) {
    const n = Number(m[2]) * (m[1] === "-" ? -1 : 1);
    if (m[3] === "M") d.setMonth(d.getMonth() + n);
    else if (m[3] === "y") d.setFullYear(d.getFullYear() + n);
    else d = new Date(+d + n * UNIT[m[3]]);
  }
  switch (m[4]) {
    case "d": d.setHours(0, 0, 0, 0); break;
    case "w": d.setHours(0, 0, 0, 0); d.setDate(d.getDate() - ((d.getDay() + 6) % 7)); break;
    case "M": d.setHours(0, 0, 0, 0); d.setDate(1); break;
    case "y": d.setHours(0, 0, 0, 0); d.setMonth(0, 1); break;
    case "h": d.setMinutes(0, 0, 0); break;
    case "f": { const y = d.getFullYear() - (d.getMonth() < 9 ? 1 : 0); d.setHours(0, 0, 0, 0); d.setFullYear(y, 9, 1); break; } // budget year: from 1 October
  }
  return d;
}

/** The budget year or the year a period is exactly, as days here; undefined for any other. */
export function yearOf(r: TimeRange): { by: "fiscalYear" | "calendarYear"; year: number } | undefined {
  if (r.from.startsWith("now") || r.to.startsWith("now")) return undefined;
  const a = resolveTime(r.from), b = resolveTime(r.to), next = new Date(+b + 1000);
  if (a.getDate() !== 1 || a.getHours() || a.getMinutes() || next.getDate() !== 1 || next.getHours() || next.getMinutes() || next.getFullYear() !== a.getFullYear() + 1 || next.getMonth() !== a.getMonth()) return undefined;
  return a.getMonth() === 9 ? { by: "fiscalYear", year: a.getFullYear() + 1 } : a.getMonth() === 0 ? { by: "calendarYear", year: a.getFullYear() } : undefined;
}
/** Whether it starts with a day and ends with one: then the hours say nothing. */
const wholeDays = (r: TimeRange) => { if (r.from.startsWith("now") || r.to.startsWith("now")) return false; const a = resolveTime(r.from), b = resolveTime(r.to); return !a.getHours() && !a.getMinutes() && b.getHours() === 23 && b.getMinutes() === 59; };

export function rangeLabel(r: TimeRange) {
  const rel = RELATIVE.find((x) => x.from === r.from && (x.to ?? "now") === r.to);
  if (rel) return t(rel.label);
  const n = r.to === "now" ? Number(/^now-(\d+)d$/.exec(r.from)?.[1]) : NaN;
  if (n) return t(n >= 360 ? "Last {n} years" : "Last {n} days").replace("{n}", String(n >= 360 ? Math.round(n / 365) || 1 : n));
  const y = yearOf(r);
  if (y) return `${t(y.by === "fiscalYear" ? "Fiscal year" : "Year")} ${fiscal(y.year)}`;
  if (wholeDays(r)) return [r.from, r.to].map((s) => resolveTime(s).toLocaleDateString(locale(), { dateStyle: "medium" })).join(" – ");
  const f = (s: string) => (s.startsWith("now") ? s : resolveTime(s).toLocaleString(locale(), { dateStyle: "medium", timeStyle: "short" }));
  return `${f(r.from)} → ${f(r.to)}`;
}

const SPAN: Record<string, string> = { s: "second", m: "minute", h: "hour", d: "day", w: "week" };
/** A time of the query language ("5m") in words; anything else as it is. */
export function durWords(s = "") {
  const m = /^(\d+)([smhdw])$/.exec(s);
  return m ? `${m[1]} ${t(m[1] === "1" ? SPAN[m[2]] : SPAN[m[2]] + "s")}` : s;
}
/** Milliseconds in words, in the largest unit that fits. */
export function stepWords(ms: number) {
  const u = ["d", "h", "m"].find((x) => ms >= UNIT[x] && ms % UNIT[x] === 0) ?? "s";
  return durWords(`${Math.round(ms / UNIT[u])}${u}`);
}

export const resolved = (r: TimeRange) => ({ from: resolveTime(r.from), to: resolveTime(r.to) });

export function fmtTime(t: number | string | Date, spanMs: number) {
  const d = new Date(t);
  if (spanMs <= 2 * 864e5) return d.toLocaleTimeString(locale(), { hour: "2-digit", minute: "2-digit" });
  if (spanMs <= 120 * 864e5) return d.toLocaleDateString(locale(), { day: "numeric", month: "short" });
  return d.toLocaleDateString(locale(), { month: "short", year: "2-digit" });
}

// ---- variables

export type VarValues = Record<string, string[]>;

/** Replaces $name / ${name} / [[name]]; several values become (a|b), "All" becomes ".*". */
/** Text for titles and legends: the word for all, or values joined with commas. */
export function interpolateText(s: string, vars: VarValues, every = t("All")): string {
  return s.replace(/\$\{(\w+)\}|\$(\w+)|\[\[(\w+)\]\]/g, (all, a, b, c) => {
    const v = vars[a ?? b ?? c];
    if (!v) return all;
    return v.includes("$__all") ? every : v.join(", ");
  });
}

export function interpolate(s: string, vars: VarValues, interval?: string): string {
  return s.replace(/\$\{(\w+)(?::(\w+))?\}|\$(\w+)|\[\[(\w+)\]\]/g, (all, a, fmt, b, c) => {
    const name = a ?? b ?? c;
    if (name.startsWith("__")) return all; // built-ins handled by the server
    if (name === "interval" && interval && !(name in vars)) return interval;
    const v = vars[name];
    if (!v) return all;
    if (v.length && v.every((x) => /^\w+(=|!=|=~|!~)".*"$/.test(x))) return v.join(", "); // ad hoc filters
    if (!v.length) return "";
    if (v.includes("$__all")) return ".*";
    if (fmt === "csv") return v.join(",");
    if (v.length === 1) return v[0].replace(/[\\"]/g, (x) => "\\" + x);
    return "(" + v.map((x) => x.replace(/[.*+?^${}()|[\]\\"]/g, "\\$&")).join("|") + ")";
  });
}

// ---- formatting

export const UNITS = [
  { value: "short", label: "Number" }, { value: "percent", label: "Percent (0-100)" }, { value: "percentunit", label: "Percent (0-1)" },
  { value: "ms", label: "Milliseconds" }, { value: "s", label: "Seconds" }, { value: "d", label: "Days" },
  { value: "bytes", label: "Bytes" }, { value: "reqps", label: "Per second" }, { value: "currency", label: "Currency" }, { value: "none", label: "Plain" },
];

export function fmtValue(v: number | null | undefined, unit = "short", decimals?: number): string {
  if (v == null || isNaN(v)) return "—";
  const d = (n: number, def = 2) => n.toLocaleString("en-US", { maximumFractionDigits: decimals ?? def, minimumFractionDigits: decimals ?? 0 });
  switch (unit) {
    case "percent": return d(v, 1) + "%";
    case "percentunit": return d(v * 100, 1) + "%";
    case "ms": return v >= 1000 ? d(v / 1000) + " " + t("s") : d(v, 0) + " ms";
    case "s": return v >= 3600 ? d(v / 3600, 1) + " " + t("h") : v >= 60 ? d(v / 60, 1) + " " + t("min") : d(v) + " " + t("s");
    case "d": return d(v, 1) + " " + t("d");
    case "bytes": { const u = ["B", "KB", "MB", "GB", "TB"]; let i = 0; while (Math.abs(v) >= 1024 && i < 4) { v /= 1024; i++; } return d(v, 1) + " " + u[i]; }
    case "reqps": return d(v, 3) + "/" + t("s");
    case "currency": return d(v, 2);
    case "none": return String(v);
  }
  const a = Math.abs(v);
  if (decimals == null && a >= 1e6) return d(v / 1e6, 1) + "M";
  if (decimals == null && a >= 1e4) return d(v / 1e3, 1) + "k";
  return d(v);
}

/** Series name from a legend template ("{{level}}") or its labels. */
export function seriesName(s: Series, legend?: string, ref?: string) {
  if (legend) { const n = legend.replace(/\{\{\s*(\w+)\s*\}\}/g, (_, k) => s.labels[k] ?? "").trim(); return n || "(none)"; }
  const ks = Object.keys(s.labels);
  if (!ks.length) return ref ?? "value";
  if (ks.length === 1) return s.labels[ks[0]];
  return "{" + ks.sort().map((k) => `${k}="${s.labels[k]}"`).join(", ") + "}";
}

/** Fills a link template: ${__value.raw}, ${__field.labels.x}, $var. */
export function fillLink(url: string, ctx: { value?: string | number; labels?: Record<string, string> }, vars: VarValues = {}) {
  return interpolate(url.replace(/\$\{__value\.raw\}/g, encodeURIComponent(String(ctx.value ?? "")))
    .replace(/\$\{__field\.labels\.(\w+)\}/g, (_, k) => encodeURIComponent(ctx.labels?.[k] ?? "")), vars);
}

/** Parses a JSON line, or returns null. */
export function jsonLine(line: string): Record<string, unknown> | null {
  if (!line.startsWith("{")) return null;
  try { const v = JSON.parse(line); return v && typeof v === "object" && !Array.isArray(v) ? v : null; } catch { return null; }
}

export const SERIES_COLORS = ["var(--series-1)", "var(--series-2)", "var(--series-3)", "var(--series-4)", "var(--series-5)", "var(--series-6)", "var(--series-7)", "var(--series-8)"];
export const LEVEL_COLORS: Record<string, string> = { error: "var(--status-bad)", critical: "var(--status-bad)", warn: "var(--status-warn)", warning: "var(--status-warn)", info: "var(--series-2)", debug: "var(--status-none)" };
