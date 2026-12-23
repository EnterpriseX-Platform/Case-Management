// Calculated values of a form, worked out while typing. The server works
// them out again when the form is sent (backend/internal/app/formcalc.go),
// so what is shown here is never what counts.
import type { Field } from "@lowcode/core/types";
import { evaluate } from "@lowcode/core/expr";
import { rounded } from "@lowcode/core/numbers";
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
  for (let i = 0; i < 3; i++) {
    const next = round(fields, out, base, depth);
    if (next === out) break;
    out = next;
  }
  const keys = new Set([...Object.keys(out), ...Object.keys(data)]);
  return [...keys].every((k) => out[k] === given[k]) ? given : out;
}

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
  for (const f of fields) {
    if (!f.calc?.trim()) { put(f.key, rounded(f, out[f.key])); continue; }
    let v: unknown;
    try { v = rounded(f, evaluate(f.calc, { ...above, ...out }) ?? undefined); } catch { v = undefined; }
    put(f.key, v);
  }
  return out;
}

/** A part of the form that asks nothing: a heading, or a text between the questions. */
export const asksNothing = (f: Field) => f.type === "section" || f.type === "note";
/** A field nobody types in: shown, or worked out. */
export const still = (f: Field) => !!f.readOnly || !!f.calc || f.type === "display" || asksNothing(f);

/**
 * What a work form starts with: the draft, the step's own input, then the case
 * values. Someone who answers beside others (a vote, one of many reviewers)
 * sees the case values but starts with empty answers of their own; an approval
 * level follows the one before and may change what the case holds.
 */
export function startValues(w: { input?: Record<string, any>; draft?: Record<string, any> }, fields: Field[] = [], vars?: Record<string, unknown>, /** boxes with the words of somebody else: who answers here starts with an empty one */ others: string[] = []): Record<string, any> {
  const pre: Record<string, any> = { ...(w.input ?? {}) };
  const own = "loopCounter" in pre && !("level" in pre);
  for (const f of fields) if (vars && f.key in vars && !(f.key in pre) && (still(f) || !others.includes(f.key)) && (!own || still(f))) pre[f.key] = vars[f.key];
  return { ...pre, ...(w.draft ?? {}) };
}
