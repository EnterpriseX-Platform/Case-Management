// A list of cases: what it is made of, how it stands in the address and which
// words belong to it. The server works the list out (caselist.go).
import { t } from "@lowcode/core/i18n";
import { tx, type Text } from "@lowcode/core/text";

export type Rule = { field: string; op: string; value?: string };
export type Mark = { when: Rule[]; color: string; /** one cell; empty: the row */ column?: string };
/** A saved list of cases, or one being put together. */
export type CaseView = {
  id?: string; /** the name menus hold, where that is another word */ key?: string; /** what addresses call it */ uid?: string; name: string; nameEn?: string; kind?: string; owner?: string; shared?: boolean; roles?: string[]; default?: boolean;
  /** all | mine | org | held */ scope?: string; /** only cases in whose group the reader has answered */ answered?: "me"; columns: ViewColumn[]; filters?: Rule[]; q?: string; groupBy?: string; sortBy?: string; sortDesc?: boolean;
  density?: string; highlight?: Mark[]; /** none named: every amount; "-": none */ totals?: string[]; /** "100" or another column */ bars?: Record<string, string>; size?: number;
  /** "" a table | "cards" */ look?: string; card?: Card; /** a button to the work the reader has to do in the case */ act?: { label: Text; /** it stands out */ main?: boolean };
  /** lists with the same word stand together as tabs; "-": on no tabs */ set?: string; /** what the menu of orders offers */ sorts?: Sort[];
  summary?: Summary; /** said when nothing is found */ empty?: Text;
  /** the list's own words for its columns */ labels?: Record<string, Text>; /** columns the reader narrows the list by with one choice; "summary": the group of the summary */ asks?: string[];
  /** the title of the page for all lists of a set */ heading?: Text; /** a line under the title: whose cases, how many, how much */ lead?: { figure?: Text };
  /** in the empty search box */ hint?: Text; /** the button that opens a new case */ new?: { label?: Text; off?: boolean };
};
/** A column, or one with others written small under it. */
export type ViewColumn = string | { key: string; under?: string[] };
export type Card = { tile?: string; tileLabel?: Text; /** shorter words for the values of the tile */ tileWords?: Record<string, Text>; title?: string; under?: string[]; /** or "summary": the group of the summary */ state?: string; figure?: string; /** without a value: the day it was opened */ date?: string };
export type Sort = { key: string; dir?: string; label?: Text };
export type Part = { label: Text; color?: string; where: Rule[]; /** what the part is a share of */ of?: Text };
export type Summary = { figure?: string; label?: Text; count?: Text; part?: Part; by?: string; groups?: Part[]; /** another list whose cases are counted */ of?: string };
export type SavedList = CaseView & { id: string; from: "app" | "shared" | "own"; mayEdit?: boolean };
export type Column = { key: string; label: string; type: string; total?: boolean; decimals?: number; unit?: string; under?: string[]; /** a text of many lines */ long?: boolean };
/** A group of the summary; without a label its key is "cancelled" or "other". */
export type GroupMark = { key?: string; label?: Text; color?: string };
export type BandPart = GroupMark & { count: number; sum: number };
export type Band = { figure?: Column; /** whose cases, in a list of one's own organisation */ org?: string; count: number; sum: number; part?: BandPart; groups?: BandPart[] };
export type Row = {
  id: string; number: string; title: string; status: string; type?: string; late?: boolean; group?: number; cells: unknown[]; color?: string;
  colors?: Record<string, string>; /** of a stage or a choice (lib/tones.ts) */ tones?: Record<string, string>; bars?: Record<string, number>; where?: string; text?: { text: string; hit?: boolean }[];
  /** what stands under a value or on a card */ parts?: Record<string, unknown>; tile?: Text; state?: GroupMark; /** on a card whose date is empty: when the case was opened */ day?: string; /** the work the reader may do */ act?: string;
};
export type Group = { label: unknown; count: number; sums?: Record<string, number> };
export type Answer = {
  view: CaseView; columns: Column[]; rows: Row[]; total: number; sums?: Record<string, number>; groups?: Group[]; groupType?: string; page: number; size: number; note?: string;
  /** what the parts of the rows are */ parts?: Column[]; card?: Card; band?: Band;
  /** what the reader may choose from */ asks?: Question[]; /** it holds cases of one type only */ oneType?: boolean;
};
export type Question = Column & { choices: { value: string; label: string; color?: string }[] };

