// The expressions of forms and case types, worked out on the page with the
// same meaning as on the server (expr-lang). It reads the expression itself:
// nothing written in a form is ever run as JavaScript.
// backend/pkg/engine/testdata/expressions.json holds the shared examples.

type Node =
  | { k: "lit"; v: unknown }
  | { k: "id"; n: string }
  | { k: "ptr" }
  | { k: "arr"; xs: Node[] }
  | { k: "map"; xs: [string, Node][] }
  | { k: "get"; o: Node; p: Node; opt: boolean }
  | { k: "un"; op: string; a: Node }
  | { k: "bin"; op: string; a: Node; b: Node }
  | { k: "if"; c: Node; a: Node; b: Node }
  | { k: "call"; n: string; xs: Node[] };
type Tok = { t: "num" | "str" | "id" | "op" | "end"; v: string };
type Type = "string" | "number" | "boolean" | "list" | "map" | "nil" | "any";

const WORDS = new Set(["and", "or", "not", "in", "contains", "matches", "startsWith", "endsWith"]);
const PREC: Record<string, number> = {
  "|": 0, or: 10, "||": 10, and: 15, "&&": 15, "==": 20, "!=": 20, "<": 20, ">": 20, ">=": 20, "<=": 20, in: 20, matches: 20, contains: 20,
  startsWith: 20, endsWith: 20, "..": 25, "+": 30, "-": 30, "*": 60, "/": 60, "%": 60, "**": 100, "^": 100, "??": 500,
};
const NEGATABLE = new Set(["contains", "matches", "startsWith", "endsWith", "in"]);
const WITH_RULE = new Set(["count", "sum", "filter", "map", "all", "any", "none", "one", "find", "sortBy"]);

export class ExprError extends Error {}
const bad = (m: string): never => { throw new ExprError(m); };

function lex(src: string): Tok[] {
  const out: Tok[] = [];
  let i = 0;
  while (i < src.length) {
    const c = src[i];
    if (/\s/.test(c)) { i++; continue; }
    const num = /^(?:\d[\d_]*(?:\.(?!\.)\d+)?|\.\d+)(?:[eE][+-]?\d+)?/.exec(src.slice(i));
    if (num) { out.push({ t: "num", v: num[0].replace(/_/g, "") }); i += num[0].length; continue; }
    const id = /^[\p{L}_$][\p{L}\p{N}_$]*/u.exec(src.slice(i));
    if (id) { out.push({ t: WORDS.has(id[0]) ? "op" : "id", v: id[0] }); i += id[0].length; continue; }
    if (c === '"' || c === "'" || c === "`") {
      let s = "", j = i + 1;
      for (; j < src.length && src[j] !== c; j++) {
        if (src[j] !== "\\" || c === "`") { s += src[j]; continue; }
        const e = src[++j];
        if (e === "u") { s += String.fromCharCode(parseInt(src.slice(j + 1, j + 5), 16)); j += 4; }
        else s += ({ n: "\n", t: "\t", r: "\r" } as Record<string, string>)[e] ?? e;
      }
      if (j >= src.length) bad("a text is not closed");
      out.push({ t: "str", v: s }); i = j + 1; continue;
    }
    const op = ["&&", "||", "==", "!=", "<=", ">=", "??", "?.", "**", ".."].find((x) => src.startsWith(x, i)) ?? ("+-*/%^<>!?:.,()[]{}#|".includes(c) ? c : "");
    if (!op) bad(`unexpected ${c}`);
    out.push({ t: "op", v: op }); i += op.length;
  }
  out.push({ t: "end", v: "" });
  return out;
}

class Parser {
  i = 0;
  depth = 0; // inside a rule: {.amount > 5}
  ts: Tok[];
  constructor(ts: Tok[]) { this.ts = ts; }
  get cur(): Tok { return this.ts[this.i]; }
  is(v: string) { return this.cur.t === "op" && this.cur.v === v; }
  eat(v: string) { if (!this.is(v)) bad(`${v} expected`); this.i++; }

  whole(): Node {
    const n = this.expr(0);
    if (this.cur.t !== "end") bad(`unexpected ${this.cur.v}`);
    return n;
  }

