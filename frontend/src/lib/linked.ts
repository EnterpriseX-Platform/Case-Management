// Linked tables of an app: tables and paths of systems outside, as
// backend/internal/store/linked.go keeps them.
import { latin, slugKey } from "@lowcode/core/keys";
import type { Text } from "@lowcode/core/text";
import type { Column, Outcome } from "@lowcode/data/types";
import { outcomeText, reasonText } from "@lowcode/data/words";

export type Need = { key: string; kind: "postgres" | "rest"; name: Text; about?: string };
export type Linked = {
  key: string; name: Text; need: string; /** "public.loans" | "/loans" */ object: string; columns: LinkedColumn[];
  /** columns that tell one row from all others */ id?: string[]; /** the column that names a row for people */ title?: string;
  rows: RowRule[]; ops: LinkedOp[]; /** who shaped it since the release in use; the server alone sets it */ hands?: string[];
};
export type LinkedType = "text" | "number" | "money" | "date" | "time" | "yesno" | "choice";
export type LinkedColumn = {
  key: string; /** the name over there, or the way into JSON */ at: string[]; label: Text; type: LinkedType; decimals?: number; unit?: string;
  options?: { value: string; label: Text }[]; personal?: boolean; /** roles of the app; none = everybody who may see the row */ see?: string[]; found: Found;
};
/** What the other side said when the table was linked. */
export type Found = {
  type: string; /** more digits than a number here holds */ exact?: boolean; /** a time that knows its zone */ zone?: boolean; /** characters */ max?: number;
  /** must be given when a row is added */ needed?: boolean; /** the other side fills it in */ filled?: boolean;
};
export type RowRule = { roles: string[]; all?: boolean; where?: RowTest[] };
export type RowTest = { column: string; op: "eq" | "ne" | "in" | "gt" | "gte" | "lt" | "lte" | "contains" | "empty" | "filled"; values?: string[]; /** instead of values: who asks, their unit, today */ from?: string };
export type LinkedOp = {
  key: string; does: "list" | "open" | "add" | "change" | "remove"; name: Text; /** none = nobody; "*" = whoever holds a role of the app */ roles: string[];
  columns?: string[]; inputs?: LinkedInput[]; /** always written */ set?: LinkedSet[]; where?: RowTest[];
  find?: string[]; filter?: string[]; sort?: string[]; first?: { column: string; desc?: boolean }; rest?: RestCall;
};
export type LinkedInput = { column: string; needed?: boolean; help: Text; min?: string; max?: string };
export type LinkedSet = { column: string; value?: string; from?: string };
export type RestCall = {
  method: "GET" | "POST" | "PUT" | "PATCH" | "DELETE"; path: string; params?: RestParam[]; rows?: string[]; one?: string[]; total?: string[];
  paging?: "" | "page" | "offset"; firstPage?: number; into?: string[]; whole?: boolean; etag?: boolean; once?: string; good?: number[];
  yes?: { at: string[]; is: string[] }; why?: { list: string[]; name?: string[] };
};
export type RestParam = { name: string; take: "page" | "size" | "offset" | "q" | "sort" | "direction" | "is" | "from" | "to" | "fixed"; column?: string; many?: boolean; value?: string };

/** Numbers are always text: one in a browser loses digits. */
export type Cell = string | boolean | null;

/** What the blocks records, record and action are set to; operations as "<table>.<operation>". */
export type LinkedBlock = {
  /** records: a list; record: the open; action: a remove, or a change without inputs */ op?: string;
  columns?: string[]; size?: 10 | 20 | 50; filters?: string[];
  open?: { page: string }; add?: string; addPage?: string; save?: string; remove?: string;
  acts?: { op: string; label?: Text; tone?: string; ask?: Text }[];
  label?: Text; ask?: Text; after?: { go: "stay" | "back" | "page"; page?: string };
};

// ---- systems outside, for administrators: /api/sources

