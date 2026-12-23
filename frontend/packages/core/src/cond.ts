// No-code conditions: evaluated here for the screen, and compiled to an
// expression the server checks with the same meaning.
import type { Cond, CondRule } from "./types";
import { evaluate } from "./expr.ts";

export const OPS: { value: CondRule["op"]; label: string; needsValue: boolean }[] = [
  { value: "eq", label: "=", needsValue: true }, { value: "ne", label: "≠", needsValue: true },
  { value: "gt", label: ">", needsValue: true }, { value: "gte", label: "≥", needsValue: true },
  { value: "lt", label: "<", needsValue: true }, { value: "lte", label: "≤", needsValue: true },
  { value: "has", label: "includes", needsValue: true },
  { value: "empty", label: "is empty", needsValue: false }, { value: "filled", label: "is filled", needsValue: false },
];

// A side of a comparison is a field ("amount"), the total of a table column
// ("sum:items.price"), of only some of its rows ("sum:items.price?kind=new"),
// the rows of a table ("count:items") or a fixed value. A calculation may also
// ask for the days or months between two dates ("days:start:end"; "days+:"
// counts the last day too).
const KEY = /^[A-Za-z_]\w*$/;
const isNum = (s: string) => s.trim() !== "" && !isNaN(Number(s));
const isDate = (s: string) => /^\d{4}-\d{2}-\d{2}$/.test(s);
const literal = (s = "") => (s === "true" || s === "false" ? s : isNum(s) ? String(Number(s)) : JSON.stringify(s));
// the code of an entry of a list is text, also when it looks like a number: 10
const wanted = (r: CondRule) => (r.kind === "text" ? JSON.stringify(r.value ?? "") : literal(r.value));
/** Stands where the value of an unfinished rule belongs. The rule is kept and seen as unfinished, and the server publishes nothing that holds it (engine.Unfinished). */
export const OPEN = "__open";
/** A rule that compares with something, and nobody has said with what. */
export const openRule = (r: CondRule) => !r.field || (r.op !== "empty" && r.op !== "filled" && !r.other && (r.value ?? "") === "");
export const openCond = (c?: Cond) => (c?.rules ?? []).some(openRule);
export const openExpr = (x?: string) => !!x && new RegExp(`\\b${OPEN}\\b`).test(x);
const empty = (v: unknown) => v === undefined || v === null || v === "" || (Array.isArray(v) && !v.length);