  expr(prec: number): Node {
    let left = this.primary(), prev = "";
    for (;;) {
      if (this.cur.t !== "op") break;
      let op = this.cur.v, not = false;
      if (op === "not") {
        const nx = this.ts[this.i + 1];
        if (nx.t !== "op" || !NEGATABLE.has(nx.v)) bad("unexpected not");
        if (PREC[nx.v] < prec) break;
        this.i++; op = nx.v; not = true;
      }
      const p = PREC[op];
      if (p === undefined || p < prec) break;
      if (prev === "??" && op !== "??") bad("put parentheses around ??");
      this.i++;
      if (op === "|") {
        const f: Tok = this.ts[this.i];
        if (f.t !== "id") bad("a function name is expected after |");
        const n = f.v; this.i++;
        left = this.call(n, [left]); prev = op; continue;
      }
      const right = this.expr(op === "**" || op === "^" ? p : p + 1);
      if ((op === "<" || op === ">" || op === "<=" || op === ">=") && left.k === "bin" && ["<", ">", "<=", ">="].includes(left.op)) {
        left = { k: "bin", op: "&&", a: left, b: { k: "bin", op, a: left.b, b: right } }; // 1 < x < 5
      } else left = { k: "bin", op, a: left, b: right };
      if (not) left = { k: "un", op: "!", a: left };
      prev = op;
    }
    if (prec === 0) {
      while (this.is("?")) {
        this.i++;
        const a = this.expr(0); this.eat(":");
        left = { k: "if", c: left, a, b: this.expr(0) };
      }
    }
    return left;
  }

  primary(): Node {
    const t = this.cur;
    if (t.t === "op" && (t.v === "!" || t.v === "not")) { this.i++; return this.post({ k: "un", op: "!", a: this.expr(50) }); }
    if (t.t === "op" && (t.v === "-" || t.v === "+")) { this.i++; return this.post({ k: "un", op: t.v, a: this.expr(90) }); }
    if (this.is("(")) { this.i++; const n = this.expr(0); this.eat(")"); return this.post(n); }
    if (this.depth && this.is("#")) { this.i++; return this.post({ k: "ptr" }); }
    if (this.depth && this.is(".")) return this.post({ k: "ptr" });
    if (this.is("[")) { this.i++; const xs = this.list("]"); return this.post({ k: "arr", xs }); }
    if (this.is("{")) {
      this.i++;
      const xs: [string, Node][] = [];
      while (!this.is("}")) {
        const key = this.cur; if (key.t === "op" || key.t === "end") bad("a name is expected");
        this.i++; this.eat(":"); xs.push([key.v, this.expr(0)]);
        if (!this.is("}")) this.eat(",");
      }
      this.i++;
      return this.post({ k: "map", xs });
    }
    if (t.t === "num") { this.i++; return this.post({ k: "lit", v: Number(t.v) }); }
    if (t.t === "str") { this.i++; return this.post({ k: "lit", v: t.v }); }
    if (t.t === "id") {
      this.i++;
      if (t.v === "true" || t.v === "false") return this.post({ k: "lit", v: t.v === "true" });
      if (t.v === "nil") return this.post({ k: "lit", v: null });
      return this.post(this.is("(") ? this.call(t.v, []) : { k: "id", n: t.v });
    }
    return bad(t.t === "end" ? "the expression is not complete" : `unexpected ${t.v}`);
  }

  list(end: string): Node[] {
    const xs: Node[] = [];
    while (!this.is(end)) { xs.push(this.expr(0)); if (!this.is(end)) this.eat(","); }
    this.i++;
    return xs;
  }

  call(n: string, first: Node[]): Node {
    this.eat("(");
    const xs = [...first];
    while (!this.is(")")) {
      if (WITH_RULE.has(n) && xs.length === 1) {
        this.depth++;
        if (this.is("{")) { this.i++; xs.push(this.expr(0)); this.eat("}"); } else xs.push(this.expr(0));
        this.depth--;
      } else xs.push(this.expr(0));
      if (!this.is(")")) this.eat(",");
    }
    this.i++;
    return { k: "call", n, xs };
  }