export const keyOf = (c: ViewColumn) => (typeof c === "string" ? c : c.key);
export const underOf = (c: ViewColumn) => (typeof c === "string" ? [] : c.under ?? []);
/** The column with these under it; a plain word when there are none. */
export const withUnder = (key: string, under: string[]): ViewColumn => (under.length ? { key, under } : key);
/** The columns as a file has them: what stands under a value follows it. The server does the same (lay in listlook.go). */
export function fileColumns(a: Pick<Answer, "columns" | "parts">): Column[] {
  const have = new Set(a.columns.map((c) => c.key));
  return a.columns.flatMap((c) => [c, ...(c.under ?? []).flatMap((k) => { const p = a.parts?.find((x) => x.key === k); return !p || have.has(k) ? [] : (have.add(k), [p]); })]);
}
/** The lists that stand as tabs beside this one. Without a set: the usual ones, less those that have a place of their own. One alone needs no tab. */
export function tabsOf(all: CaseView[], now?: CaseView): CaseView[] {
  if (now?.set === "-") return [];
  const out = all.filter((l) => (now?.set ? l.set === now.set : !l.set));
  return out.length > 1 ? out : [];
}
/** An order as one word of a menu. */
export const sortWord = (key?: string, desc?: boolean) => (key ? `${key}:${desc ? "desc" : "asc"}` : "");
/** Parts of a hundred, for a ring and its lines. */
export const share = (n: number, of: number) => (of > 0 ? (n / of) * 100 : 0);
/** The name of a group of the summary. */
export const markName = (m?: GroupMark) => (!m ? "" : tx(m.label) || (m.key === "cancelled" ? t("Cancelled") : m.key === "other" ? t("Other") : m.key ?? ""));
/** The ring of a summary: every group from where the one before ends. */
export function arcs(gs: BandPart[], of: number): string {
  let at = 0;
  return gs.map((g) => { const from = at; at += share(g.count, of); return `var(--fl-${/^[1-8]$/.test(g.color ?? "") ? g.color : 8}-mark) ${from.toFixed(2)}% ${at.toFixed(2)}%`; }).join(", ");
}

/** Whether the summary has groups a case can be in. */
export const hasGroups = (s?: Summary) => !!s && (!!s.by || !!s.groups?.length);
/** The conditions and colours of a list, each rule as to() has it or left out; a colour goes with its last rule. */
function withRules(v: CaseView, to: (r: Rule) => Rule | undefined): Pick<CaseView, "filters" | "highlight"> {
  const all = (rs?: Rule[]) => (rs ?? []).flatMap((r) => to(r) ?? []), filters = all(v.filters);
  const marks = (v.highlight ?? []).flatMap((m) => { const when = all(m.when); return when.length || !m.when?.length ? [{ ...m, when }] : []; });
  return { filters: filters.length ? filters : undefined, highlight: marks.length ? marks : undefined };
}
/** Every group a rule names as to() has it; a rule that named groups and names none any more is left out. */
const withPlaces = (v: CaseView, to: (group: string) => string | undefined) => withRules(v, (r) => {
  if (r.field !== "summary" || !r.value) return r;
  const value = r.value.split(",").flatMap((x) => to(x.trim()) ?? []).join(",");
  return value ? { ...r, value } : undefined;
});
/** The list without the groups of its summary: nothing in it may ask for them any more. */
export function withoutGroups(v: CaseView): Partial<CaseView> {
  const cut = (xs?: string[]) => { const n = (xs ?? []).filter((k) => k !== "summary"); return n.length ? n : undefined; }, no = (k?: string) => (k === "summary" ? undefined : k);
  const columns = v.columns.filter((c) => keyOf(c) !== "summary").map((c) => withUnder(keyOf(c), cut(underOf(c)) ?? []));
  return { ...withRules({ ...v, highlight: v.highlight?.filter((m) => m.column !== "summary") }, (r) => (r.field === "summary" ? undefined : r)), columns: columns.length ? columns : ["title"], asks: cut(v.asks), sortBy: no(v.sortBy), groupBy: no(v.groupBy),
    sorts: v.sorts?.filter((x) => x.key !== "summary"), ...(v.labels?.summary ? { labels: Object.fromEntries(Object.entries(v.labels).filter(([k]) => k !== "summary")) } : {}),
    ...(v.card ? { card: { ...v.card, title: no(v.card.title), under: cut(v.card.under), state: v.card.state === "summary" ? "stage" : v.card.state, ...(v.card.tile === "summary" ? { tile: undefined, tileLabel: undefined, tileWords: undefined } : {}) } } : {}) };
}
/** The list with another summary: what speaks of groups that are gone goes with them. */
export function withSummary(v: CaseView, n?: Summary): Partial<CaseView> {
  const was = v.summary;
  return { summary: n, ...(!n ? { lead: undefined } : {}), ...(!hasGroups(was) ? {} : !hasGroups(n) ? withoutGroups(v) : was!.by !== n!.by ? withPlaces(v, (x) => (x === "cancelled" ? x : undefined)) : {}) };
}
/** The list without one group of its summary: the rules name groups by their place, so those after it move up. */
export function withoutGroup(v: CaseView, i: number): Partial<CaseView> {
  const n = { ...v.summary, groups: (v.summary?.groups ?? []).filter((_, j) => j !== i) };
  if (!hasGroups(n)) return withSummary(v, n);
  return { summary: n, ...withPlaces(v, (x) => (!/^\d+$/.test(x) || Number(x) <= i ? x : Number(x) === i + 1 ? undefined : String(Number(x) - 1))) };
}
/** The line under the title of a list: whose cases, how many and how much. */
export function leadLine(v: CaseView, b: Band | undefined, sum: (n: number) => string, all: string): string {
  if (!v.lead || !b) return "";
  const s = v.summary, unit = b.figure?.unit ? ` ${b.figure.unit}` : "";
  return [b.org ?? (!v.scope || v.scope === "all" ? all : ""), `${b.count.toLocaleString()} ${tx(s?.count) || t("cases")}`, b.figure && `${tx(v.lead.figure) || tx(s?.label) || t("Total")} ${sum(b.sum)}${unit}`].filter(Boolean).join(" · ");
}

