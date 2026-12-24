// Dashboard types shared by the list and the builder.
import type { Rule } from "@lowcode/ui/RuleList";
import { arrange } from "./arrange.ts";
export type { Rule };
export type Measure = {
  id?: string; label: string; /** where people read English, like the others that end in En */ labelEn?: string; agg: string; field?: string; where?: Rule[]; process?: string; goal?: number;
  /** calc: worked out from the measures with the ids a and b */ op?: string; a?: string; b?: string;
  /** the measure that is the target */ goalFrom?: string; hide?: boolean;
  /** where it differs from the panel */ groupBy?: string; dateField?: string; format?: NumberFormat;
  /** the colour it is drawn in: "1".."8" of the stages, or their word */ tone?: string;
};
/** How a figure is written, on screen, in print and in Excel. */
export type NumberFormat = { scale?: string; unit?: string; unitEn?: string; decimals?: number; limits?: { from: number; color: string }[]; words?: { value: number; text: string }[] };
/** A field the reader may filter the whole page by. */
export type ReaderFilter = { field: string; label?: string; many?: boolean; first?: Rule[] };
export type Widget = {
  id?: string; type: string; title: string; titleEn?: string; w: number; source?: string; measures?: Measure[]; groupBy?: string; splitBy?: string;
  where?: Rule[]; chart?: string; limit?: number; text?: string; textEn?: string; compare?: boolean; compareTo?: string; process?: string; columns?: string[];
  pos?: Pos; queries?: { ref: string; expr: string; legend?: string; hide?: boolean; source?: string }[]; viz?: string; options?: Record<string, any>;
  transform?: Record<string, any>[]; links?: { title: string; url: string }[]; repeat?: string; row?: boolean; collapsed?: boolean;
  dateField?: string; sort?: string; help?: string;
  /** what is counted instead of cases: the rows of a table ("data.<table>") or the moves from stage to stage */ rows?: string;
  /** the reader may switch between the number and the sum of this field */ switch?: string;
  total?: boolean; totalCol?: boolean; share?: boolean; change?: boolean; others?: boolean;
};
export const MOVES = "#moves", OTHERS = "__others", TOTAL = "__total";
export type Pos = { x: number; y: number; w: number; h: number };
export type DashVar = { name: string; label?: string; type: string; query?: string; options?: string[]; multi?: boolean; includeAll?: boolean; default?: string[]; hidden?: boolean };
export type Annotation = { name: string; query: string; color?: string; text?: string; hidden?: boolean };
export type Dash = {
  /** for addresses */ id?: string; /** the name menus and pages hold for it */ key?: string; name: string; nameEn?: string; owner?: string; roles?: string[]; days?: number; process?: string; where?: Rule[]; widgets: Widget[]; refresh?: number; updatedAt?: string;
  from?: string; to?: string; variables?: DashVar[]; annotations?: Annotation[]; folder?: string; report?: Report; filters?: ReaderFilter[];
  rev?: number; official?: boolean; draft?: DashDraft;
};
/** A change of an official dashboard that people do not see yet. */
export type DashDraft = { content: Dash; status: "draft" | "sent" | "returned"; by: string; at: string; note?: string; reason?: string };
export type Report = { enabled: boolean; every: string; at?: string; weekday?: number; day?: number; emails: string[]; subject?: string; formats?: string[]; lastSent?: string };
export type Result = { /** what the groups are of, in words */ by?: string; columns: string[]; rows: (string | number | null)[][]; note?: string; total?: number; cols?: Col[] | null; skipped?: { field: string; type: string }[] | null;
  /** the total row */ foot?: (string | number | null)[] | null; /** groups that are not listed */ more?: number; /** the field of each column of a list */ fields?: string[] | null; /** those of them that hold amounts */ money?: string[] | null; /** how many decimals they were given */ decimals?: Record<string, number> | null };
/** What a column after the first holds (key figures: a row). */
export type Col = { measure: number; kind?: "" | "prev" | "goal" | "diff" | "change" | "share" | "total"; format?: string; goal?: number | null; /** it holds amounts */ money?: boolean };

