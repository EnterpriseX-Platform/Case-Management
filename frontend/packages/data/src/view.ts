// What a person made of a list: page, order, search, filters. It stands in the
// address with the place of the block in front (b2.page=3); a search or a
// filter that could name personal data is left out there.
import type { Op, Table } from "./types";

export type Test = { column: string; op: "eq" | "in" | "gte" | "lte"; values: string[] };
export type View = { page?: number; sort?: string; desc?: boolean; q?: string; where?: Test[] };

const OPS = new Set(["eq", "in", "gte", "lte"]);
const personal = (table: Table, key: string) => !!table.columns.find((c) => c.key === key)?.personal;
/** What is searched is not told, so one personal column is enough. */
const searchStays = (table: Table) => table.columns.some((c) => c.personal);

/** The part of a view that may not stand in an address. */
export function heldBack(v: View, table: Table): View {
  const where = v.where?.filter((x) => personal(table, x.column));
  return { ...(v.q && searchStays(table) ? { q: v.q } : {}), ...(where?.length ? { where } : {}) };
}

/** The address with this view in it, in place of the one before. */
export function writeView(search: string, place: string, v: View, table: Table): string {
  const p = new URLSearchParams(search);
  for (const k of [...p.keys()]) if (k.startsWith(`${place}.`)) p.delete(k);
  if ((v.page ?? 1) > 1) p.set(`${place}.page`, String(v.page));
  if (v.sort) p.set(`${place}.sort`, (v.desc ? "-" : "") + v.sort);
  if (v.q && !searchStays(table)) p.set(`${place}.q`, v.q);
  for (const x of v.where ?? []) if (!personal(table, x.column)) p.append(`${place}.${x.column}`, `${x.op}:${x.values.map(encodeURIComponent).join(",")}`);
  return p.toString();
}

const plain = (s: string) => { try { return decodeURIComponent(s); } catch { return s; } };
/** The view an address says; what this list does not offer is dropped. */
export function readView(search: string, place: string, op: Op): View {
  const v: View = {}, where: Test[] = [];
  for (const [k, x] of new URLSearchParams(search)) {
    if (!k.startsWith(`${place}.`)) continue;
    const name = k.slice(place.length + 1), n = Number(x), key = x.replace(/^-/, ""), m = /^(\w+):(.*)$/s.exec(x);
    if (name === "page" && Number.isInteger(n) && n > 0) v.page = n;
    else if (name === "sort" && op.sort?.includes(key)) { v.sort = key; v.desc = x.startsWith("-") || undefined; }
    else if (name === "q" && op.find) v.q = x;
    else if (op.filter?.includes(name) && m && OPS.has(m[1])) where.push({ column: name, op: m[1] as Test["op"], values: m[2].split(",").map(plain) });
  }
  return where.length ? { ...v, where } : v;
}

/** Both parts of a view as one. */
export const joined = (address: View, held: View): View => ({ ...address, ...(held.q ? { q: held.q } : {}), ...(held.where?.length ? { where: [...(address.where ?? []), ...held.where] } : {}) });
/** Another value for one test of a column; no values take it away. Whoever narrows a list begins at its first page. */
export function setTest(v: View, column: string, op: Test["op"], values: string[]): View {
  const where = (v.where ?? []).filter((x) => x.column !== column || (op === "in" || op === "eq" ? false : x.op !== op));
  if (values.some(Boolean)) where.push({ column, op, values });
  return { ...v, page: undefined, where: where.length ? where : undefined };
}
export const narrowed = (v: View) => !!v.q || !!v.where?.length;
/** The next order of a column: as it is asked first, then the other way round. */
export const turned = (v: View, by: { sort?: string; desc?: boolean }, key: string): View => ({ ...v, page: undefined, sort: key, desc: by.sort === key ? !by.desc || undefined : undefined });

/** What is asked of the server; a search of one letter is not sent. */
export const askFor = (v: View, size: number, as?: string) => ({
  ...(v.q && [...v.q.trim()].length > 1 ? { q: v.q.trim() } : {}), ...(v.where?.length ? { where: v.where } : {}), ...(v.sort ? { sort: v.sort, desc: !!v.desc } : {}), page: v.page ?? 1, size, ...(as ? { as } : {}),
});