/** The columns every case has, with their names. */
export const COLUMNS: { key: string; label: string; type: string }[] = [
  { key: "title", label: "Case", type: "text" }, { key: "number", label: "Case no.", type: "text" }, { key: "caseType", label: "Case type", type: "text" },
  { key: "stage", label: "Stage", type: "text" }, { key: "step", label: "Now at", type: "text" }, { key: "assignee", label: "With", type: "text" },
  { key: "status", label: "Status", type: "status" }, { key: "progress", label: "Progress", type: "progress" }, { key: "dueAt", label: "Due", type: "time" },
  { key: "late", label: "Overdue", type: "bool" }, { key: "ageDays", label: "Days open", type: "number" }, { key: "cycleDays", label: "Days to close", type: "number" },
  { key: "createdAt", label: "Opened", type: "time" }, { key: "updatedAt", label: "Last updated", type: "time" }, { key: "createdBy", label: "Opened by", type: "text" },
  { key: "organisation", label: "Organisation", type: "text" }, { key: "fiscalYear", label: "Fiscal year", type: "year" }, { key: "summary", label: "Overall state", type: "text" },
  { key: "myPoints", label: "My points", type: "number" },
];
export const isOwnColumn = (key: string) => COLUMNS.some((c) => c.key === key);
export const DEFAULT_COLUMNS = ["title", "step", "assignee", "dueAt", "updatedAt"];

/** The lists that are always there. */
export const ALL: CaseView = { id: "all", name: "All cases", columns: DEFAULT_COLUMNS };
export const MINE: CaseView = { id: "mine", name: "Opened by me", scope: "mine", columns: DEFAULT_COLUMNS };

/** What the reader asks on top of a list. It stands in the address, so that a link shows the same. */
export type Ask = { list?: string; q: string; rules: Rule[]; sort?: string; desc?: boolean; page: number };

const OPS = new Set(["eq", "ne", "in", "contains", "gt", "gte", "lt", "lte", "empty", "filled"]);

/** A condition as one word of the address: field~op~value. */
export const ruleWord = (r: Rule) => [r.field, r.op, r.value ?? ""].join("~").replace(/~$/, "");
export function ruleOf(word: string): Rule | undefined {
  const [field, op, ...v] = word.split("~");
  if (!field || !OPS.has(op)) return undefined;
  const value = v.join("~");
  return value || op === "empty" || op === "filled" ? { field, op, ...(value ? { value } : {}) } : undefined;
}

