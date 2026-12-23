// Taking in a dashboard from a file: what it names differently there is
// matched with what is here, or the panels that need it are left out.
import type { Dash, Rule, Widget } from "./model.ts";

export type Missing = { kind: "process" | "field"; key: string; process?: string; panels: string[] };
export type Match = { processes: Record<string, string>; fields: Record<string, string> };
/** The choice to go without it. */
export const LEAVE = "__leave";

/** Reads a file somebody chose; undefined: it is not an exported dashboard. */
export function readFile(text: string): Dash | undefined {
  try {
    const d = JSON.parse(text);
    return d && typeof d === "object" && typeof d.name === "string" && Array.isArray(d.widgets) ? d : undefined;
  } catch { return undefined; }
}
/** The case types of the file that are the chosen one here. */
const before = (process: string | undefined, m: Match, d: Dash) => (process ? [...new Set([d.process, ...d.widgets.flatMap((w) => [w.process, ...(w.measures ?? []).map((x) => x.process)])])].filter((p): p is string => !!p && (m.processes[p] || p) === process) : [""]);

/** The answer to one thing that is missing. */
export function answer(m: Match, d: Dash, x: Missing, to: string): Match {
  if (x.kind === "process") return { ...m, processes: { ...m.processes, [x.key]: to } };
  return { ...m, fields: { ...m.fields, ...Object.fromEntries(before(x.process, m, d).map((p) => [`${p}|${x.key}`, to])) } };
}
export const answerOf = (m: Match, d: Dash, x: Missing) => (x.kind === "process" ? m.processes[x.key] : m.fields[`${before(x.process, m, d)[0]}|${x.key}`]);

/** What is left when some of it is given up: the match without it, and the file without what needs it. */
export function ready(d: Dash, m: Match): { dashboard: Dash; match: Match } {
  const gone = (o: Record<string, string>) => Object.keys(o).filter((k) => o[k] === LEAVE), keep = (o: Record<string, string>) => Object.fromEntries(Object.entries(o).filter(([, v]) => v && v !== LEAVE));
  const types = gone(m.processes), fields = gone(m.fields).map((k) => { const i = k.indexOf("|"); return { process: k.slice(0, i), field: k.slice(i + 1) }; });
  const names = (x: unknown, field: string): boolean => (typeof x === "string" ? x === field || x.startsWith(field + "|") : Array.isArray(x) ? x.some((y) => names(y, field)) : !!x && typeof x === "object" && Object.values(x).some((y) => names(y, field)));
  const needs = (w: Widget) => types.includes(w.process ?? "") || !!w.measures?.some((x) => types.includes(x.process ?? "")) || fields.some((f) => names([w.groupBy, w.splitBy, w.dateField, w.rows, w.switch, w.columns, w.where, w.measures], f.field) && (!f.process || (w.process ? [w.process] : [d.process, ...(w.measures ?? []).map((x) => x.process)]).includes(f.process)));
  const free = (rs?: Rule[]) => rs?.filter((r) => !fields.some((f) => names(r.field, f.field)));
  return { match: { processes: keep(m.processes), fields: keep(m.fields) }, dashboard: { ...d, process: types.includes(d.process ?? "") ? undefined : d.process, widgets: d.widgets.filter((w) => !needs(w)), where: free(d.where), filters: d.filters?.filter((x) => !fields.some((f) => names(x.field, f.field))) } };
}
