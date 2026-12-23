// Rows of a table: pasting from Excel, copying, grouping. No screen here.
import type { Field, StartRow } from "@lowcode/core/types";
import { isNumber } from "@lowcode/core/numbers";

export type Row = Record<string, any>;
/** Marks a row that came from a starting row of the form (the server keeps the same mark). */
export const START = "_s";
const none = (v: unknown) => v === undefined || v === null || v === "" || (Array.isArray(v) && !v.length);
export const emptyRow = (r: Row) => Object.entries(r).every(([k, v]) => k !== START && none(v)) && !r[START];

/** The rows a table begins with. */
export const startRows = (f: Pick<Field, "start">): Row[] | undefined => (f.start?.length ? f.start.map((r) => ({ ...structuredClone(r.cells ?? {}), [START]: r.id })) : undefined);
export const startOf = (f: Pick<Field, "start">, r: Row): StartRow | undefined => (r?.[START] ? f.start?.find((s) => s.id === r[START]) : undefined);
/** Nobody types in this cell: worked out, only read, or kept as the form has it. */
export const shutCell = (f: Pick<Field, "start">, c: Field, r: Row) => !!c.readOnly || !!c.calc || c.type === "display" || !!startOf(f, r)?.lock?.includes(c.key);
/** A copy of a row to go on from: without what only the form or the case puts there. */
export const copyRow = (cols: Field[], r: Row): Row => Object.fromEntries(Object.entries(r).filter(([k]) => cols.some((c) => c.key === k && !c.readOnly && !c.calc && c.type !== "file")).map(([k, v]) => [k, structuredClone(v)]));

/** The cells of what Excel puts on the clipboard: tabs between cells, quotes around cells with line breaks. */
export function cellsOf(text: string): string[][] {
  const out: string[][] = [[]];
  let s = "", quoted = false, i = 0;
  const cell = () => { out[out.length - 1].push(s.trim()); s = ""; };
  const src = text.replace(/\r\n?/g, "\n").replace(/\n+$/, "");
  for (; i < src.length; i++) {
    const c = src[i];
    if (quoted) { if (c !== '"') s += c; else if (src[i + 1] === '"') { s += c; i++; } else quoted = false; } else if (c === '"' && s === "" && /^"(?:[^"]|"")*"(?=[\t\n]|$)/.test(src.slice(i))) quoted = true;
    else if (c === "\t") cell();
    else if (c === "\n") { cell(); out.push([]); } else s += c;
  }
  cell();
  return out;
}

export type Names = (c: Field) => { value: string; label: string }[] | undefined;
const same = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase();
const YES = ["yes", "true", "1", "x", "✓", "✔", "/", "ใช่", "มี"], NO = ["no", "false", "0", "-", "ไม่", "ไม่ใช่", "ไม่มี"];

/** What a pasted text means in this column; undefined when it cannot be understood. */
export function cellValue(c: Field, text: string, names?: Names): unknown {
  const s = text.trim();
  if (isNumber(c)) {
    const x = s.replace(/[๐-๙]/g, (d) => String(d.charCodeAt(0) - 0xe50)).replace(/[,\s฿%]/g, ""), minus = /^\((.*)\)$/.exec(x);
    if (x === "-") return 0; // how accounting formats write nothing
    const n = Number(minus ? `-${minus[1]}` : x);
    return x === "" || !Number.isFinite(n) ? undefined : n;
  }
  if (c.type === "date") {
    const iso = /^(\d{4})-(\d{1,2})-(\d{1,2})/.exec(s), our = /^(\d{1,2})[/.\- ](\d{1,2})[/.\- ](\d{4})/.exec(s);
    const [y, m, d] = iso ? [iso[1], iso[2], iso[3]].map(Number) : our ? [our[3], our[2], our[1]].map(Number) : [0, 0, 0];
    const at = new Date(Date.UTC(y > 2400 ? y - 543 : y, m - 1, d));
    return y && at.getUTCMonth() === m - 1 && at.getUTCDate() === d ? at.toISOString().slice(0, 10) : undefined;
  }
  if (c.type === "checkbox") return YES.some((x) => same(x, s)) ? true : NO.some((x) => same(x, s)) ? false : undefined;
  const from = names?.(c) ?? (c.options?.length ? c.options : undefined);
  if (from) return (from.find((o) => same(String(o.value), s)) ?? from.find((o) => same(o.label, s)))?.value;
  return ["text", "textarea"].includes(c.type) ? s : undefined;
}