export function readAsk(search: string): Ask {
  const p = new URLSearchParams(search);
  const sort = p.get("sort") ?? "";
  const rules = p.getAll("f").map(ruleOf).filter((r): r is Rule => !!r);
  // addresses of the list and the search as they were before
  for (const [old, field, op] of [["process", "processKey", "eq"], ["caseType", "processKey", "eq"], ["status", "status", "in"], ["stage", "stage", "eq"], ["fiscalYear", "fiscalYear", "in"], ["from", "updatedAt", "gte"], ["to", "updatedAt", "lte"]]) {
    const v = p.get(old);
    if (v) rules.push({ field, op, value: v });
  }
  return { list: p.get("list") || undefined, q: p.get("q") ?? "", rules, sort: sort.replace(/^-/, "") || undefined, desc: sort.startsWith("-"), page: Math.max(1, Number(p.get("page")) || 1) };
}

export function writeAsk(a: Ask): string {
  const p = new URLSearchParams();
  if (a.list) p.set("list", a.list);
  if (a.q.trim()) p.set("q", a.q.trim());
  a.rules.forEach((r) => p.append("f", ruleWord(r)));
  if (a.sort) p.set("sort", (a.desc ? "-" : "") + a.sort);
  if (a.page > 1) p.set("page", String(a.page));
  return p.toString();
}

/** The one value of a condition the quick filters set; undefined when it is another kind of condition. */
export const quick = (rules: Rule[], field: string, op: string) => rules.find((r) => r.field === field && r.op === op)?.value;
/** The same conditions with that one set, or taken out. */
export function withQuick(rules: Rule[], field: string, op: string, value?: string): Rule[] {
  const rest = rules.filter((r) => !(r.field === field && r.op === op));
  return value ? [...rest, { field, op, value }] : rest;
}

/** A click on a heading: this column, then the other way round, then as the list has it. */
export function nextSort(a: { sort?: string; desc?: boolean }, key: string): { sort?: string; desc?: boolean } {
  if (a.sort !== key) return { sort: key, desc: false };
  return a.desc ? { sort: undefined, desc: false } : { sort: key, desc: true };
}

/** "26–50" of a page. */
export const span = (a: { page: number; size: number; total: number }) => ({ from: a.total ? (a.page - 1) * a.size + 1 : 0, to: Math.min(a.page * a.size, a.total), last: Math.max(1, Math.ceil(a.total / a.size)) });

/** The page numbers to show: the first, the last and those beside this one; 0 stands for a gap. */
export function pagesNear(page: number, last: number): number[] {
  const show = [...new Set([1, page - 1, page, page + 1, last])].filter((p) => p >= 1 && p <= last).sort((a, b) => a - b);
  return show.flatMap((p, i) => (i && p - show[i - 1] === 2 ? [p - 1, p] : i && p - show[i - 1] > 2 ? [0, p] : [p]));
}

/** The list as it is on the screen, to be saved: with the conditions, words and order of the reader. */
export function asList(base: CaseView, a: Ask): CaseView {
  const { id: _i, key: _k, owner: _o, ...v } = base;
  return {
    ...v, kind: "cases", q: [base.q, a.q.trim()].filter(Boolean).join(" ") || undefined, filters: [...(base.filters ?? []), ...a.rules],
    ...(a.sort ? { sortBy: a.sort, sortDesc: !!a.desc } : {}),
  };
}

/** The first and last day of a year an app works by, as days. A budget year starts on 1 October of the year before. */
export function yearDays(by: string, year: number): { from: string; to: string } {
  return by === "fiscalYear" ? { from: `${year - 1}-10-01`, to: `${year}-09-30` } : { from: `${year}-01-01`, to: `${year}-12-31` };
}

/** Days until a day: 0 today, negative when it is over. */
export function daysLeft(day: string, today: string): number {
  return Math.round((Date.parse(day + "T00:00:00Z") - Date.parse(today + "T00:00:00Z")) / 86400000);
}
/** Whether a block is shown on a day. */
export const inTime = (b: { from?: string; until?: string }, today: string) => (!b.from || b.from <= today) && (!b.until || today <= b.until);