export type Place = {
  kind: "postgres" | "rest"; host?: string; port?: number; database?: string; user?: string; /** "off": not encrypted */ tls?: string; /** an authority of their own */ ca?: string;
  /** rest: what stands in front of every path */ base?: string; auth?: "" | "bearer" | "basic" | "header"; header?: string;
};
export type Grant = { app: string; /** "public.loans", "public.*", "/loans", "/loans/*" */ objects: string[]; write?: boolean };
export type Mark = { object: string; at: string[]; as: "closed" | "personal" };
export type Limits = { readSeconds: number; writeSeconds: number; rows: number; kb: number; together: number; pauseAfter: number; pauseSeconds: number };
export type Source = {
  id: string; rev: number; name: Text; about?: string; place: Place; /** the name of a password set on the server */ secret?: string; open?: Grant[] | null; marks?: Mark[] | null;
  /** who gives or receives personal data */ party?: string; limits: Limits; off?: boolean; moved?: string; by?: string; at?: string;
};
export type KeyState = { set: boolean; by?: string; at?: string; from?: string };
export type Health = { state: "works" | "paused" | "failing" | "untried" | "off"; code?: string; reference?: string; until?: string | null; at?: string; ok?: string };
/** A system with how it is doing. */
export type SourceView = Source & { key: KeyState; /** the server may call it */ allowed: boolean; health: Health; used?: { app: string; id?: string; name: Text; tables: string[]; approved: number }[] | null; /** without a certain end */ writes: number };
export type Report = { ok: boolean; ms: number; step?: string; code?: string; args?: Record<string, string>; version?: string; notes?: { code: string; args?: Record<string, string> }[] | null; reads: number; writes: number };
export type ObjectInfo = { object: string; kind: "table" | "view"; about?: string; read: boolean; write: boolean };
export type SourceCall = { id: string; at: string; app: string; op: string; does?: string; source: string; person: string; name?: string; state: string; /** the number under which it stands in the trail */ ref?: string };
/** What a system is worth in words; the first that is true. */
export function stateOf(s: SourceView): "off" | "barred" | "nokey" | Health["state"] {
  return s.off || s.health?.state === "off" ? "off" : !s.allowed ? "barred" : wantsKey(s.place) && !s.key?.set ? "nokey" : s.health?.state ?? "untried";
}
export const wantsKey = (p: Place) => p.kind === "postgres" || !!p.auth;
/** 0 is the usual value; more than the most is refused. */
export const LIMITS: { key: keyof Limits; usual: number; most: number }[] = [
  { key: "readSeconds", usual: 5, most: 10 }, { key: "writeSeconds", usual: 8, most: 8 }, { key: "rows", usual: 50, most: 200 }, { key: "kb", usual: 1024, most: 1024 },
  { key: "together", usual: 8, most: 20 }, { key: "pauseAfter", usual: 5, most: 50 }, { key: "pauseSeconds", usual: 15, most: 120 },
];
/** Whether the place is another one: then approved writes wait again. */
export const moved = (a: Source, b: Source) => a.secret !== b.secret && !!(a.secret || b.secret) || JSON.stringify(placeOf(a.place)) !== JSON.stringify(placeOf(b.place));
/** A place with only what its kind has, in one order. */
export function placeOf(p: Place): Place {
  const all: Place = p.kind === "postgres" ? { kind: p.kind, host: p.host?.trim(), port: p.port, database: p.database?.trim(), user: p.user?.trim(), tls: p.tls, ca: p.ca?.trim() }
    : { kind: p.kind, base: p.base?.trim(), auth: p.auth, user: p.auth === "basic" ? p.user?.trim() : undefined, header: p.auth === "header" ? p.header?.trim() : undefined, ca: p.ca?.trim() };
  return Object.fromEntries(Object.entries(all).filter(([, v]) => v !== undefined && v !== "" && v !== 0)) as Place;
}

// ---- for who puts an app together: /api/apps/{key}/linked

export type Told = {
  systems: { id: string; name: Text; kind: Place["kind"]; write: boolean; objects: string[] }[];
  needs: { key: string; source?: string; name?: Text; state: "ok" | "unmatched" | "gone" | "off" | "closed" | "kind" }[];
  ops: ToApprove[];
};
/** An action that wants a second person. */
export type ToApprove = {
  op: string; why: "writes" | "personal"; /** the columns with personal data it shows, asks for or writes */ personal?: string[] | null; sum: string; state: "waits" | "approved"; by?: string; at?: string; where?: string; party?: string;
  call?: { object?: string; method?: string; path?: string; fixed?: { name: string; value: string }[] | null; whole?: boolean; good?: number[] | null; yes?: { at: string[]; is: string[] } | null; open?: { method: string; path: string } | null; /** the header in which the number of the request goes out */ once?: string };
  /** tables whose rows go along when one is removed */ along?: string[] | null; may: boolean; not?: "duty" | "hands" | "asked" | "moved" | ""; mayEnd?: boolean;
};
export type Shape = { columns: LinkedColumn[]; id?: string[] | null; title?: string; may?: string[] | null; left?: { name: string; type: string }[] | null; /** tables whose rows go along when one is removed */ along?: string[] | null; rows?: Cell[][] | null };
export type Example = { status: number; ms: number; etag?: boolean; lists?: { at: string[] | null; count: number }[] | null; /** the list the rows are from */ at?: string[] | null; columns?: LinkedColumn[] | null; rows?: Cell[][] | null };
export type Fits = { fits: boolean; lacks?: { table: string; column: string; code: string }[] | null };