export type Pasted = { rows: Row[]; added: number; changed: number; /** cells whose text could not be understood */ bad: number; /** rows there was no place for */ left: number };
/** Puts pasted cells into the table, from this row and column on. Cells nobody may change stay as they are. */
export function paste(f: Field, rows: Row[], text: string, at: number, col = 0, names?: Names, most = 2000): Pasted {
  const cols = (f.columns ?? []).filter((c) => c.type !== "table");
  let cells = cellsOf(text);
  // the headings were copied too
  const head = (x: string[]) => x.some(Boolean) && x.every((s, i) => !s || (!!cols[col + i] && (same(s, cols[col + i].label) || same(s, `${cols[col + i].label} (${cols[col + i].unit})`))));
  if (cells.length > 1 && head(cells[0])) cells = cells.slice(1);
  cells = cells.filter((x) => x.some(Boolean));
  const out = { rows: rows.slice(), added: 0, changed: 0, bad: 0, left: 0 };
  cells.forEach((line, i) => {
    const to = at + i, isNew = to >= out.rows.length;
    if (isNew && (f.fixedRows || out.rows.length >= most)) { out.left++; return; }
    const row: Row = isNew ? {} : { ...out.rows[to] };
    line.forEach((s, j) => {
      const c = cols[col + j];
      if (!c || shutCell(f, c, row)) return;
      if (!s) { if (!isNew) delete row[c.key]; return; }
      const v = cellValue(c, s, names);
      if (v === undefined) out.bad++; else row[c.key] = v;
    });
    if (isNew) { out.rows.push(row); out.added++; } else { out.rows[to] = row; out.changed++; }
  });
  return out;
}
/** Whether pasted text is several cells, not something to put into one box. */
export const isCells = (text: string, longText: boolean) => text.includes("\t") || (!longText && /\n[^\n]/.test(text.trim()));

export const GROUPABLE = ["select", "radio", "checkbox", "user", "org", "enum", "boolean"];
export type Group = { key: string; value: unknown; at: number[] };
/** The rows by the value of a column, as places in the list: in the order of its choices, those without a value last. */
export function groupsOf(f: { columns?: Field[]; groupBy?: string }, rows: Row[]): Group[] | undefined {
  const c = f.groupBy ? f.columns?.find((x) => x.key === f.groupBy) : undefined;
  if (!c) return undefined;
  const by = new Map<string, Group>();
  rows.forEach((r, i) => {
    const v = r?.[c.key], k = none(v) ? "" : String(v);
    if (!by.has(k)) by.set(k, { key: k, value: k === "" ? undefined : v, at: [] });
    by.get(k)!.at.push(i);
  });
  const order = (c.options ?? []).map((o) => String(o.value)), place = (g: Group) => (g.key === "" ? 1e9 : order.includes(g.key) ? order.indexOf(g.key) : 1e6);
  return [...by.values()].sort((a, b) => place(a) - place(b));
}
/** Moves a row one place up or down, among the rows of its group. */
export function moveRow(rows: Row[], i: number, by: 1 | -1, group?: Group): Row[] {
  const at = group?.at ?? rows.map((_, j) => j), to = at[at.indexOf(i) + by];
  if (to === undefined) return rows;
  const n = rows.slice();
  [n[i], n[to]] = [n[to], n[i]];
  return n;
}
