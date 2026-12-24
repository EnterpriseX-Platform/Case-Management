// Calculated values of a form, worked out while typing. The server works
// them out again when the form is sent (backend/internal/app/formcalc.go),
// so what is shown here is never what counts.
import type { Field } from "@lowcode/core/types";
import { evaluate } from "@lowcode/core/expr";
import { rounded, workedOut } from "@lowcode/core/numbers";
import { withScores } from "./score.ts";

type Data = Record<string, any>;

/** The data with every calculated field filled in; the same object when nothing changed. */
export function computeForm(fields: Field[], data: Data, above: Data = {}, depth = 0): Data {
  const given = data;
  if (!depth) data = withScores(fields, data);
  // worked out afresh: a total whose parts are gone goes too, and one that
  // stands above the field it is made of finds it in the next round
  const calc = fields.filter((f) => f.calc?.trim()).map((f) => f.key);
  if (!calc.length && !fields.some((f) => (f.type === "table" && f.columns?.length) || f.decimals !== undefined)) return data;
  const clean = (x: Data) => { if (!calc.some((k) => k in x)) return x; const y = { ...x }; for (const k of calc) delete y[k]; return y; };
  const base = clean(above);
  let out = clean(data);
  // one may use another that stands further down, which uses another: until nothing changes, like the server
  for (let i = Math.min(calcs(fields), 200) + 2; i > 0; i--) {
    const next = round(fields, out, base, depth);
    if (next === out) break;
    out = next;
  }
  const keys = new Set([...Object.keys(out), ...Object.keys(data)]);
  return [...keys].every((k) => out[k] === given[k]) ? given : out;
}

/** How many fields and columns are worked out. */
const calcs = (fields: Field[]): number => fields.reduce((n, f) => n + (f.calc?.trim() ? 1 : 0) + (f.type === "table" ? calcs(f.columns ?? []) : 0), 0);

function round(fields: Field[], data: Data, above: Data, depth: number): Data {
  let out = data;
  const put = (k: string, v: unknown) => { if (out[k] === v) return; if (out === data) out = { ...data }; if (v === undefined) delete out[k]; else out[k] = v; };
  // tables first: fields add up their columns
  for (const f of fields) {
    const rows = out[f.key];
    if (f.type !== "table" || !f.columns?.length || !Array.isArray(rows) || depth > 3) continue;
    const next = rows.map((r) => (r && typeof r === "object" ? computeForm(f.columns!, r, { ...above, ...out }, depth + 1) : r));
    if (next.some((r, i) => r !== rows[i])) put(f.key, next);
  }
  const all: Data = { ...above, ...out };
  for (const f of fields) {
    let v: unknown;
    if (f.calc?.trim()) {
      try { v = evaluate(f.calc, all) ?? undefined; } catch { v = undefined; }
      if (typeof v === "number") v = workedOut(f, v);
    } else if ((v = rounded(f, out[f.key])) === out[f.key]) continue;
    put(f.key, v);
    if (v !== undefined) all[f.key] = v; else if (f.key in above) all[f.key] = above[f.key]; else delete all[f.key];
  }
  return out;
}

/** A part of the form that asks nothing: a heading, or a text between the questions. */
export const asksNothing = (f: Field) => f.type === "section" || f.type === "note";
/** A field nobody types in: shown, or worked out. */
export const still = (f: Field) => !!f.readOnly || !!f.calc || f.type === "display" || asksNothing(f);

/** Where a page puts what its questions held when it was opened; no field can have this name (backend/internal/app/meanwhile.go). */
export const BEGAN = "$began";

type Begun = { input?: Data; draft?: Data };
const nothing = (v: unknown) => v === undefined || v === null || v === "" || (Array.isArray(v) && !v.length);
/** Whether two answers say the same, however their keys are ordered. */
export const sameAnswer = (a: any, b: any): boolean => {
  if (nothing(a) && nothing(b)) return true;
  if (a === b || !a || !b || typeof a !== "object" || typeof b !== "object" || Array.isArray(a) !== Array.isArray(b)) return a === b;
  return [...new Set([...Object.keys(a), ...Object.keys(b)])].every((k) => sameAnswer(a[k], b[k]));
};
/** Somebody who answers beside others keeps their own answers: they replace nobody's. */
const beside = (w: Begun) => !!w.input && "loopCounter" in w.input && !("level" in w.input);

/** What the draft says of what it began with, for the questions its writer changed. */
const changedIn = (w: Begun, k: string) => { const was = w.draft?.[BEGAN]; return !!was && k in was && !(k in w.draft! ? sameAnswer(w.draft![k], was[k]) : nothing(was[k])); };

/**
 * What the questions held when this person began: sent along with the answers,
 * so that a question left alone does not bring back what somebody else has
 * changed since, and one both changed is told. undefined where there is
 * nothing to compare with: a new request, a vote, or a step without a form.
 */
export function beganWith(w: Begun, fields: Field[] = [], vars?: Record<string, unknown>): Data | undefined {
  if (!vars || !fields.length || beside(w)) return undefined;
  const now = { ...vars, ...w.input };
  return Object.fromEntries(fields.filter((f) => !f.calc && f.type !== "display" && !asksNothing(f)).map((f) => [f.key, (changedIn(w, f.key) ? w.draft![BEGAN][f.key] : now[f.key]) ?? null]));
}

/**
 * What a work form starts with: the draft, the step's own input, then the case
 * values. Someone who answers beside others (a vote, one of many reviewers)
 * sees the case values but starts with empty answers of their own; an approval
 * level follows the one before and may change what the case holds.
 */
export function startValues(w: Begun, fields: Field[] = [], vars?: Record<string, unknown>, /** boxes with the words of somebody else: who answers here starts with an empty one */ others: string[] = []): Record<string, any> {
  const pre: Record<string, any> = { ...(w.input ?? {}) };
  const own = beside(w);
  for (const f of fields) if (vars && f.key in vars && !(f.key in pre) && (still(f) || !others.includes(f.key)) && (!own || still(f))) pre[f.key] = vars[f.key];
  const { [BEGAN]: was, ...draft } = w.draft ?? {};
  // what the writer of the draft left alone is what the case has by now; what they emptied stays empty
  if (vars && was && !own) for (const f of fields) if (f.key in was && !still(f)) {
    if (!changedIn(w, f.key)) delete draft[f.key];
    else if (!(f.key in draft) && !others.includes(f.key)) delete pre[f.key];
  }
  return { ...pre, ...draft };
}
