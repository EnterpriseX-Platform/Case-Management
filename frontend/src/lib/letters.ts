// Letters written from a template with the data of a case.
import type { LetterDef } from "./api";
import { type Fill, type FillTable, slotsOf } from "@lowcode/core/template";
export { onlySlot, slotsOf } from "@lowcode/core/template";
export type { Fill };

export type LetterTable = FillTable;
export type Issued = {
  id: string; case: string; key: string; no: string; name: string; body: string; values: Record<string, string> | null; tables?: Record<string, LetterTable>;
  public?: boolean; test?: boolean; /** it issued itself when a step ended */ auto?: boolean; /** why another one was issued */ reason?: string; /** the heading: the organisation, then the app */ office?: string; app?: string; code?: string; by: string; byName?: string; at: string; ended?: string; why?: string; mayEnd?: boolean; /** address of the page that checks the code */ check?: string;
};
export type CaseLetters = { issued: Issued[]; offer: { key: string; name: string; missing?: string[]; /** one that counts was issued already */ again?: boolean }[]; sealed?: boolean };
export type LetterCheck = { no: string; name: string; office: string; at: string; ended?: string; shows: { key?: string; label: string; value: string }[] };

/** Places every template may use besides the data of the case. */
export const OWN_SLOTS: [string, string][] = [
  ["case.number", "Case no."], ["case.title", "Case title"], ["case.created", "Day the case was opened"], ["letter.no", "Number of the letter"],
  ["letter.date", "Day of the letter"], ["letter.by", "Name of who issues it"], ["org.name", "Name of the organisation"],
];


/** Shows a template with the names of its places in them. */
export function sampleFill(l: LetterDef, label: (k: string) => string, table: (k: string) => string[] | undefined): Fill {
  const values: Fill["values"] = {}, tables: NonNullable<Fill["tables"]> = {};
  for (const k of slotsOf(l.body)) {
    values[k] = `‹${label(k)}›`;
    const head = table(k);
    if (head) tables[k] = { head, num: head.map(() => false), rows: [head.map(() => "…")] };
  }
  return { values, tables };
}

/** A code in groups, easier to read out and to type. */
export const spaced = (code: string) => code.replace(/(.{4})(?=.)/g, "$1-");