export const WIDGET_TYPES = [
  { value: "chart", label: "Chart" }, { value: "figures", label: "Key figures table" }, { value: "pivot", label: "Pivot (rows × columns)" },
  { value: "cases", label: "Table of cases" }, { value: "work", label: "Table of open work" }, { value: "sla", label: "SLA bar" }, { value: "text", label: "Text" },
];
const LONG = ["longtext", "richtext", "textarea"];
export const isLong = (type: string) => LONG.includes(type);
/** The fields a way of counting can be of: what is counted once can be any field (an organisation, a person, a choice), the others are of numbers. */
export const fieldsOf = <F extends { type: string }>(agg: string, all: F[]) => all.filter((f) => (agg === "distinct" ? !isLong(f.type) : f.type === "number"));
/** The field to begin with: the one there is when it still fits, else the first figure of the case. */
export const fieldFor = (agg: string, field: string | undefined, of: { value: string }[]): string | undefined => (agg === "count" ? undefined
  : of.some((f) => f.value === field) ? field : (agg === "distinct" ? undefined : of.find((f) => f.value.startsWith("data."))?.value) ?? of[0]?.value);

export const AGGS = [
  { value: "count", label: "Count" }, { value: "sum", label: "Sum" }, { value: "avg", label: "Average" }, { value: "median", label: "Median" },
  { value: "p90", label: "90th percentile" }, { value: "min", label: "Minimum" }, { value: "max", label: "Maximum" },
  { value: "distinct", label: "Different values" },
];

export const STATUS = [{ value: "running", label: "In progress" }, { value: "completed", label: "Completed" }, { value: "cancelled", label: "Cancelled" }, { value: "failed", label: "Stopped by an error" }];
export const OPS = [{ value: "percent", label: "as % of" }, { value: "minus", label: "minus" }, { value: "plus", label: "plus" }, { value: "divide", label: "divided by" }];

/** The dates a period can apply to besides those of the case data. */
export const DATES = [
  { value: "created", label: "Day it was opened" }, { value: "closed", label: "Day it was closed" },
  { value: "open", label: "Still open at the end of the period" }, { value: "any", label: "No period: all cases" },
];

export const UNITS = [{ value: "day", label: "Day" }, { value: "week", label: "Week" }, { value: "month", label: "Month" }, { value: "quarter", label: "Quarter (of the budget year)" }, { value: "fiscalYear", label: "Budget year" }];
const isUnit = (u: string) => UNITS.some((x) => x.value === u);

/** A group on a timeline as its date and unit: created.month, data.paidOn|quarter. */
export function timeOf(group?: string): { date: string; unit: string } | undefined {
  const m = /^(created|closed)\.(\w+)$/.exec(group ?? "") ?? /^(data\..+)\|(\w+)$/.exec(group ?? "");
  return m && isUnit(m[2]) ? { date: m[1], unit: m[2] } : undefined;
}
export const timeGroup = (date: string, unit: string) => date + (date.startsWith("data.") ? "|" : ".") + unit;

/**
 * The date the period applies to where nobody chose one, as the server works
 * it out (periodDate in dashtime.go): a timeline its own date, closed cases
 * the day they were closed, running ones whether they are open.
 */
export function periodDate(w: Widget, m?: Measure): string {
  const set = m?.dateField || w.dateField;
  if (set) return set;
  const time = timeOf(m?.groupBy || w.groupBy);
  if (time) return time.date;
  for (const r of [...(m?.where ?? []), ...(w.where ?? [])]) {
    if (r.field !== "status" || (r.op !== "eq" && r.op !== "in")) continue;
    const vs = (r.value ?? "").split(",").map((v) => v.trim()).filter(Boolean);
    if (vs.length && vs.every((v) => v === "running")) return "open";
    if (vs.length && vs.every((v) => v === "completed" || v === "cancelled")) return "closed";
  }
  return m?.field === "cycleDays" ? "closed" : m?.field === "ageDays" ? "open" : "created";
}