  post(n: Node): Node {
    for (;;) {
      if (this.is(".") || this.is("?.")) {
        const opt = this.cur.v === "?."; this.i++;
        const t = this.cur; if (t.t !== "id" && !(t.t === "op" && WORDS.has(t.v))) bad("a name is expected after .");
        this.i++; n = { k: "get", o: n, p: { k: "lit", v: t.v }, opt };
      } else if (this.is("[")) { this.i++; const p = this.expr(0); this.eat("]"); n = { k: "get", o: n, p, opt: false }; } else return n;
    }
  }
}

const typeOf = (v: unknown): Type => v === null || v === undefined ? "nil" : Array.isArray(v) ? "list" : typeof v === "object" ? "map"
  : typeof v === "string" ? "string" : typeof v === "number" ? "number" : typeof v === "boolean" ? "boolean" : bad("a value that has no type here");

type Fn = { args: [number, number]; gives: Type; run: (xs: any[]) => unknown };
const num = (x: unknown) => (typeof x === "number" ? x : (bad("a number is expected") as never));
const str = (x: unknown) => (typeof x === "string" ? x : (bad("a text is expected") as never));
const list = (x: unknown) => (Array.isArray(x) ? x : (bad("a list is expected") as never));
const nums = (xs: any[]) => (xs.length === 1 && Array.isArray(xs[0]) ? xs[0] : xs).map(num);
const show = (x: unknown) => x === null || x === undefined ? "<nil>" : typeof x === "object" ? bad("only a text or a number becomes a text") : String(x);
/** Half away from zero, like the server. */
const round = (x: number) => Math.sign(x) * Math.round(Math.abs(x));
const toNumber = (x: unknown) => { const n = typeof x === "string" && x.trim() === x && x !== "" ? Number(x) : typeof x === "number" ? x : NaN; return Number.isNaN(n) ? (bad("not a number") as never) : n; };
/** A date without its time; undefined when it is none. The server does the same (engine/dates.go). */
const day = (x: unknown): Date | undefined => {
  let s = typeof x === "string" ? x : "";
  if (s[10] === "T") s = s.slice(0, 10);
  if (!/^\d{4}-\d\d-\d\d$/.test(s) || s.startsWith("0000")) return undefined;
  const d = new Date(`${s}T00:00:00Z`);
  return !isNaN(d.getTime()) && d.toISOString().slice(0, 10) === s ? d : undefined;
};
const months = (a: Date, b: Date) => (b.getUTCFullYear() - a.getUTCFullYear()) * 12 + b.getUTCMonth() - a.getUTCMonth() - (b.getUTCDate() < a.getUTCDate() ? 1 : 0);
const FNS: Record<string, Fn> = {
  daysBetween: { args: [2, 2], gives: "any", run: ([x, y]) => { const a = day(x), b = day(y); return a && b ? Math.round((b.getTime() - a.getTime()) / 86400000) : null; } },
  monthsBetween: { args: [2, 2], gives: "any", run: ([x, y]) => { const a = day(x), b = day(y); return !a || !b ? null : b < a ? -months(b, a) : months(a, b); } },
  addDays: { args: [2, 2], gives: "any", run: ([x, n]) => {
    const a = day(x);
    if (!a || typeof n !== "number" || !(Math.abs(n) <= 3_000_000)) return null;
    a.setUTCDate(a.getUTCDate() + Math.trunc(n));
    return a.getUTCFullYear() < 1 || a.getUTCFullYear() > 9999 ? null : a.toISOString().slice(0, 10);
  } },
  len: { args: [1, 1], gives: "number", run: ([x]) => typeof x === "string" ? [...x].length : Array.isArray(x) ? x.length : x && typeof x === "object" ? Object.keys(x).length : bad("nothing to count") },
  round: { args: [1, 1], gives: "number", run: ([x]) => round(num(x)) }, floor: { args: [1, 1], gives: "number", run: ([x]) => Math.floor(num(x)) },
  ceil: { args: [1, 1], gives: "number", run: ([x]) => Math.ceil(num(x)) }, abs: { args: [1, 1], gives: "number", run: ([x]) => Math.abs(num(x)) },
  int: { args: [1, 1], gives: "number", run: ([x]) => { const n = toNumber(x); return typeof x === "string" && !Number.isInteger(n) ? bad("not a whole number") : Math.trunc(n); } },
  float: { args: [1, 1], gives: "number", run: ([x]) => toNumber(x) }, string: { args: [1, 1], gives: "string", run: ([x]) => show(x) },
  min: { args: [1, 99], gives: "any", run: (xs) => Math.min(...nums(xs)) }, max: { args: [1, 99], gives: "any", run: (xs) => Math.max(...nums(xs)) },
  mean: { args: [1, 99], gives: "any", run: (xs) => { const n = nums(xs); return n.length ? n.reduce((a, b) => a + b, 0) / n.length : 0; } },
  trim: { args: [1, 1], gives: "string", run: ([x]) => str(x).trim() }, upper: { args: [1, 1], gives: "string", run: ([x]) => str(x).toUpperCase() },
  lower: { args: [1, 1], gives: "string", run: ([x]) => str(x).toLowerCase() },
  trimPrefix: { args: [2, 2], gives: "string", run: ([x, p]) => str(x).startsWith(str(p)) ? x.slice(p.length) : x },
  trimSuffix: { args: [2, 2], gives: "string", run: ([x, p]) => str(p) && str(x).endsWith(p) ? x.slice(0, -p.length) : x },
  split: { args: [2, 2], gives: "list", run: ([x, p]) => str(x).split(str(p)) },
  join: { args: [1, 2], gives: "string", run: ([x, p]) => list(x).map(str).join(p ?? "") },
  first: { args: [1, 1], gives: "any", run: ([x]) => list(x)[0] ?? null }, last: { args: [1, 1], gives: "any", run: ([x]) => list(x).at(-1) ?? null },
};