/** What was asked of a system for a page that sets it up. When the system did not answer there are only the words why, and they are thrown. */
export const answered = (system: string) => <T>(x: T): T => {
  const a = x as unknown as Outcome | null;
  if (a?.outcome) throw new Error(reasonText(a.code, { host: system, ...a.args }) || outcomeText(a, system));
  return x;
};

/** A column as the parts draw it. */
export const drawn = (c: LinkedColumn): Column => ({ key: c.key, label: c.label, type: c.type, decimals: c.decimals, unit: c.unit, options: c.options, exact: c.found.exact, zone: c.found.zone, max: c.found.max, personal: c.personal });
export const opName = (table: { key: string }, op: { key: string }) => `${table.key}.${op.key}`;
/** An operation by its whole name. */
export function findOp(linked: Linked[] | undefined, name?: string): { table: Linked; op: LinkedOp } | undefined {
  for (const table of linked ?? []) { const op = table.ops.find((o) => opName(table, o) === name); if (op) return { table, op }; }
}
export const isWrite = (o: Pick<LinkedOp, "does">) => o.does === "add" || o.does === "change" || o.does === "remove";
/** Whether an operation can stand on a button: it asks for nothing. */
export const isButton = (o: LinkedOp) => o.does === "remove" || (o.does === "change" && !o.inputs?.length);
/** Whether it can be the save of a record. */
export const isSave = (o: LinkedOp) => o.does === "change" && !!o.inputs?.length;

// ---- conditions: RuleList keeps one text, a test keeps a list of values

type Rule = { field: string; op: string; value?: string };
const NOTHING = new Set(["empty", "filled"]);
/** Tests as RuleList shows them; what the person asking decides (from) is not among them, today is. */
export const toRules = (where?: RowTest[]): Rule[] => (where ?? []).filter((x) => !x.from || x.from === "today")
  .map((x) => ({ field: x.column, op: x.op, ...(NOTHING.has(x.op) ? {} : { value: x.from ?? (x.values ?? []).join(",") }) }));
/** What RuleList holds as tests. Only a day can be "today"; in another column it is a word. */
export function fromRules(rules: Rule[] | undefined, columns: LinkedColumn[]): RowTest[] {
  return (rules ?? []).map((r) => {
    const column = r.field, op = r.op as RowTest["op"], v = r.value ?? "", c = columns.find((x) => x.key === column);
    if (NOTHING.has(op)) return { column, op };
    if (v === "today" && c?.type === "date") return { column, op, from: "today" };
    return { column, op, values: op === "in" ? v.split(",").map((x) => x.trim()).filter(Boolean) : [v] };
  });
}
/** The columns RuleList offers. days: not where only fixed values count, for a day is asked from today. */
export const ruleFields = (columns: LinkedColumn[], name: (x: Text) => string, days = true): { value: string; label: string; type: string; money?: boolean; options?: { value: string; label: string }[] }[] => columns.filter((c) => c.type !== "time" && (days || c.type !== "date")).map((c) => ({
  value: c.key, label: name(c.label) || c.key, type: c.type === "yesno" ? "bool" : c.type === "money" ? "number" : c.type, money: c.type === "money" || undefined,
  options: c.type === "choice" ? (c.options ?? []).map((o) => ({ value: o.value, label: name(o.label) || o.value })) : undefined,
}));

// ---- which rows somebody sees

