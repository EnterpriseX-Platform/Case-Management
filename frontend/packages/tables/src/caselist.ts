// A list of cases: what it is made of, how it stands in the address and which
// words belong to it. The server works the list out (caselist.go).
export type Rule = { field: string; op: string; value?: string };
export type Mark = { when: Rule[]; color: string; /** one cell; empty: the row */ column?: string };
/** A saved list of cases, or one being put together. */
export type CaseView = {
  id?: string; name: string; nameEn?: string; kind?: string; owner?: string; shared?: boolean; roles?: string[]; default?: boolean;
  /** all | mine | org | held */ scope?: string; columns: string[]; filters?: Rule[]; q?: string; groupBy?: string; sortBy?: string; sortDesc?: boolean;
  density?: string; highlight?: Mark[]; /** none named: every amount; "-": none */ totals?: string[]; /** "100" or another column */ bars?: Record<string, string>; size?: number;
};
export type SavedList = CaseView & { id: string; from: "app" | "shared" | "own"; mayEdit?: boolean };
export type Column = { key: string; label: string; type: string; total?: boolean };
export type Row = {
  id: string; number: string; title: string; status: string; type?: string; late?: boolean; group?: number; cells: unknown[]; color?: string;
  colors?: Record<string, string>; /** of a stage or a choice (lib/tones.ts) */ tones?: Record<string, string>; bars?: Record<string, number>; where?: string; text?: { text: string; hit?: boolean }[];
};
export type Group = { label: unknown; count: number; sums?: Record<string, number> };
export type Answer = {
  view: CaseView; columns: Column[]; rows: Row[]; total: number; sums?: Record<string, number>; groups?: Group[]; groupType?: string; page: number; size: number; note?: string;
};

/** The columns every case has, with their names. */
export const COLUMNS: { key: string; label: string; type: string }[] = [
  { key: "title", label: "Case", type: "text" }, { key: "number", label: "Case no.", type: "text" }, { key: "caseType", label: "Case type", type: "text" },
  { key: "stage", label: "Stage", type: "text" }, { key: "step", label: "Now at", type: "text" }, { key: "assignee", label: "With", type: "text" },
  { key: "status", label: "Status", type: "status" }, { key: "progress", label: "Progress", type: "progress" }, { key: "dueAt", label: "Due", type: "time" },
  { key: "late", label: "Overdue", type: "bool" }, { key: "ageDays", label: "Days open", type: "number" }, { key: "cycleDays", label: "Days to close", type: "number" },
  { key: "createdAt", label: "Opened", type: "time" }, { key: "updatedAt", label: "Last updated", type: "time" }, { key: "createdBy", label: "Opened by", type: "text" },
  { key: "organisation", label: "Organisation", type: "text" }, { key: "fiscalYear", label: "Fiscal year", type: "year" },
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
  const { id: _i, owner: _o, ...v } = base;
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