type Env = Record<string, unknown>;
const own = (o: object, k: string) => (Object.prototype.hasOwnProperty.call(o, k) ? (o as Env)[k] : undefined);

/** Known to be a whole number; a number from the data may have decimals. */
const whole = (n: Node): boolean => n.k === "lit" ? Number.isInteger(n.v) : n.k === "call" ? ["int", "len", "count"].includes(n.n)
  : n.k === "un" ? whole(n.a) : n.k === "bin" ? ["+", "-", "*", "%"].includes(n.op) && whole(n.a) && whole(n.b) : false;

// The server refuses an expression whose sides can never fit before it runs
// it; so does this, to give the same answer.
function check(n: Node, env: Env): Type {
  const want = (t: Type, ok: Type[], what: string) => { if (t !== "any" && !ok.includes(t)) bad(what); };
  switch (n.k) {
    case "lit": return typeOf(n.v);
    case "id": { const v = own(env, n.n); return v === undefined || v === null ? "any" : typeOf(v); }
    case "ptr": return "any";
    case "arr": n.xs.forEach((x) => check(x, env)); return "list";
    case "map": n.xs.forEach(([, x]) => check(x, env)); return "map";
    case "get": want(check(n.o, env), ["map", "list", "string"], "this value has no parts"); check(n.p, env); return "any";
    case "un": { const t = check(n.a, env); want(t, n.op === "!" ? ["boolean"] : ["number"], `${n.op} does not fit`); return n.op === "!" ? "boolean" : "number"; }
    case "if": { want(check(n.c, env), ["boolean"], "the condition is not yes or no"); const a = check(n.a, env), b = check(n.b, env); return a === b ? a : a === "nil" ? b : b === "nil" ? a : "any"; }
    case "call": {
      const ts = n.xs.map((x) => check(x, env));
      if (WITH_RULE.has(n.n)) return n.n === "filter" || n.n === "map" || n.n === "sortBy" ? "list" : n.n === "count" ? "number" : n.n === "sum" || n.n === "find" ? "any" : "boolean";
      const f = own(FNS, n.n) as Fn | undefined;
      if (!f || ts.length < f.args[0] || ts.length > f.args[1]) return bad(`${n.n} is not known here`);
      return f.gives;
    }
    case "bin": {
      const a = check(n.a, env), b = check(n.b, env), both = a !== "any" && b !== "any";
      switch (n.op) {
        case "==": case "!=": if (both && a !== b && a !== "nil" && b !== "nil") bad("the two sides are of different kinds"); return "boolean";
        case "<": case ">": case "<=": case ">=": want(a, ["number", "string"], "cannot be ordered"); want(b, ["number", "string"], "cannot be ordered"); if (both && a !== b) bad("the two sides are of different kinds"); return "boolean";
        case "&&": case "||": case "and": case "or": want(a, ["boolean"], "not yes or no"); want(b, ["boolean"], "not yes or no"); return "boolean";
        case "??": return a === b ? a : a === "nil" ? b : "any";
        case "+": want(a, ["number", "string"], "cannot be added"); want(b, ["number", "string"], "cannot be added"); if (both && a !== b) bad("cannot be added"); return both ? a : "any";
        case "in": want(b, ["list", "map"], "not a list"); return "boolean";
        case "contains": case "startsWith": case "endsWith": case "matches": want(a, ["string"], "not a text"); want(b, ["string"], "not a text"); return "boolean";
        case "..": want(a, ["number"], "not a number"); want(b, ["number"], "not a number"); return "list";
        default:
          want(a, ["number"], "not a number"); want(b, ["number"], "not a number");
          if (n.op === "%" && !(whole(n.a) && whole(n.b))) bad("% needs whole numbers: int(…)");
          return "number";
      }
    }
  }
}