/** The expression of a field, a column total or a number of rows; undefined when it is none of them. */
export function operand(o: string): string | undefined {
  if (KEY.test(o)) return o;
  const some = /^sum:([A-Za-z_]\w*)\.([A-Za-z_]\w*)\?([A-Za-z_]\w*)=([^]*)$/.exec(o);
  if (some) return `sum(filter(${some[1]} ?? [], string(.${some[3]} ?? ${some[4] === "true" || some[4] === "false" ? "false" : '""'}) == ${JSON.stringify(some[4])}), (.${some[2]} ?? 0))`;
  const d = /^(days|months)(\+?):([A-Za-z_]\w*):([A-Za-z_]\w*)$/.exec(o);
  if (d) return `(${d[1]}Between(${d[3]}, ${d[2] ? `addDays(${d[4]}, 1)` : d[4]}) ?? 0)`;
  const m = /^(sum|count):([A-Za-z_]\w*)(?:\.([A-Za-z_]\w*))?$/.exec(o);
  if (!m) return undefined;
  if (m[1] === "count") return `len(${m[2]} ?? [])`;
  return m[3] ? `sum(${m[2]} ?? [], (.${m[3]} ?? 0))` : undefined;
}
/** Reads what operand() wrote. */
export function readOperand(x: string): string | undefined {
  const s = x.trim();
  if (KEY.test(s) && !["true", "false", "nil"].includes(s)) return s;
  const some = /^sum\(filter\((\w+) \?\? \[\], string\(\.(\w+) \?\? (?:""|false)\) == ("(?:[^"\\]|\\.)*")\), \(\.(\w+) \?\? 0\)\)$/.exec(s);
  if (some) { try { return `sum:${some[1]}.${some[4]}?${some[2]}=${JSON.parse(some[3])}`; } catch { return undefined; } }
  const d = /^\(?(days|months)Between\((\w+), (?:addDays\((\w+), 1\)|(\w+))\)(?: \?\? 0\))?$/.exec(s);
  if (d) return `${d[1]}${d[3] ? "+" : ""}:${d[2]}:${d[3] ?? d[4]}`;
  let m = /^len\(\s*(\w+)\s*(?:\?\?\s*\[\]\s*)?\)$/.exec(s);
  if (m) return `count:${m[1]}`;
  m = /^sum\(\s*(\w+)\s*(?:\?\?\s*\[\]\s*)?,\s*(?:\(\s*[.#]\.?(\w+)\s*\?\?\s*0\s*\)|[.#]\.?(\w+)(?:\s*\?\?\s*0)?)\s*\)$/.exec(s);
  return m ? `sum:${m[1]}.${m[2] ?? m[3]}` : undefined;
}

const SIGN: Record<string, string> = { gt: ">", gte: ">=", lt: "<", lte: "<=" };

function compileRule(r: CondRule): string | undefined {
  if (!r.field) return OPEN;
  const f = operand(r.field);
  if (!f) return undefined;
  const plain = KEY.test(r.field);
  if (openRule(r)) return r.op === "has" ? `${OPEN} in (${f} ?? [])` : `${f} ${r.op === "eq" ? "==" : r.op === "ne" ? "!=" : SIGN[r.op]} ${OPEN}`;
  switch (r.op) {
    case "empty": return plain ? `(${f} ?? "") == ""` : `${f} == 0`;
    case "filled": return plain ? `(${f} ?? "") != ""` : `${f} != 0`;
    case "has": return `${wanted(r)} in (${f} ?? [])`;
  }
  if (r.other) { // another field on the right
    const o = operand(r.other);
    if (!o) return undefined;
    if (r.kind === "date") { // dates compare as text; an empty one fulfils nothing
      const both = `(${f} ?? "") != "" && (${o} ?? "") != ""`;
      return r.op === "eq" || r.op === "ne" ? `(${f} ?? "") ${r.op === "eq" ? "==" : "!="} (${o} ?? "")` : `(${both} && ${f} ${SIGN[r.op]} ${o})`;
    }
    if (r.kind === "text") return `${f} ${r.op === "ne" ? "!=" : "=="} ${o}`;
    const a = plain ? `(${f} ?? 0)` : f, b = KEY.test(r.other) ? `(${o} ?? 0)` : o;
    // totals of decimals: 0.1 + 0.2 equals 0.3 here
    if (r.op === "eq") return `abs(${a} - ${b}) < 0.00001`;
    if (r.op === "ne") return `abs(${a} - ${b}) >= 0.00001`;
    return `${a} ${SIGN[r.op]} ${b}`;
  }
  const v = r.value ?? "";
  if (r.op === "eq" || r.op === "ne") {
    if (!plain && isNum(v)) return `abs(${f} - ${literal(v)}) ${r.op === "eq" ? "<" : ">="} 0.00001`;
    return `${f} ${r.op === "eq" ? "==" : "!="} ${wanted(r)}`;
  }
  if (!plain) return `${f} ${SIGN[r.op]} ${literal(v)}`;
  // a field nobody filled in fulfils no comparison, whatever the limit is
  if (isDate(v)) return `((${f} ?? "") != "" && ${f} ${SIGN[r.op]} ${JSON.stringify(v)})`;
  const n = isNum(v) ? Number(v) : 0;
  return `(${f} ?? ${r.op.startsWith("g") ? n - 1 : n + 1}) ${SIGN[r.op]} ${n}`;
}

function rule(r: CondRule, data: Record<string, unknown>): boolean {
  if (r.other || !KEY.test(r.field) || r.op === "has" || isDate(r.value ?? "")) {
    const x = compileRule(r);
    try { return !!x && evaluate(x, data) === true; } catch { return false; }
  }
  const v = data[r.field];
  if (r.op === "empty") return empty(v);
  if (r.op === "filled") return !empty(v);
  const want = r.value ?? "";
  if (r.op === "eq" || r.op === "ne") {
    const same = typeof v === "boolean" ? String(v) === want : typeof v === "number" ? isNum(want) && v === Number(want) : String(v ?? "") === want;
    return r.op === "eq" ? same : !same;
  }
  const a = Number(v), b = Number(want);
  if (empty(v) || isNaN(a) || isNaN(b)) return false;
  return r.op === "gt" ? a > b : r.op === "gte" ? a >= b : r.op === "lt" ? a < b : a <= b;
}

export function evalCond(c: Cond | undefined, data: Record<string, unknown>): boolean {
  const rules = (c?.rules ?? []).filter((r) => r.field);
  if (!rules.length) return true;
  return c!.any ? rules.some((r) => rule(r, data)) : rules.every((r) => rule(r, data));
}

/** Compiles to the server's expression language (expr-lang). */
export function compileCond(c: Cond | undefined): string | undefined {
  const xs = (c?.rules ?? []).map(compileRule).filter(Boolean);
  return xs.length ? xs.join(c!.any ? " || " : " && ") : undefined;
}

/**
 * "Both are filled in", for a rule that compares fields: an empty field counts
 * as 0 or as too early, which would refuse a form that leaves an optional one
 * out. Undefined when the rule compares nothing that can be empty.
 */
export function whenFilled(check?: string): string | undefined {
  const c = readCond(check);
  if (!c || c.any) return undefined;
  const keys = c.rules.filter((r) => r.other).flatMap((r) => [r.field, r.other!]).filter((k) => KEY.test(k));
  return compileCond({ rules: [...new Set(keys)].map((field) => ({ field, op: "filled" as const })) });
}
/** The "only when" of a rule after its check changed: kept as it is once somebody chose it or took it away. */
export const nextWhen = (r: { check: string; when?: string }, check: string): string | undefined => ((r.when || undefined) === whenFilled(r.check) ? whenFilled(check) : r.when);

// ---- reading expressions back, so what was picked can be changed by picking

/** Splits at and/or outside brackets and quotes. */
function split(s: string): { parts: string[]; any?: boolean } | undefined {
  const parts: string[] = [];
  let depth = 0, from = 0, any: boolean | undefined;
  for (let i = 0; i < s.length; i++) {
    const c = s[i];
    if (c === '"' || c === "'") { const j = endOfText(s, i); if (j < 0) return undefined; i = j; continue; }
    if ("([{".includes(c)) depth++;
    else if (")]}".includes(c)) depth--;
    if (depth) continue;
    const m = /^(\|\||&&|\s(or|and)\s)/.exec(s.slice(i));
    if (!m) continue;
    const or = m[1] === "||" || m[2] === "or";
    if (any !== undefined && any !== or) return undefined; // mixed: needs brackets, which only typing gives
    any = or;
    parts.push(s.slice(from, i));
    i += m[1].length - 1; from = i + 1;
  }
  parts.push(s.slice(from));
  return depth ? undefined : { parts, any };
}
const endOfText = (s: string, i: number) => { for (let j = i + 1; j < s.length; j++) { if (s[j] === "\\") j++; else if (s[j] === s[i]) return j; } return -1; };

function value(s: string): string | undefined {
  const x = s.trim();
  if (/^-?\d+(\.\d+)?$/.test(x) || x === "true" || x === "false") return x;
  if (/^"([^"\\]|\\.)*"$/.test(x)) { try { return JSON.parse(x); } catch { return undefined; } }
  if (/^'[^'\\]*'$/.test(x)) return x.slice(1, -1);
  return undefined;
}
const OP: Record<string, CondRule["op"]> = { "==": "eq", "!=": "ne", ">": "gt", ">=": "gte", "<": "lt", "<=": "lte" };
/** A side with or without a value for "not filled in": (x ?? 0) or x. */
const side = (s: string) => readOperand(s.trim().replace(/^\(\s*([^()]*?)\s*\?\?\s*(?:-?[\d.]+|"")\s*\)$/, "$1"));

/** The two sides of the first comparison outside brackets and texts. */
function compared(s: string): RegExpExecArray | null {
  let depth = 0;
  for (let i = 0; i < s.length; i++) {
    if (s[i] === '"' || s[i] === "'") { const j = endOfText(s, i); if (j < 0) return null; i = j; } else if ("([{".includes(s[i])) depth++; else if (")]}".includes(s[i])) depth--;
    else if (!depth && "=!<>".includes(s[i])) { const m = /^(==|!=|>=|<=|>|<)\s*([^]+)$/.exec(s.slice(i)); return m && i ? ([s, s.slice(0, i).trim(), m[1], m[2]] as unknown as RegExpExecArray) : null; }
  }
  return null;
}
/** A number or yes/no written as text. */
const asText = (s: string, v: string) => (/^["']/.test(s.trim()) && literal(v) !== JSON.stringify(v) ? { kind: "text" as const } : {});

function readRule(src: string): CondRule | undefined {
  const s = src.trim();
  if (s === OPEN) return { field: "", op: "eq" };
  let m = /^\(?(\w+) \?\? ""\)? (==|!=) ""$/.exec(s);
  if (m) return { field: m[1], op: m[2] === "==" ? "empty" : "filled" };
  m = /^abs\((.+) - (.+)\) (<|>=) 0\.00001$/.exec(s);
  if (m) {
    const f = side(m[1]), v = value(m[2]), o = v === undefined ? side(m[2]) : undefined, op = m[3] === "<" ? "eq" : "ne";
    return f && v !== undefined ? { field: f, op, value: v } : f && o ? { field: f, op, other: o } : undefined;
  }
  m = /^\(\((\w+) \?\? ""\) != "" && (?:\((\w+) \?\? ""\) != "" && )?\1 (>=|<=|>|<) (.+)\)$/.exec(s);
  if (m) return m[2] ? { field: m[1], op: OP[m[3]], other: m[2], kind: "date" } : { field: m[1], op: OP[m[3]], value: value(m[4]) };
  m = /^\((\w+) \?\? ""\) (==|!=) \((\w+) \?\? ""\)$/.exec(s);
  if (m) return { field: m[1], op: OP[m[2]], other: m[3], kind: "date" };
  m = /^(.+?) in \((\w+) \?\? \[\]\)$/.exec(s);
  if (m && m[1] === OPEN) return { field: m[2], op: "has" };
  if (m) { const v = value(m[1]); return v === undefined ? undefined : { field: m[2], op: "has", value: v, ...asText(m[1], v) }; }
  m = compared(s);
  if (!m) return KEY.test(s) && s !== "true" && s !== "false" ? { field: s, op: "eq", value: "true" } : undefined;
  const f = side(m[1]), v = value(m[3]);
  if (!f) return undefined;
  if (m[3].trim() === OPEN) return { field: f, op: OP[m[2]] };
  if (v !== undefined) return { field: f, op: OP[m[2]], value: v, ...(m[2] === "==" || m[2] === "!=" ? asText(m[3], v) : {}) };
  const o = side(m[3]);
  if (!o) return undefined;
  const text = KEY.test(m[1].trim()) && KEY.test(m[3].trim()) && (m[2] === "==" || m[2] === "!=");
  return { field: f, op: OP[m[2]], other: o, ...(text ? { kind: "text" as const } : {}) };
}

/** The expression inside ${…}, as flows write it. */
export const bare = (x?: string) => { const s = (x ?? "").trim(); return /^\$\{[^]*\}$/.test(s) ? s.slice(2, -1).trim() : s; };

/** The condition of an expression, or undefined when it says more than picking can show. */
export function readCond(expr?: string): Cond | undefined {
  const x = bare(expr);
  if (!x) return { rules: [] };
  const s = split(x);
  if (!s) return undefined;
  const rules = s.parts.map(readRule);
  return rules.every(Boolean) ? { any: s.any || undefined, rules: rules as CondRule[] } : undefined;
}

// ---- calculated fields: a chain worked out from left to right

export type Term = { op?: "+" | "-" | "*" | "/"; of: string }; // of: a field, sum:, count: or a number
export type Formula = { terms: Term[]; digits?: number };

export function compileFormula(f: Formula): string | undefined {
  let out = "";
  for (const [i, x] of f.terms.entries()) {
    const o = isNum(x.of) ? String(Number(x.of)) : operand(x.of);
    if (!o) continue;
    let v = KEY.test(x.of) ? `(${o} ?? 0)` : o;
    // alone, the time between two dates stays empty until both are there
    if (f.terms.length === 1 && f.digits === undefined && /^(days|months)/.test(x.of) && x.of.includes(":")) v = o.replace(/^\((.*) \?\? 0\)$/, "$1");
    if (!out || i === 0) { out = v; continue; }
    const op = x.op ?? "+";
    // dividing by nothing gives 0, not an error on somebody's form
    out = op === "/" && !isNum(x.of) ? `(${v} == 0 ? 0 : ${out} / ${v})` : `(${out} ${op} ${v})`;
  }
  return out ? (f.digits !== undefined ? `round(${out} * ${10 ** f.digits}) / ${10 ** f.digits}` : out) : undefined;
}

export function readFormula(expr?: string): Formula | undefined {
  let s = bare(expr);
  if (!s) return { terms: [] };
  let digits: number | undefined;
  const r = /^round\((.+) \* (1(?:0*))\) \/ \2$/.exec(s);
  if (r) { s = r[1]; digits = r[2].length - 1; }
  const terms: Term[] = [];
  const one = (x: string) => { const y = x.trim(); return /^\d+(\.\d+)?$/.test(y) ? y : side(y); };
  for (;;) {
    const last = one(s);
    if (last) { terms.unshift({ of: last }); return { terms, digits }; }
    const inner = s.startsWith("(") && s.endsWith(")") ? s.slice(1, -1) : s;
    const q = /^(.+?) == 0 \? 0 : (.+) \/ (.+)$/.exec(inner);
    if (q && q[1] === q[3]) { const d = one(q[1]); if (!d) return undefined; terms.unshift({ op: "/", of: d }); s = q[2]; continue; }
    // the last operator outside brackets
    let depth = 0, at = -1;
    for (let i = 0; i < inner.length; i++) {
      if (inner[i] === '"') { const j = endOfText(inner, i); if (j < 0) return undefined; i = j; } else if ("([".includes(inner[i])) depth++; else if (")]".includes(inner[i])) depth--;
      else if (!depth && "+-*/".includes(inner[i]) && inner[i - 1] === " " && inner[i + 1] === " ") {
        if (at >= 0) return undefined; // a chain without brackets follows other rules than left to right
        at = i;
      }
    }
    if (at < 0) return undefined;
    const right = one(inner.slice(at + 1));
    if (!right) return undefined;
    terms.unshift({ op: inner[at] as Term["op"], of: right });
    s = inner.slice(0, at).trim();
  }
}

// ---- a calculated date: a date and so many days after it

export type DateFormula = { from: string; days: string }; // days: a number, or a field
export function compileDate(d: DateFormula): string | undefined {
  const n = isNum(d.days) ? String(Math.trunc(Number(d.days))) : KEY.test(d.days) ? d.days : undefined;
  return KEY.test(d.from) && n ? `addDays(${d.from}, ${n})` : undefined;
}
export function readDate(expr?: string): DateFormula | undefined {
  const s = bare(expr);
  if (!s) return { from: "", days: "" };
  const m = /^addDays\((\w+), (-?\d+|[A-Za-z_]\w*)\)$/.exec(s);
  return m ? { from: m[1], days: m[2] } : undefined;
}