/** Every measure with an id, so others can be worked out from it. */
export function named(ms: Measure[]): Measure[] {
  const used = new Set(ms.map((m) => m.id));
  let n = 0;
  return ms.map((m) => {
    if (m.id) return m;
    do n++; while (used.has("m" + n));
    return { ...m, id: "m" + n };
  });
}
/** The measures without one; what was worked out from it waits for another choice. */
export const without = (ms: Measure[], i: number): Measure[] => {
  const gone = ms[i].id;
  return ms.filter((_, j) => j !== i).map((m) => (gone && [m.a, m.b, m.goalFrom].includes(gone)
    ? { ...m, a: m.a === gone ? undefined : m.a, b: m.b === gone ? undefined : m.b, goalFrom: m.goalFrom === gone ? undefined : m.goalFrom } : m));
};
/** The measures a target or a calculation may take without going in a circle. */
export function usable(ms: Measure[], i: number): Measure[] {
  const needs = (m: Measure | undefined, seen: Set<string>): boolean => {
    if (!m?.id || seen.has(m.id)) return false;
    seen.add(m.id);
    return m.id === ms[i].id || (m.agg === "calc" && [m.a, m.b].some((k) => needs(ms.find((x) => x.id === k), seen)));
  };
  return ms.filter((m, j) => j !== i && !needs(m, new Set()));
}
/** Whether a measure counts money, as the server says of a result (dashmoney.go): what is added up from amounts, or an amount divided by a number. */
export function countsMoney(ms: Measure[], m: Measure | undefined, amount: (field: string) => boolean, deep = 0): boolean {
  if (!m || m.agg === "count" || m.agg === "distinct" || deep > ms.length) return false;
  if (m.agg !== "calc") return !!m.field && amount(m.field);
  const [a, b] = [m.a, m.b].map((id) => countsMoney(ms, id ? ms.find((x) => x.id === id) : undefined, amount, deep + 1));
  return m.op === "plus" || m.op === "minus" ? a || b : m.op === "divide" && a && !b;
}
/** Whether another measure needs this one, so it may be hidden. */
export const isUsed = (ms: Measure[], m: Measure) => !!m.id && ms.some((x) => x !== m && ((x.agg === "calc" && (x.a === m.id || x.b === m.id)) || x.goalFrom === m.id));

/** A panel about a case type counts only that one: what its measures said about case types goes. */
export const limitTo = (w: Widget, process?: string): Partial<Widget> => ({
  process, ...(process && w.measures?.some((m) => m.process || m.groupBy) ? { measures: w.measures.map((m) => ({ ...m, process: undefined, groupBy: undefined })) } : {}),
});
/**
 * Another group for the whole panel. A case type that has a field of its own
 * for it keeps that only while it still means the same: another length of time.
 */
export function regroup(w: Widget, groupBy?: string): Partial<Widget> {
  const was = timeOf(w.groupBy), now = timeOf(groupBy);
  if (!w.measures?.some((m) => m.groupBy)) return { groupBy };
  return { groupBy, measures: w.measures.map((m) => {
    const own = was && now && was.date === now.date ? timeOf(m.groupBy) : undefined;
    return { ...m, groupBy: own ? timeGroup(own.date, now!.unit) : undefined };
  }) };
}

/** The first panels of a new dashboard, about the chosen case types. */
export function starterDashboard(name: string, types: { key: string; name: string }[], t: (s: string) => string): Dash {
  const closed: Rule[] = [{ field: "status", op: "eq", value: "completed" }], open: Rule[] = [{ field: "status", op: "eq", value: "running" }];
  const count = (label: string, process?: string, where?: Rule[]): Measure => ({ label, agg: "count", ...(process ? { process } : {}), ...(where ? { where } : {}) });
  const about = types.length ? types : [undefined], several = types.length > 1;
  const one = types.length === 1 ? { process: types[0].key } : {};
  const label = (x: string, p?: { name: string }) => (several ? `${p!.name}: ${t(x)}` : t(x));
  const of = (p?: { key: string }) => (several ? p!.key : undefined);
  return {
    name, days: 30, refresh: 300, ...one, widgets: arrange([
      { type: "figures", title: t("Key figures"), w: 12, compare: true, measures: about.flatMap((p) => [count(label("Opened", p), of(p)), count(label("Closed", p), of(p), closed), count(label("Open now", p), of(p), open)]) },
      { type: "chart", title: t("Opened per month"), w: 12, groupBy: "created.month", chart: "bars", measures: about.map((p) => count(several ? p!.name : t("Opened"), of(p))) },
      ...about.map((p): Widget => ({ type: "chart", title: `${t("Open cases by stage")}${several ? `: ${p!.name}` : ""}`, w: 6, groupBy: "stage", chart: "bars", where: open, ...(several ? { process: p!.key } : {}), measures: [count(t("Cases"))] })),
      { type: "work", title: t("Overdue work"), w: several ? 12 : 6, limit: 10, where: [{ field: "sla", op: "eq", value: "Overdue" }, ...(several ? [{ field: "processKey", op: "in", value: types.map((p) => p.key).join(",") }] : [])] },
    ]),
  };
}