function same(a: unknown, b: unknown): boolean {
  if (a === undefined) a = null;
  if (b === undefined) b = null;
  if (Array.isArray(a) && Array.isArray(b)) return a.length === b.length && a.every((x, i) => same(x, (b as unknown[])[i]));
  if (a && b && typeof a === "object" && typeof b === "object" && !Array.isArray(a) && !Array.isArray(b)) {
    const ka = Object.keys(a), kb = Object.keys(b);
    return ka.length === kb.length && ka.every((k) => k in (b as object) && same((a as Env)[k], (b as Env)[k]));
  }
  return a === b;
}

function run(n: Node, env: Env, it?: unknown): any {
  const yes = (x: Node, item = it): boolean => { const v = run(x, env, item); return typeof v === "boolean" ? v : (bad("not yes or no") as never); };
  switch (n.k) {
    case "lit": return n.v;
    case "id": return own(env, n.n) ?? null;
    case "ptr": return it ?? null;
    case "arr": return n.xs.map((x) => run(x, env, it));
    case "map": return Object.fromEntries(n.xs.map(([k, x]) => [k, run(x, env, it)]));
    case "get": {
      const o = run(n.o, env, it);
      if (o === null || o === undefined) return n.opt ? null : bad("nothing there to read from");
      const p = run(n.p, env, it);
      if (Array.isArray(o)) { const i = num(p) < 0 ? o.length + p : p; return i in o ? o[i] : bad("the list is shorter"); }
      return typeof o === "object" ? own(o, String(p)) ?? null : bad("this value has no parts");
    }
    case "un": return n.op === "!" ? !yes(n.a) : n.op === "-" ? -num(run(n.a, env, it)) : num(run(n.a, env, it));
    case "if": return yes(n.c) ? run(n.a, env, it) : run(n.b, env, it);
    case "call": {
      if (!WITH_RULE.has(n.n)) return FNS[n.n].run(n.xs.map((x) => run(x, env, it)));
      const xs = list(run(n.xs[0], env, it)), rule = n.xs[1];
      const needs = () => rule ?? (bad("a rule is expected") as never);
      switch (n.n) {
        case "count": return rule ? xs.filter((x) => yes(rule, x)).length : xs.filter((x) => (typeof x === "boolean" ? x : bad("not yes or no"))).length;
        case "sum": return xs.reduce((s: number, x) => s + num(rule ? run(rule, env, x) : x), 0);
        case "filter": return xs.filter((x) => yes(needs(), x));
        case "map": return xs.map((x) => run(needs(), env, x));
        case "find": return xs.find((x) => yes(needs(), x)) ?? null;
        case "all": return xs.every((x) => yes(needs(), x));
        case "any": return xs.some((x) => yes(needs(), x));
        case "none": return !xs.some((x) => yes(needs(), x));
        case "one": return xs.filter((x) => yes(needs(), x)).length === 1;
        default: return bad(`${n.n} is not known here`);
      }
    }
    case "bin": {
      switch (n.op) {
        case "&&": case "and": return yes(n.a) ? run(n.b, env, it) : false;
        case "||": case "or": return yes(n.a) ? true : run(n.b, env, it);
        case "??": return run(n.a, env, it) ?? run(n.b, env, it);
      }
      const a = run(n.a, env, it), b = run(n.b, env, it);
      switch (n.op) {
        case "==": return same(a, b);
        case "!=": return !same(a, b);
        case "<": case ">": case "<=": case ">=": {
          if (typeof a !== typeof b || (typeof a !== "number" && typeof a !== "string")) bad("cannot be compared");
          return n.op === "<" ? a < b : n.op === ">" ? a > b : n.op === "<=" ? a <= b : a >= b;
        }
        case "+": return typeof a === "string" && typeof b === "string" ? a + b : num(a) + num(b);
        case "-": return num(a) - num(b);
        case "*": return num(a) * num(b);
        case "/": return num(a) / num(b);
        case "%": return b !== 0 ? num(a) % num(b) : bad("% by zero");
        case "**": case "^": return num(a) ** num(b);
        case "..": return Array.from({ length: Math.max(0, num(b) - num(a) + 1) }, (_, i) => a + i);
        case "in": return b === null ? false : Array.isArray(b) ? b.some((x) => same(x, a)) : typeof b === "object" ? own(b, String(a)) !== undefined : bad("not a list");
        case "contains": return a === null || b === null ? false : str(a).includes(str(b));
        case "startsWith": return a === null || b === null ? false : str(a).startsWith(str(b));
        case "endsWith": return a === null || b === null ? false : str(a).endsWith(str(b));
        case "matches": return a === null || b === null ? false : new RegExp(str(b), "u").test(str(a));
      }
      return bad(`${n.op} is not known here`);
    }
  }
}

