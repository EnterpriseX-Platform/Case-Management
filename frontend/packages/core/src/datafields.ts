// Case data as fields of a form, and what builders can ask about.
import type { DataModel, DataFieldDef, Field, Form } from "./types";
import { t } from "./i18n.ts";

// columns are kept with the type names of case data and edited with those of forms
const TO_FORM: Record<string, string> = { longtext: "textarea", boolean: "checkbox", enum: "select", list: "table" };
const TO_DATA: Record<string, string> = Object.fromEntries(Object.entries(TO_FORM).map(([a, b]) => [b, a]));
export const formColumns = (cs?: DataFieldDef[]): Field[] => (cs ?? []).map(({ columns, ...c }) => ({ ...c, type: TO_FORM[c.type] ?? c.type, ...(columns?.length ? { columns: formColumns(columns) } : {}) }) as Field);
export const dataColumns = (cs: Field[]): DataFieldDef[] => cs.map(({ columns, ...c }) => ({ ...c, type: TO_DATA[c.type] ?? c.type, ...(columns ? { columns: dataColumns(columns) } : {}) }) as DataFieldDef);

const CONTROL: Record<string, string> = { text: "text", longtext: "textarea", number: "number", money: "money", date: "date",
  boolean: "checkbox", enum: "select", list: "multiselect", user: "user", org: "org", reference: "text", file: "file" };

/** The form field for a field of the case: a table with its columns, a calculated value that moves while filling in. */
export function fieldFromData(d: DataFieldDef): Field {
  const table = !!d.columns?.length;
  return {
    key: d.key, same: true, label: d.label, type: table ? "table" : CONTROL[d.type] ?? "text", width: table ? 12 : 6, columns: table ? formColumns(d.columns) : undefined, rowNo: d.rowNo, groupBy: d.groupBy,
    required: d.required && !d.requiredIn?.length && !d.calc ? true : undefined, options: d.options?.length ? d.options : undefined, help: d.help || undefined, from: d.from, other: d.other,
    min: d.min, max: d.max, decimals: d.decimals, unit: d.unit, calc: d.calc || undefined, readOnly: undefined,
  };
}

/** Values that can stand in for each other: a long text for a short one, a choice shown as buttons. */
const ALIKE = [["text", "textarea"], ["number", "money"], ["select", "radio"], ["checkbox", "consent"]];
const alike = (a: string, b: string) => a === b || ALIKE.some((x) => x.includes(a) && x.includes(b));
/**
 * A question that from now on shows and changes this value of the case. What
 * was set on it stays: only what the value itself decides (its kind, and the
 * choices or columns that go with it) is taken over when it differs.
 */
export function linkedField(f: Field, x: Field): Field {
  const fits = alike(f.type, x.type), out: Field = { ...f, key: x.key, same: true, type: fits ? f.type : x.type };
  if (!fits) for (const k of ["calc", "default", "first", "pattern", "minLen", "maxLen", "similar", "notBefore", "notAfter", "questions", "start", "min", "max", "from", "options", "columns"] as const) delete out[k];
  if (["select", "radio", "multiselect"].includes(out.type) && (x.from || x.options?.length)) {
    out.from = x.from && { ...x.from, fill: f.from?.list === x.from.list ? f.from.fill : undefined };
    out.options = x.options; out.other = f.other ?? x.other;
  }
  if (out.type === "table" && x.columns?.length) out.columns = x.columns.map((c) => ({ ...c, ...f.columns?.find((y) => y.key === c.key && alike(y.type, c.type)) }));
  for (const k of ["min", "max", "decimals", "unit", "help", "process", "purpose", "questions"] as const) if (out[k] === undefined && x[k] !== undefined) (out as Record<string, unknown>)[k] = x[k];
  if (x.calc) out.calc = x.calc; // worked out in the case data: the server does it there
  if (out.calc) delete out.required;
  return out;
}
/** A question of another form asked or shown again here. What only that form knows, its conditions and formulas, stays there. */
export function sameField(x: Field): Field {
  const { show: _s, lock: _l, visibleIf: _v, lockIf: _i, page: _p, calc, from, copy: _c, sample: _m, notBefore, notAfter, ...rest } = structuredClone(x);
  return { ...rest, same: true, ...(calc ? { readOnly: true } : {}), ...(from ? { from: { ...from, within: undefined, fill: undefined } } : {}),
    ...(notBefore && !notBefore.startsWith("=") ? { notBefore } : {}), ...(notAfter && !notAfter.startsWith("=") ? { notAfter } : {}) };
}

