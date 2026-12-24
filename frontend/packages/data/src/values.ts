// Values on their way between a system outside, the page and a form. Numbers
// stay text all the way: one in a browser loses digits after the fifteenth.
import { dt, fieldValue } from "@lowcode/core/format";
import { locale, t } from "@lowcode/core/i18n";
import { boxText } from "@lowcode/core/numbers";
import { tx } from "@lowcode/core/text";
import type { Field } from "@lowcode/core/types";
import type { Cell, Column, Input, Op, Row, Table } from "./types";

export type Data = Record<string, unknown>;
export type Cells = Record<string, Cell>;

const isNumber = (c: Pick<Column, "type">) => c.type === "number" || c.type === "money";
const none = (v: unknown) => v === undefined || v === null || v === "";
const digits = (v: string) => v.replace(/\D/g, "").length;
const NUMBER = /^([+-]?)(\d*)(?:\.(\d*))?$/;

/** A number in text as people read it, digit for digit: nothing is rounded. */
export function numberWords(v: string, c: Pick<Column, "type" | "decimals">): string {
  const m = NUMBER.exec(v.trim());
  if (!m || !(m[2] || m[3])) return v;
  let part = m[3] ?? "";
  const least = c.decimals ?? (c.type === "money" && /[1-9]/.test(part) ? 2 : 0);
  if (c.decimals === undefined || c.decimals === null || part.length > c.decimals) part = part.replace(/0+$/, "");
  part = part.padEnd(least, "0");
  return (m[1] === "-" ? "-" : "") + (m[2].replace(/^0+(?=\d)/, "") || "0").replace(/\B(?=(\d{3})+$)/g, ",") + (part ? `.${part}` : "");
}
/** The same number is the same text. */
function plainNumber(v: string): string {
  const m = NUMBER.exec(v.trim());
  if (!m) return v;
  const whole = m[2].replace(/^0+/, "") || "0", part = (m[3] ?? "").replace(/0+$/, "");
  return (m[1] === "-" && (whole !== "0" || part) ? "-" : "") + whole + (part ? `.${part}` : "");
}

/** A time without a zone is shown exactly as it stands there. */
function timeWords(v: string, zone?: boolean): string {
  if (zone) return dt(v);
  const d = new Date(`${v.replace(" ", "T").replace(/(Z|[+-]\d{2}:?\d{2})$/, "")}Z`);
  return isNaN(d.getTime()) ? v : d.toLocaleString(locale(), { dateStyle: "medium", timeStyle: "short", timeZone: "UTC" });
}

/** A value in words; "" when there is none. */
export function cellText(c: Column, v: Cell | undefined): string {
  if (none(v)) return "";
  if (typeof v === "boolean") return t(v ? "Yes" : "No");
  const s = String(v);
  if (isNumber(c)) return numberWords(s, c) + (c.unit ? ` ${c.unit}` : "");
  if (c.type === "date") return fieldValue(s, { type: "date" });
  if (c.type === "time") return timeWords(s, c.zone);
  if (c.type === "choice") return tx(c.options?.find((o) => o.value === s)?.label) || s;
  return s;
}
export const headingOf = (c: Column) => tx(c.label) || c.key;

/** Whether two values of a column are the same: 1250.5 is 1250.50, and no value is an empty text. */
export function sameCell(c: Pick<Column, "type" | "zone">, a: Cell | undefined, b: Cell | undefined): boolean {
  if (none(a) || none(b)) return none(a) && none(b);
  if (isNumber(c)) return plainNumber(String(a)) === plainNumber(String(b));
  if (c.type === "time" && c.zone) { const x = Date.parse(String(a)), y = Date.parse(String(b)); if (!isNaN(x) && !isNaN(y)) return x === y; }
  return a === b;
}

const two = (n: number) => String(n).padStart(2, "0");
/** Written as text in the form: more digits than a number field keeps, or a day with a time. */
const asText = (c: Column, v?: Cell) => c.type === "time" || (isNumber(c) && (!!c.exact || (typeof v === "string" && digits(v) > 15)));

/** A value as the form holds it. */
export function toForm(c: Column, v: Cell | undefined): unknown {
  if (none(v)) return undefined;
  if (c.type === "yesno") return String(v);
  const s = String(v);
  if (c.type === "time") {
    if (!c.zone) return s.replace("T", " ").replace(/(:\d{2}):00(\.0+)?$/, "$1");
    const d = new Date(s);
    return isNaN(d.getTime()) ? s : `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())} ${two(d.getHours())}:${two(d.getMinutes())}${d.getSeconds() ? `:${two(d.getSeconds())}` : ""}`;
  }
  if (isNumber(c)) return asText(c, v) ? numberWords(s, { type: "number", decimals: c.decimals }) : Number(s);
  return s;
}

