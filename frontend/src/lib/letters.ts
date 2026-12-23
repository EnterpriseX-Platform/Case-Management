// Letters written from a template with the data of a case.
import type { LetterDef } from "./api";

export type LetterTable = { head: string[]; num: boolean[]; rows: string[][] };
export type Issued = {
  id: string; case: string; key: string; no: string; name: string; body: string; values: Record<string, string> | null; tables?: Record<string, LetterTable>;
  public?: boolean; test?: boolean; code?: string; by: string; byName?: string; at: string; ended?: string; why?: string; mayEnd?: boolean;
};
export type CaseLetters = { issued: Issued[]; offer: { key: string; name: string; missing?: string[] }[] };
export type LetterCheck = { no: string; name: string; office: string; at: string; ended?: string; shows: { key?: string; label: string; value: string }[] };
/** What stands where a template has a place for data. */
export type Fill = { values: Record<string, string>; tables?: Record<string, LetterTable> };

/** Places every template may use besides the data of the case. */
export const OWN_SLOTS: [string, string][] = [
  ["case.number", "Case no."], ["case.title", "Case title"], ["case.created", "Day the case was opened"], ["letter.no", "Number of the letter"],
  ["letter.date", "Day of the letter"], ["letter.by", "Name of who issues it"], ["org.name", "Name of the organisation"],
];

export const slotsOf = (body: string) => [...new Set([...body.matchAll(/\{\{\s*([\w.-]+)\s*\}\}/g)].map((m) => m[1]))];
/** The one place a line consists of, for a table that stands by itself. */
export const onlySlot = (text: string) => /^\s*\{\{\s*([\w.-]+)\s*\}\}\s*$/.exec(text)?.[1];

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
