// What the reader of a dashboard chooses while looking: values of the filters
// the builder offers, a group the page is focused on, number or amount on a
// chart. It stands in the address, so a link shows the same page. The server
// has the same rules (dashreader.go) and checks what a file is asked for.
import { OTHERS, TOTAL, type Dash, type Measure, type Rule, type Widget } from "./model.ts";

/** A group of a chart that was pressed: the value is the group in words. */
export const GROUP = "group";
export type Side = "count" | "sum";
export type Reader = { where: Rule[]; as: Record<string, Side> };

export const firstChoices = (d: Pick<Dash, "filters">): Rule[] => (d.filters ?? []).flatMap((f) => f.first ?? []);
const same = (a: Rule[], b: Rule[]) => JSON.stringify(a.map((r) => [r.field, r.op, r.value])) === JSON.stringify(b.map((r) => [r.field, r.op, r.value]));

/** What the address says; without filters in it the page starts with its first values. */
export function readReader(search: string, d: Pick<Dash, "filters">): Reader {
  const q = new URLSearchParams(search), as: Reader["as"] = {};
  const where = q.getAll("w").flatMap((x) => {
    const [, field, op, value] = /^([^~]+)~([^~]+)~([^]*)$/.exec(x) ?? [];
    return field && ["in", "gte", "lte", "contains", GROUP].includes(op) && (op === GROUP || (d.filters ?? []).some((f) => f.field === field)) ? [{ field, op, value }] : [];
  });
  q.getAll("as").forEach((x) => { const m = /^(.+)\.(count|sum)$/.exec(x); if (m) as[m[1]] = m[2] as Side; });
  return { where: q.has("w") ? where : firstChoices(d), as };
}
/** Puts it into the parameters; "w=-" says that the reader took the first values away. */
export function writeReader(q: URLSearchParams, r: Reader, d: Pick<Dash, "filters">) {
  q.delete("w"); q.delete("as");
  if (!same(r.where, firstChoices(d))) {
    if (!r.where.length) q.append("w", "-");
    r.where.forEach((x) => q.append("w", `${x.field}~${x.op}~${x.value ?? ""}`));
  }
  Object.entries(r.as).forEach(([id, side]) => q.append("as", `${id}.${side}`));
  return q;
}
/** What the year of the header does to the period, against the dashboard and the year it was last looked at in: its
 *  days, the dashboard's own period again, or nothing. A period in the address holds until another year is chosen. */
export function yearTurn(was: { of: string; year: number } | undefined, now: { of: string; year: number }, linked: boolean): "year" | "own" | undefined {
  if (was?.of !== now.of) return now.year && !linked ? "year" : undefined;
  return was.year === now.year ? undefined : now.year ? "year" : "own";
}
/** The same for a file: always said, so an empty choice is one. */
export function forFile(q: URLSearchParams, r: Reader) {
  q.set("reader", "1");
  r.where.forEach((x) => q.append("w", `${x.field}~${x.op}~${x.value ?? ""}`));
  Object.entries(r.as).forEach(([id, side]) => q.append("as", `${id}.${side}`));
  return q;
}

/** The rules of one filter replaced; what is focused stays. */
export const setFilter = (where: Rule[], field: string, rules: Rule[]): Rule[] => [...where.filter((r) => r.field !== field || r.op === GROUP), ...rules.filter((r) => (r.value ?? "") !== "")];

/** The groups a pressed bar or cell stands for. */
export function focusRules(w: Widget, at: { row: string; col?: string; measure?: number }): Rule[] {
  if (w.type === "sla") return [{ field: "sla", op: GROUP, value: at.row }];
  const by = (at.measure !== undefined ? w.measures?.[at.measure]?.groupBy : undefined) || w.groupBy, special = (x?: string) => !x || x === OTHERS || x === TOTAL;
  const out: Rule[] = [];
  if (by && !special(at.row) && !by.startsWith("move.")) out.push({ field: by, op: GROUP, value: at.row });
  if (w.splitBy && !special(at.col) && !w.splitBy.startsWith("move.")) out.push({ field: w.splitBy, op: GROUP, value: at.col });
  return out;
}
export const focusOn = (where: Rule[], rules: Rule[]): Rule[] => [...where.filter((r) => !(r.op === GROUP && rules.some((x) => x.field === r.field))), ...rules];

/** Which of the two a panel shows as it was built. */
export const ownSide = (w: Widget): Side => ((w.measures ?? []).find((m) => !m.hide && m.agg !== "calc")?.agg === "sum" ? "sum" : "count");
/** The panel as its reader chose to see it: Switched in dashreader.go. */
export function switched(w: Widget, to?: Side): Widget {
  if (!w.switch || !to) return w;
  const ms: Measure[] = w.measures?.length ? w.measures : [{ label: "", agg: "count" }];
  return { ...w, measures: ms.map((m) => {
    if (m.agg === "calc" || (m.agg === to && (to === "count" || m.field === w.switch))) return m;
    const { field: _f, goal: _g, goalFrom: _o, format: _n, ...rest } = m; // eslint-disable-line @typescript-eslint/no-unused-vars
    return to === "count" ? { ...rest, agg: to } : { ...rest, agg: to, field: w.switch, format: ms.find((x) => x.field === w.switch && x.format)?.format };
  }) };
}
