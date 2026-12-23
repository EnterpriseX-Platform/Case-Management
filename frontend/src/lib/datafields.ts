// Case data as fields of a form, and what builders can ask about.
import type { CaseModel, DataFieldDef, Field, Form } from "./api";
import { t } from "./i18n.ts";

// columns are kept with the type names of case data and edited with those of forms
const TO_FORM: Record<string, string> = { longtext: "textarea", boolean: "checkbox", enum: "select", list: "table" };
const TO_DATA: Record<string, string> = Object.fromEntries(Object.entries(TO_FORM).map(([a, b]) => [b, a]));
export const formColumns = (cs?: DataFieldDef[]): Field[] => (cs ?? []).map(({ columns, ...c }) => ({ ...c, type: TO_FORM[c.type] ?? c.type, ...(columns?.length ? { columns: formColumns(columns) } : {}) }) as Field);
export const dataColumns = (cs: Field[]): DataFieldDef[] => cs.map(({ columns, ...c }) => ({ ...c, type: TO_DATA[c.type] ?? c.type, ...(columns ? { columns: dataColumns(columns) } : {}) }) as DataFieldDef);

const CONTROL: Record<string, string> = { text: "text", longtext: "textarea", number: "number", money: "money", date: "date",
  boolean: "checkbox", enum: "select", list: "multiselect", user: "user", org: "org", reference: "text" };

/** The form field for a field of the case: a table with its columns, a calculated value that moves while filling in. */
export function fieldFromData(d: DataFieldDef): Field {
  const table = !!d.columns?.length;
  return {
    key: d.key, label: d.label, type: table ? "table" : CONTROL[d.type] ?? "text", width: table ? 12 : 6, columns: table ? formColumns(d.columns) : undefined,
    required: d.required && !d.requiredIn?.length && !d.calc ? true : undefined, options: d.options?.length ? d.options : undefined, help: d.help || undefined,
    min: d.min, max: d.max, calc: d.calc || undefined, readOnly: undefined,
  };
}

export type PickField = { value: string; label: string; type: string; options?: { value: string; label: string }[]; columns?: { key: string; label: string; type: string }[] };

/** Everything a condition can ask about: the case data, then what the forms add to it. */
export function pickFields(model?: Pick<CaseModel, "data"> | null, forms: (Form | undefined)[] = [], extra: PickField[] = []): PickField[] {
  const out = new Map<string, PickField>();
  const cols = (cs?: { key: string; label: string; type: string }[]) => (cs?.length ? cs.map((c) => ({ key: c.key, label: c.label, type: c.type })) : undefined);
  const add = (x: PickField) => {
    if (!x.value) return;
    const o = out.get(x.value);
    const columns = [...(o?.columns ?? []), ...(x.columns ?? []).filter((c) => !o?.columns?.some((y) => y.key === c.key))];
    out.set(x.value, o ? { ...o, options: o.options?.length ? o.options : x.options, columns: columns.length ? columns : undefined, type: o.type === "list" && columns.length ? "table" : o.type } : x);
  };
  for (const f of model?.data ?? []) add({ value: f.key, label: f.label || f.key, type: f.type === "list" && f.columns?.length ? "table" : f.type, options: f.options, columns: cols(f.columns) });
  for (const fm of forms) for (const f of fm?.schema.fields ?? [])
    if (!["section", "display", "file"].includes(f.type)) add({ value: f.key, label: f.label || f.key, type: f.type, options: f.options, columns: cols(f.columns) });
  extra.forEach(add);
  // a table is asked about by its totals and by how many rows it has
  return [...out.values()].flatMap((f) => (f.type === "table" ? [
    { value: `count:${f.value}`, label: `${f.label}: ${t("number of rows")}`, type: "number" },
    ...(f.columns ?? []).filter((c) => ["number", "money"].includes(c.type)).map((c) => ({ value: `sum:${f.value}.${c.key}`, label: `${f.label}: ${t("total of")} ${c.label}`, type: "number" })),
  ] : [f]));
}

type Opt = { value: string; label: string };
const opt = (f: { key: string; label: string }): Opt => ({ value: f.key, label: f.label || f.key });

/** Fields that name people: a person, or a table with a person in each row. */
export function peopleFields(model?: Pick<CaseModel, "data"> | null, forms: (Form | undefined)[] = []): (Opt & { column?: string })[] {
  const all = [...(model?.data ?? []), ...forms.flatMap((f) => f?.schema.fields ?? [])];
  return all.filter((f, i) => all.findIndex((x) => x.key === f.key) === i && (f.type === "user" || f.columns?.some((c) => c.type === "user"))).map((f) => ({ ...opt(f), column: f.type === "user" ? undefined : f.columns?.find((c) => c.type === "user")?.key }));
}
/** The numbers of the case itself: an amount that decides must be in the case data. */
export const amountFields = (model?: Pick<CaseModel, "data"> | null): Opt[] => (model?.data ?? []).filter((f) => f.type === "number" || f.type === "money").map(opt);
/** Fields with several items: work or sub-cases can be opened for each. */
export const rowFields = (model?: Pick<CaseModel, "data"> | null, tablesOnly = false): Opt[] =>
  (model?.data ?? []).filter((f) => f.type === "list" && (!tablesOnly || !!f.columns?.length)).map(opt);