export type RowsOf = "all" | "unit" | "below" | "own" | "other";
const ASKS: Record<"unit" | "below" | "own", Pick<RowTest, "op" | "from">> = { unit: { op: "eq", from: "org.code" }, below: { op: "in", from: "org.below" }, own: { op: "eq", from: "person.id" } };
/** Which of the usual answers a rule is, and the column it asks. */
export function rowsOf(r: RowRule): { kind: RowsOf; column?: string; /** what holds besides */ more: RowTest[] } {
  if (r.all) return { kind: "all", more: [] };
  const where = r.where ?? [], own = where.filter((x) => x.from && x.from !== "today"), one = own.length === 1 ? own[0] : undefined;
  const kind = one && (Object.keys(ASKS) as (keyof typeof ASKS)[]).find((k) => ASKS[k].op === one.op && ASKS[k].from === one.from);
  return kind ? { kind, column: one!.column, more: where.filter((x) => x !== one) } : { kind: "other", more: where };
}
export function rowRule(roles: string[], kind: RowsOf, column?: string, more: RowTest[] = []): RowRule {
  if (kind === "all") return { roles, all: true };
  return { roles, where: [...(kind !== "other" && column ? [{ column, ...ASKS[kind] }] : []), ...more] };
}

// ---- a table that is linked just now

export const OP_NAMES: Record<LinkedOp["does"], Text> = {
  list: { th: "รายการ", en: "List" }, open: { th: "เปิดดู", en: "Open" }, add: { th: "เพิ่ม", en: "Add" }, change: { th: "บันทึก", en: "Save" }, remove: { th: "ลบ", en: "Remove" },
};
/** A short name for a table, a column, an action or a system: what fits, and is not there yet. */
export function shortKey(name: string, base: string, taken: Iterable<string>): string {
  const all = new Set(taken), k = slugKey(latin(name), base, [], "_").replace(/^[^a-z]+/, "").slice(0, 36) || base;
  let out = k, n = 1;
  while (all.has(out)) out = `${k}_${++n}`;
  return out;
}
/** The last word of "public.loans" or "/v1/loans". */
export const lastOf = (object: string) => object.split(/[./]/).filter((x) => x && !x.includes("{")).pop() ?? object;

const method = { list: "GET", open: "GET", add: "POST", change: "PATCH", remove: "DELETE" } as const;
/** How an operation of a path is usually called. */
export const usualCall = (does: LinkedOp["does"], object: string, id: string[]): RestCall => ({ method: method[does], path: does === "list" || does === "add" ? object : [object.replace(/\/+$/, ""), ...id.map((k) => `{${k}}`)].join("/") });

/** What a list of all its rows can be asked for; one that comes in pages only by its parameters. */
export function asks(t: Linked, o: LinkedOp): { find: string[]; filter: string[]; sort: string[] } {
  const open = t.columns.filter((c) => !c.see?.length && (o.columns ?? []).includes(c.key)), all = open.map((c) => c.key), text = open.filter((c) => c.type === "text").map((c) => c.key);
  if (!o.rest?.paging) return { find: text, filter: all, sort: all };
  const p = o.rest.params ?? [], takes = (x: string) => p.some((y) => y.take === x), of = (k: string, take: string) => p.some((y) => y.take === take && y.column === k);
  // of a number or a day people give the smallest and the largest
  const ranged = (k: string) => ["number", "money", "date", "time"].includes(open.find((c) => c.key === k)?.type ?? "");
  return { find: takes("q") ? text : [], filter: all.filter((k) => (ranged(k) ? of(k, "from") && of(k, "to") : of(k, "is"))), sort: takes("sort") ? all : [] };
}

/** A new operation with what fits its table. */
export function newOp(t: Linked, does: LinkedOp["does"], roles: string[], rest: boolean, shown: string[] = t.columns.map((c) => c.key)): LinkedOp {
  const o: LinkedOp = { key: shortKey(does, does, t.ops.map((x) => x.key)), does, name: OP_NAMES[does], roles, ...(rest ? { rest: usualCall(does, t.object, t.id ?? []) } : {}) };
  if (does === "remove") return o;
  if (does === "list" || does === "open") {
    const l = { ...o, columns: shown };
    if (does === "open") return l;
    const can = asks(t, l), kind = (k: string) => t.columns.find((c) => c.key === k), calm = (k: string) => !kind(k)?.personal;
    return { ...l, find: can.find.filter(calm).slice(0, 3), filter: can.filter.filter((k) => calm(k) && ["choice", "yesno", "date"].includes(kind(k)?.type ?? "")), sort: can.sort.filter(calm) };
  }
  return { ...o, inputs: t.columns.filter((c) => (shown.includes(c.key) || (does === "add" && c.found.needed)) && !c.found.filled && !(does === "change" && t.id?.includes(c.key)))
    .map((c) => ({ column: c.key, ...(c.found.needed ? { needed: true } : {}), help: "" })) };
}

