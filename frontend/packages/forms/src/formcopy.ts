// Copies of parts of a form: a page, a section, a section kept to be used
// again. Every copy gets keys of its own, and what the copied fields say about
// each other then speaks of the copies.
import type { Cond, Field, FormPage, Schema } from "@lowcode/core/types";

/** The names in an expression changed by this map; texts, and what stands after a dot, are left alone. */
export function renameIn(expr: string, to: Map<string, string>): string {
  return expr.replace(/"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|([.#])?\b([A-Za-z_]\w*)\b/g, (all, dot, name) => (name && !dot && to.has(name) ? to.get(name)! : all));
}
/** A side of a picked condition: "amount", "sum:items.price?kind=new", "count:items", "days:from:to". */
export function renameOperand(o: string, to: Map<string, string>): string {
  const get = (k: string) => to.get(k) ?? k;
  let m = /^(sum|count):(\w+)([^]*)$/.exec(o);
  if (m) return `${m[1]}:${get(m[2])}${m[3]}`;
  m = /^((?:days|months)\+?):(\w+):(\w+)$/.exec(o);
  return m ? `${m[1]}:${get(m[2])}:${get(m[3])}` : get(o);
}
const cond = (c: Cond | undefined, to: Map<string, string>): Cond | undefined => c && { ...c, rules: c.rules.map((r) => ({ ...r, field: renameOperand(r.field, to), ...(r.other ? { other: renameOperand(r.other, to) } : {}) })) };

function renamed(f: Field, to: Map<string, string>): Field {
  const out = { ...f };
  if (f.show) out.show = cond(f.show, to);
  if (f.lock) out.lock = cond(f.lock, to);
  for (const k of ["calc", "visibleIf", "lockIf"] as const) if (f[k]) out[k] = renameIn(f[k]!, to);
  if (f.copy) out.copy = Object.fromEntries(Object.entries(f.copy).map(([a, b]) => [a, to.get(b) ?? b]));
  if (f.from) out.from = { ...f.from, ...(f.from.within ? { within: to.get(f.from.within) ?? f.from.within } : {}), ...(f.from.fill ? { fill: Object.fromEntries(Object.entries(f.from.fill).map(([a, b]) => [a, to.get(b) ?? b])) } : {}) };
  for (const k of ["notBefore", "notAfter"] as const) if (f[k]?.startsWith("=")) out[k] = `=${to.get(f[k]!.slice(1)) ?? f[k]!.slice(1)}`;
  if (f.columns) { // a column hides the field with the same name
    const inside = new Map([...to].filter(([k]) => !f.columns!.some((c) => c.key === k)));
    out.columns = f.columns.map((c) => renamed(c, inside));
  }
  return out;
}

/** The result and the sum of scored questions are asked about by the name of the question. */
const withScores = (f: Field, from: string, to: string): [string, string][] => [[from, to], ...(f.type === "score" ? ["_score", "_passed"].map((x) => [from + x, to + x] as [string, string]) : [])];

/** The form after a field got another key: conditions, calculations, choices, pages and signatures speak of it by the new one. */
export function rekey(s: Schema, from: string, to: string): Schema {
  if (from === to) return s;
  const f = s.fields.find((x) => x.key === from), map = new Map(f ? withScores(f, from, to) : [[from, to]]);
  return { ...s, fields: s.fields.map((x) => ({ ...renamed(x, map), key: x.key === from ? to : x.key })),
    ...(s.pages ? { pages: s.pages.map((p) => ({ ...p, ...(p.skip ? { skip: cond(p.skip, map) } : {}), ...(p.skipIf ? { skipIf: renameIn(p.skipIf, map) } : {}) })) } : {}),
    ...(s.sign ? { sign: s.sign.map((x) => (x.field === from ? { ...x, field: to } : x)) } : {}) };
}

/**
 * Copies of these fields whose keys are not among those taken. A key that is
 * free is kept. `others`: keys of other forms, which only a field that is
 * meant to hold the same value may share.
 */
export function copyFields(fields: Field[], taken: Iterable<string>, others: Set<string> = new Set()): Field[] {
  const used = new Set(taken), to = new Map<string, string>();
  const all = new Set([...used, ...others, ...fields.map((f) => f.key)]);
  for (const f of fields) {
    let k = f.key;
    if (used.has(k) || (!f.same && others.has(k))) { const base = k.replace(/\d+$/, "") || "field"; let n = 2; while (all.has(`${base}${n}`)) n++; k = `${base}${n}`; }
    used.add(k); all.add(k);
    for (const [a, b] of withScores(f, f.key, k)) to.set(a, b);
  }
  return fields.map((f) => { const { same, ...x } = renamed(structuredClone(f), to), key = to.get(f.key)!; return { ...x, ...(same && key === f.key ? { same } : {}), key }; });
}

/** The places of a section: its heading and what follows until the next one on the page. */
export function sectionAt(fields: Field[], i: number, firstPage?: string): number[] {
  const page = (f: Field) => f.page ?? firstPage, out = [i];
  for (let j = i + 1; j < fields.length; j++) {
    if (page(fields[j]) !== page(fields[i])) continue;
    if (fields[j].type === "section") break;
    out.push(j);
  }
  return out;
}

/** The form with a copy of one page behind it. */
export function copyPage(s: Schema, key: string, title: string, others?: Set<string>): { schema: Schema; key: string } {
  const pages = s.pages ?? [], i = pages.findIndex((p) => p.key === key);
  if (i < 0) return { schema: s, key };
  let n = 2; while (pages.some((p) => p.key === `page${n}`)) n++;
  const page: FormPage = { ...structuredClone(pages[i]), key: `page${n}`, title }, own = s.fields.filter((f) => (f.page ?? pages[0].key) === key);
  const copies = copyFields(own, s.fields.map((f) => f.key), others).map((f) => ({ ...f, page: page.key }));
  return { schema: { ...s, pages: [...pages.slice(0, i + 1), page, ...pages.slice(i + 1)], fields: [...s.fields.map((f) => (f.page ? f : { ...f, page: pages[0].key })), ...copies] }, key: page.key };
}