export type PickField = { value: string; label: string; type: string; options?: { value: string; label: string }[]; /** the list its choices come from */ list?: string; columns?: PickColumn[]; /** a total of amounts */ money?: boolean;
  /** the total of a column: what its rows can be chosen by */ where?: PickColumn[] };
export type PickColumn = { key: string; label: string; type: string; options?: { value: string; label: string }[]; /** the list its choices come from */ list?: string };
const CHOOSE = new Set(["text", "select", "enum", "radio", "checkbox", "boolean"]);

/** Everything a condition can ask about: the case data, then what the forms add to it. */
export function pickFields(model?: Pick<DataModel, "data"> | null, forms: (Form | undefined)[] = [], extra: PickField[] = []): PickField[] {
  const out = new Map<string, PickField>();
  const cols = (cs?: (PickColumn & { from?: { list: string } })[]) => (cs?.length ? cs.map((c) => ({ key: c.key, label: c.label, type: c.type, options: c.options, list: c.from?.list ?? c.list })) : undefined);
  const add = (x: PickField) => {
    if (!x.value) return;
    const o = out.get(x.value);
    const columns = [...(o?.columns ?? []), ...(x.columns ?? []).filter((c) => !o?.columns?.some((y) => y.key === c.key))];
    out.set(x.value, o ? { ...o, options: o.options?.length ? o.options : x.options, list: o.list ?? x.list, columns: columns.length ? columns : undefined, type: o.type === "list" && columns.length ? "table" : o.type } : x);
  };
  for (const f of model?.data ?? []) add({ value: f.key, label: f.label || f.key, type: f.type === "list" && f.columns?.length ? "table" : f.type, options: f.options, list: f.from?.list, columns: cols(f.columns) });
  for (const fm of forms) for (const f of fm?.schema.fields ?? [])
    if (f.type === "score") { // asked about by its sum and its result
      add({ value: `${f.key}_score`, label: `${f.label || f.key}: ${t("score")}`, type: "number" });
      add({ value: `${f.key}_passed`, label: `${f.label || f.key}: ${t("passed")}`, type: "checkbox" });
    } else if (!["section", "note", "display", "file"].includes(f.type)) add({ value: f.key, label: f.label || f.key, type: f.type, options: f.options, list: f.from?.list, columns: cols(f.columns) });
  extra.forEach(add);
  // a table is asked about by its totals and by how many rows it has
  return [...out.values()].flatMap((f) => (f.type === "table" ? [
    { value: `count:${f.value}`, label: `${f.label}: ${t("number of rows")}`, type: "number" },
    ...(f.columns ?? []).filter((c) => ["number", "money"].includes(c.type)).map((c) => ({ value: `sum:${f.value}.${c.key}`, label: `${f.label}: ${t("total of")} ${c.label}`, type: "number", ...(c.type === "money" ? { money: true } : {}), where: f.columns!.filter((x) => CHOOSE.has(x.type)) })),
  ] : [f]));
}

type Opt = { value: string; label: string };
const opt = (f: { key: string; label: string }): Opt => ({ value: f.key, label: f.label || f.key });

/** Fields that name people: a person, or a table with a person in each row. */
export function peopleFields(model?: Pick<DataModel, "data"> | null, forms: (Form | undefined)[] = []): (Opt & { column?: string })[] {
  const all = [...(model?.data ?? []), ...forms.flatMap((f) => f?.schema.fields ?? [])];
  return all.filter((f, i) => all.findIndex((x) => x.key === f.key) === i && (f.type === "user" || f.columns?.some((c) => c.type === "user"))).map((f) => ({ ...opt(f), column: f.type === "user" ? undefined : f.columns?.find((c) => c.type === "user")?.key }));
}
/** The numbers of the case itself: an amount that decides must be in the case data. */
export const amountFields = (model?: Pick<DataModel, "data"> | null): Opt[] => (model?.data ?? []).filter((f) => f.type === "number" || f.type === "money").map(opt);
/** Fields with several items: work or sub-cases can be opened for each. */
export const rowFields = (model?: Pick<DataModel, "data"> | null, tablesOnly = false): Opt[] =>
  (model?.data ?? []).filter((f) => f.type === "list" && (!tablesOnly || !!f.columns?.length)).map(opt);