/** Other columns tell one row from all others: they stand in the paths of an API, and nobody changes them. */
export function withId(t: Linked, id: string[]): Linked {
  const keys = id.map((k) => `/{${k}}`).join(""), there = /(\/\{[^}]*\})+/, free = <T extends { column: string }>(l?: T[]) => l?.filter((x) => !id.includes(x.column));
  return {
    ...t, id,
    ops: t.ops.map((o) => (o.does === "list" || o.does === "add" ? o : {
      ...o, ...(o.rest ? { rest: { ...o.rest, path: there.test(o.rest.path) ? o.rest.path.replace(there, keys) : usualCall(o.does, t.object, id).path } } : {}),
      ...(o.does === "change" ? { inputs: free(o.inputs), set: free(o.set) } : {}),
    })),
  };
}
/** The roles a table names: they cannot be taken out of the app. */
export const rolesIn = (t: Linked) => [...t.rows, ...t.ops].flatMap((x) => x.roles).concat(t.columns.flatMap((c) => c.see ?? []));

/** A column is taken away with everything that names it. */
export function withoutColumn(t: Linked, key: string): Linked {
  const keep = (l?: string[]) => l?.filter((k) => k !== key), fit = <T extends { column?: string }>(l?: T[]) => l?.filter((x) => x.column !== key);
  // no path names it any more either
  const x = t.id?.includes(key) ? withId(t, t.id.filter((k) => k !== key)) : t;
  return {
    ...x, columns: t.columns.filter((c) => c.key !== key), title: t.title === key ? undefined : t.title,
    // without one of its conditions a rule would give more rows, and an action would be there more often: the rule goes, and nobody has the action until somebody says who
    rows: t.rows.filter((r) => !r.where?.some((x) => x.column === key)),
    ops: x.ops.map((o) => ({ ...o, ...(o.where?.some((y) => y.column === key) ? { roles: [], where: fit(o.where) } : {}), ...(o.rest?.params ? { rest: { ...o.rest, params: fit(o.rest.params) } } : {}), columns: keep(o.columns), inputs: fit(o.inputs), set: fit(o.set), find: keep(o.find), filter: keep(o.filter), sort: keep(o.sort), first: o.first?.column === key ? undefined : o.first })),
  };
}
/** Only some roles see a column: then it is not searched, sorted, filtered or in a title, for that would tell its value. */
export function withSee(t: Linked, key: string, see: string[]): Linked {
  const keep = (l?: string[]) => (see.length ? l?.filter((k) => k !== key) : l);
  return {
    ...t, columns: t.columns.map((c) => (c.key === key ? { ...c, see: see.length ? see : undefined } : c)), title: see.length && t.title === key ? undefined : t.title,
    ops: t.ops.map((o) => ({ ...o, find: keep(o.find), filter: keep(o.filter), sort: keep(o.sort), first: see.length && o.first?.column === key ? undefined : o.first })),
  };
}

// ---- pages

/** The blocks of a list and of the page of one record, with links between them. */
export function pagesFor(t: Linked, one: string): { list?: LinkedBlock; record?: LinkedBlock; acts: { op: string; label?: Text }[] } {
  const by = (f: (o: LinkedOp) => boolean) => t.ops.find(f), name = (o?: LinkedOp) => o && opName(t, o);
  const list = by((o) => o.does === "list"), open = by((o) => o.does === "open"), add = by((o) => o.does === "add"), save = by(isSave), remove = by((o) => o.does === "remove"), acts = t.ops.filter((o) => o.does === "change" && isButton(o)).map((o) => ({ op: opName(t, o) }));
  const drop = <T extends object>(x: T): T => Object.fromEntries(Object.entries(x).filter(([, v]) => v !== undefined && !(Array.isArray(v) && !v.length))) as T;
  return {
    list: list && drop({ op: name(list), columns: (list.columns ?? []).slice(0, 7), size: 20 as const, filters: (list.filter ?? []).slice(0, 3), open: open ? { page: one } : undefined, add: name(add), addPage: add ? one : undefined }),
    record: open || add ? drop({ op: name(open), columns: open?.columns, add: name(add), save: name(save), remove: name(remove), after: { go: "stay" as const } }) : undefined,
    acts: open ? acts : [],
  };
}
/** The name of a page that is not there yet. */
export function freePage(want: string, taken: Iterable<string>): string {
  const all = new Set(taken);
  let out = want, n = 1;
  while (all.has(out)) out = `${want}-${++n}`;
  return out;
}