const parsed = new Map<string, Node | ExprError>();
function parse(src: string): Node {
  let n = parsed.get(src);
  if (!n) {
    const s = src.trim(), inner = /^[$#]\{[\s\S]*\}$/.test(s) ? s.slice(2, -1) : s;
    try { n = new Parser(lex(inner)).whole(); } catch (e) { n = e instanceof ExprError ? e : new ExprError("the expression cannot be read"); }
    if (parsed.size > 500) parsed.clear();
    parsed.set(src, n);
  }
  if (n instanceof ExprError) throw n;
  return n;
}

/** The names an expression asks for as `name ?? ""`: is anything filled in? */
const asksBlank = new WeakMap<Node, string[]>();
function blanks(n: Node): string[] {
  const known = asksBlank.get(n);
  if (known) return known;
  const out: string[] = [];
  const walk = (x: unknown): void => {
    if (Array.isArray(x)) return x.forEach(walk);
    if (!x || typeof x !== "object") return;
    const y = x as Node;
    if (y.k === "bin" && y.op === "??" && y.a.k === "id" && y.b.k === "lit" && y.b.v === "") out.push(y.a.n);
    Object.values(x).forEach(walk);
  };
  walk(n);
  asksBlank.set(n, out);
  return out;
}

/** The value of an expression for this data; throws ExprError when it has none. */
export function evaluate(src: string, data: Record<string, unknown>): unknown {
  const n = parse(src);
  // files or choices that were all taken out again are as good as never given
  const gone = blanks(n).filter((k) => { const v = own(data, k); return Array.isArray(v) && !v.length; });
  const env = gone.length ? { ...data } : data;
  for (const k of gone) delete env[k];
  check(n, env);
  const v = run(n, env);
  // divided by nothing: no number, and nothing that could be kept
  return v === undefined || (typeof v === "number" && !Number.isFinite(v)) ? null : v;
}

/** Whether something with this condition shows. A condition that cannot be worked out hides nothing: the server checks the field then too. */
export function visible(expr: string | undefined, data: Record<string, unknown>): boolean {
  if (!expr) return true;
  try { return evaluate(expr, data) !== false; } catch { return true; }
}