/** What the form holds as a value to send; null when it is empty. */
export function fromForm(c: Column, v: unknown): Cell {
  if (none(v)) return null;
  if (c.type === "yesno") return v === true || v === "true";
  if (typeof v === "number") return boxText(v).replace(/,/g, "");
  const s = String(v);
  if (isNumber(c)) return s.replace(/[๐-๙]/g, (x) => String(x.charCodeAt(0) - 0xe50)).replace(/[,\s]/g, "").replace(/^\+/, "");
  if (c.type !== "time") return s;
  const full = s.trim().replace(" ", "T").replace(/^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2})$/, "$1:00");
  if (!c.zone) return full;
  const d = new Date(full);
  if (isNaN(d.getTime())) return s;
  const off = -d.getTimezoneOffset(), at = Math.abs(off);
  return `${full}${off < 0 ? "-" : "+"}${two(Math.floor(at / 60))}:${two(at % 60)}`;
}

/** The whole form as it begins. */
export const formOf = (cols: Column[], cells: Cells = {}): Data => Object.fromEntries(cols.map((c) => [c.key, toForm(c, cells[c.key])]));

/** What was changed since the record was opened; of a new record everything that was filled in. A value nobody touched is never sent. */
export function changedIn(cols: Column[], cells: Cells | undefined, data: Data): Cells {
  const out: Cells = {};
  for (const c of cols) {
    const now = data[c.key], was = toForm(c, cells?.[c.key]);
    if (none(now) ? none(was) : now === was) continue;
    out[c.key] = fromForm(c, now);
  }
  return out;
}

const TIME = "\\d{4}-\\d{2}-\\d{2} \\d{2}:\\d{2}(:\\d{2}(\\.\\d+)?)?";
/** One question of the form. */
export function fieldOf(c: Column, i: Input, v?: Cell): Field {
  const f: Field = { key: c.key, label: headingOf(c), type: "text", required: i.needed || undefined, help: tx(i.help) || undefined, width: 6 };
  const num = (x?: string) => (x && !isNaN(Number(x)) ? Number(x) : undefined);
  if (asText(c, v)) return c.type === "time"
    ? { ...f, pattern: TIME, message: t("This is not a date with a time"), help: f.help ?? "2026-12-31 14:30" }
    : { ...f, pattern: `[+-]?[\\d,]*(\\.\\d*)?`, message: t("Must be a number"), label: c.unit ? `${f.label} (${c.unit})` : f.label };
  switch (c.type) {
    case "number": case "money": return { ...f, type: c.type, decimals: c.decimals ?? undefined, unit: c.unit || undefined, min: num(i.min), max: num(i.max) };
    case "date": return { ...f, type: "date", notBefore: i.min || undefined, notAfter: i.max || undefined };
    // a box to tick cannot say that nothing was answered
    case "yesno": return { ...f, type: i.needed ? "radio" : "select", options: [{ value: "true", label: t("Yes") }, { value: "false", label: t("No") }] };
    case "choice": return { ...f, type: "select", options: (c.options ?? []).map((o) => ({ value: o.value, label: tx(o.label) || o.value })) };
    default: return typeof v === "string" && v.includes("\n") || (c.max ?? 0) > 200 ? { ...f, type: "textarea", width: 12, maxLen: c.max || undefined } : { ...f, maxLen: c.max || undefined };
  }
}

/** What stands on the page of a record, in its order: questions where the person may write, else the value. */
export function layOut(table: Table, shown: string[], write: Op | undefined, row: Row | undefined, preview = false): { fields: Field[]; inputs: Column[]; fixed: Data } {
  const col = (k: string) => table.columns.find((c) => c.key === k), asks = write?.inputs ?? [];
  const keys = [...shown, ...asks.map((i) => i.column).filter((k) => !shown.includes(k))], fields: Field[] = [], inputs: Column[] = [], fixed: Data = {};
  for (const k of keys) {
    const c = col(k), i = asks.find((x) => x.column === k), hidden = preview && !!c?.personal && !!row;
    if (!c) continue;
    if (i && !hidden) { inputs.push(c); fields.push(fieldOf(c, i, row?.cells[k])); continue; }
    if (!row || (!hidden && row.cells[k] === undefined)) continue; // the person may not see it
    fields.push({ key: k, label: headingOf(c), type: "display", width: 6 });
    fixed[k] = hidden ? t("not shown in a preview") : cellText(c, row.cells[k]) || "-";
  }
  return { fields, inputs, fixed };
}
