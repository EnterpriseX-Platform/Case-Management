// Data sets of an app: tables that other systems read (OData, CSV, JSON) and,
// when a second person approved, everybody (backend internal/app/datasets.go).
import type { Rule } from "@lowcode/dashboards/model";
import { amountText } from "@lowcode/core/numbers";
import { t } from "./i18n.ts";
import type { Text } from "@lowcode/core/text";

export type Open = { title: Text; about: Text; licence: string; columns: string[]; least: number };
export type Dataset = { key: string; name: string; about?: string; process: string; table?: string; columns: { field: string; label: string }[]; where?: Rule[]; roles?: string[]; open?: Open };
export type DataCol = { field: string; name: string; label: string; kind: string; /** a number that is an amount */ money?: boolean };
export type Rows = { cols: DataCol[]; rows: unknown[][]; note?: string };
export type OpenTable = Rows & { app: string; appId?: string; key: string; title: Text; about: Text; licence: string; appName: Text; at: string; total: number; hidden: boolean; least: number };
export type OpenState = { key: string; name: string; state: "wait" | "open"; by?: string; at?: string; mayApprove: boolean; mayEnd: boolean };

export const LICENCES: { value: string; label: string; url: string }[] = [
  { value: "dga", label: "Open Government Data of Thailand", url: "https://data.go.th/pages/terms" },
  { value: "ccby", label: "Creative Commons: name the source (CC BY 4.0)", url: "https://creativecommons.org/licenses/by/4.0/" },
  { value: "cc0", label: "No conditions (CC0)", url: "https://creativecommons.org/publicdomain/zero/1.0/" },
];
/** What every case has, beside its own data. */
export const BASE: [string, string][] = [["number", "Case number"], ["title", "Title"], ["stage", "Stage"], ["status", "Status"], ["created", "Opened on"], ["closed", "Closed on"], ["fiscalYear", "Budget year of the case"], ["organization", "Organisation of who opened it"], ["createdBy", "Opened by"]];

type Opt = { value: string; label: string };
type Name = { key: string; label: string; columns?: Name[] };
/** What a case type has to choose from. */
export type Choice = { fields: Name[]; tables: Name[] };
/** The columns a data set can have: of every case, of its data, and of the rows of the chosen table. */
export function columnsOf(c: Choice | undefined, table?: string): Opt[] {
  return [...BASE.map(([value, l]) => ({ value, label: t(l) })), ...(c?.fields ?? []).map((f) => ({ value: `data.${f.key}`, label: f.label })),
    ...((table && c?.tables.find((x) => x.key === table)?.columns) || []).map((f) => ({ value: `row.${f.key}`, label: f.label }))];
}
/** A name for the address: from English words, else data1, data2 … */
export function addressOf(name: string, taken: string[]): string {
  const words = name.toLowerCase().replace(/[^a-z0-9]+/g, "_").replace(/^[^a-z]+|_+$/g, "").slice(0, 30), free = (k: string) => !taken.some((x) => x.toLowerCase() === k);
  const base = words.length > 1 ? words : "data";
  if (words.length > 1 && free(base)) return base;
  let n = words.length > 1 ? 2 : 1;
  while (!free(base + n)) n++;
  return base + n;
}
/** Columns chosen again: those that stay keep their heading and place. */
export function withColumns(old: Dataset["columns"], fields: string[], options: Opt[]): Dataset["columns"] {
  return [...old.filter((c) => fields.includes(c.field)), ...fields.filter((f) => !old.some((c) => c.field === f)).map((f) => ({ field: f, label: options.find((o) => o.value === f)?.label ?? f }))];
}
/** Open columns that are not in the set any more go. */
export const tidy = (d: Dataset): Dataset => (d.open ? { ...d, open: { ...d.open, columns: d.open.columns.filter((f) => d.columns.some((c) => c.field === f)) } } : d);

/** A value for people: numbers with commas, amounts as everywhere, days of the language. */
export function cell(v: unknown, kind: string, locale: string, amount?: boolean): string {
  if (v === null || v === undefined) return "";
  if (amount && typeof v === "number") return amountText(v);
  if (kind === "number" && typeof v === "number") return v.toLocaleString(locale, { maximumFractionDigits: 2 });
  if ((kind === "date" || kind === "time") && typeof v === "string") return new Date(v.length === 10 ? v + "T00:00:00" : v).toLocaleDateString(locale, { dateStyle: "medium" });
  return String(v);
}
