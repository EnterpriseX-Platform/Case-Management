// Which questions apply now, and what conditions look at to say so. An answer
// under a question that does not apply (hidden, locked, on a page that is left
// out) decides about no other question: the server takes what the case holds
// there instead (backend/internal/app/answers.go). The page has to see it the
// same way, or it asks for things the server does not take.
import { firstOf } from "@lowcode/core/choice";
import { evalCond } from "@lowcode/core/cond";
import { visible } from "@lowcode/core/expr";
import { today } from "@lowcode/core/dates";
import type { Field, FormPage } from "@lowcode/core/types";
import { computeForm, still } from "./formcalc.ts";
import { startRows } from "./rows.ts";

type Data = Record<string, any>;

/** Whether a field is shown for the current data (no-code rule, or expression). */
export const isShown = (f: Field, data: Data) => (f.show ? evalCond(f.show, data) : visible(f.visibleIf, data));
/** Whether the answers given lock a field. */
export const lockedNow = (f: Field, data: Data) => !!f.lock?.rules?.length && evalCond(f.lock, data);
const leftOut = (p: FormPage, data: Data) => !!p.skip?.rules?.length && evalCond(p.skip, data);

/** The first value a field has on the form itself ("today" for dates). */
export function fixedFirst(f: Field): unknown {
  if (f.default === undefined || f.default === "") return undefined;
  return f.default === "today" ? today()
    : f.type === "number" || f.type === "money" ? Number(f.default) : f.type === "checkbox" ? f.default === "true" : f.default;
}

/** Nothing is filled in. */
export const empty = (v: unknown) => v === undefined || v === null || v === "" || (Array.isArray(v) && !v.length);
/** A question that must be answered and is not: spaces are no answer, and where the answers lock it nobody can type one. */
export const missing = (f: Field, v: unknown, all: Data) => !!f.required && (empty(v) || (typeof v === "string" && !v.trim())) && !lockedNow(f, all);
/** A result outside its limits that the case has already: nothing here has changed it, so nobody here is asked about it. */
export const stood = (f: Field, v: unknown, above?: Data) => !!f.calc?.trim() && v !== undefined && above?.[f.key] === v;

/** What stands where a question does not apply: what the case holds, else what the field begins with. */
const instead = (f: Field, above: Data): unknown => above[f.key] ?? (f.first ? firstOf(f, undefined, above) : fixedFirst(f)) ?? (f.type === "table" ? startRows(f) : undefined);

const WORDS = /"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|[.#]?[A-Za-z_]\w*|\d\w*/g;
/** The case with the answers over it, everything worked out. A result whose parts were emptied is gone, though the case still has it: like on the server (formcalc.go). */
function worked(fields: Field[], data: Data, above: Data): Data {
  const out = computeForm(fields, data, above);
  const all: Data = { ...above, ...out };
  for (const f of fields)
    if (f.calc?.trim() && out[f.key] == null && above[f.key] != null && (f.calc.match(WORDS) ?? []).some((w) => w !== f.key && above[w] != null)) delete all[f.key];
  return all;
}

/** The case and the answers as conditions see them. */
export function judged(fields: Field[], data: Data, above: Data = {}, pages?: FormPage[]): Data {
  const bound = new Set((pages ?? []).filter((p) => p.skip?.rules?.length).map((p) => p.key));
  const open = fields.filter((f) => !still(f) && (f.show || f.visibleIf || f.lock?.rules?.length || (f.page && bound.has(f.page))));
  if (!open.length) return worked(fields, data, above);
  const off = new Set<string>();
  let mine = data;
  const most = Math.min(fields.length, 100) + 1; // so many questions may hang on each other one after the other
  for (let round = 0; round <= most + fields.length; round++) {
    const all = worked(fields, mine, above);
    const out = new Set((pages ?? []).filter((p) => leftOut(p, all)).map((p) => p.key));
    let changed = false;
    for (const f of open) {
      const now = (!!f.page && out.has(f.page)) || !isShown(f, all) || lockedNow(f, all);
      if (now === off.has(f.key) || (!now && round > most)) continue; // two that switch each other on and off end up off
      changed = true;
      if (now) off.add(f.key); else off.delete(f.key);
      const v = now ? instead(f, above) : data[f.key];
      mine = { ...mine, [f.key]: v };
      if (v === undefined) delete mine[f.key];
      all[f.key] = v === undefined ? above[f.key] : v;
    }
    if (!changed) return all;
  }
  return worked(fields, mine, above);
}
