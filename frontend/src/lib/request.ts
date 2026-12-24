// What stands above an answer: the amount and the leading facts of a case,
// then the forms sent in before, without what the own form shows already.
import type { DataFieldDef, Field, Schema } from "./api";

export type SentForm = { key: string; name: string; schema: Schema; sentAt?: string; sentBy?: string; /** the step that sent it */ step?: string; /** words of that step where the case holds those of a later one */ own?: Record<string, unknown> | null; /** it was sent, and its form is not there any more */ lost?: boolean };
export type HandedIn = { forms: SentForm[]; vars: Record<string, unknown> };

const has = (v: unknown) => v !== undefined && v !== null && v !== "" && !(Array.isArray(v) && !v.length);
type Fact = Pick<DataFieldDef, "key" | "label" | "type"> & Partial<DataFieldDef>;

/** The one amount to be read first, and the other facts the builder chose to lead with. */
export function leading(fields: DataFieldDef[] | null | undefined, vars: Record<string, unknown> | undefined, forms: SentForm[] = [], skip?: Set<string>): { amount?: Fact; facts: Fact[] } {
  const there = (f: Fact) => has(vars?.[f.key]) && !skip?.has(f.key), all = (fields ?? []).filter(there);
  const chosen = all.filter((f) => f.summary), cash = (f: Fact) => f.type === "money";
  // nobody chose one: an amount of the data, else the only one that was asked; a lost form has no fields
  const asked = forms.flatMap((x) => x.schema.fields ?? []).filter((f) => cash(f) && there(f)), only = new Set(asked.map((f) => f.key)).size === 1 ? asked[0] : undefined;
  const amount = chosen.find(cash) ?? all.find(cash) ?? (only as Fact | undefined);
  return { amount, facts: chosen.filter((f) => f !== amount) };
}

/** What is read of a sent form: its own words over what the case holds now. */
export const valuesOf = (f: SentForm, vars: Record<string, unknown>) => ({ ...vars, ...(f.own ?? {}) });

/**
 * What the form of this step shows anyway, so that it is not said twice. A box
 * for words that somebody else wrote is empty there: theirs stay to be read.
 */
export const shownHere = (own: Field[] | undefined, others: string[] = []) => new Set((own ?? []).filter((f) => !others.includes(f.key) || f.readOnly).map((f) => f.key));
