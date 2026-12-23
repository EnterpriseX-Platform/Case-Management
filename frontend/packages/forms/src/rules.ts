// The rules across fields of a case type, checked while the form is filled
// in. The server checks them again when the form is sent.
import type { DataRuleDef, Field } from "@lowcode/core/types";
import { evaluate } from "@lowcode/core/expr";
import { still } from "./formcalc.ts";

/** The names an expression asks for, without the texts in it. */
export const namesIn = (x: string) => new Set(x.replace(/"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'/g, "").match(/[A-Za-z_]\w*/g) ?? []);

/**
 * What is broken, by field: the message stands at the last field of the form
 * the rule names, the one filled in last. A rule about nothing on this form,
 * or about values not there yet, says nothing here.
 */
export function brokenRules(rules: DataRuleDef[] | undefined, fields: Field[], data: Record<string, unknown>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const r of rules ?? []) {
    try {
      if (r.when && evaluate(r.when, data) !== true) continue;
      if (evaluate(r.check, data) !== false) continue;
    } catch { continue; }
    const names = namesIn(r.check);
    const on = fields.filter((f) => names.has(f.key) && f.type !== "section" && f.type !== "note");
    const at = on.filter((f) => !still(f)).at(-1) ?? on.at(-1);
    if (at && !out[at.key]) out[at.key] = r.message;
  }
  return out;
}
