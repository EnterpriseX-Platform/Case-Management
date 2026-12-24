// Numbers of a form: how many decimals they have and what they count. The
// same rounding is done on the server (backend/internal/app/formnum.go).
import { locale } from "./i18n.ts";

type NumberField = { type?: string; decimals?: number; unit?: string; label?: string };
export const isNumber = (f: { type?: string }) => f.type === "number" || f.type === "money";
const decimalsOf = (f: NumberField) => (isNumber(f) && Number.isInteger(f.decimals) && f.decimals! >= 0 && f.decimals! <= 6 ? f.decimals : undefined);

/** Half away from zero, by the 15 digits people can rely on (1.005 is a little less in the computer). */
export function roundTo(v: number, decimals: number): number {
  const p = 10 ** decimals, x = Math.abs(v) * p;
  if (!(x < 2 ** 52)) return v; // it has no more decimals
  return (Math.sign(v) * Math.floor((x < 1e14 ? Number(x.toPrecision(15)) : x) + 0.5)) / p || 0;
}
/** A number that was worked out, without the noise of the computer: 0.1 + 0.2 is 0.3 when it is compared with a limit. The server does the same (backend/internal/app/formnum.go, steady). */
export const steady = (v: number): number => (Math.abs(v) < 1e13 ? Number(v.toPrecision(15)) || 0 : v);
/** A value of this field with no more decimals than it may have. */
export const rounded = (f: NumberField, v: unknown) => { const d = decimalsOf(f); return d !== undefined && typeof v === "number" ? roundTo(v, d) : v; };
/** A number that was worked out for this field: with its decimals, or else as exact as it can be relied on. */
export const workedOut = (f: NumberField, v: number): number => { const d = decimalsOf(f); return d !== undefined ? roundTo(v, d) : steady(v); };

/** A number as it is read, without its unit; undefined when the field leaves that open. */
export function numberText(f: NumberField, v: unknown): string | undefined {
  const d = decimalsOf(f), n = Number(v);
  return d === undefined || !Number.isFinite(n) ? undefined : roundTo(n, d).toLocaleString(locale(), { minimumFractionDigits: d, maximumFractionDigits: d });
}
/** An amount of money: with both digits of the satang or none, 1,234 or 1,234.50. The server does the same (backend/pkg/report/money.go). */
export function amountText(n: number): string {
  const x = roundTo(n, 2), d = Number.isInteger(x) ? 0 : 2;
  return x.toLocaleString(locale(), { minimumFractionDigits: d, maximumFractionDigits: d });
}
/** The total of a column. */
export const totalText = (f: NumberField, n: number) => numberText(f, n) ?? (f.type === "money" ? amountText(n) : n.toLocaleString(locale(), { maximumFractionDigits: 6 }));
export const unitOf = (f: NumberField) => (isNumber(f) ? f.unit : undefined);
/** The heading of a column: the unit stands there once. */
export const headOf = (f: NumberField) => (unitOf(f) ? `${f.label} (${f.unit})` : f.label ?? "");

/** What a person typed into a number: with separators, and the value it is. Anything that is no number stays as typed. */
export function typed(raw: string, decimals?: number): { text: string; value: number | string | undefined } {
  let s = raw.replace(/[๐-๙]/g, (c) => String(c.charCodeAt(0) - 0xe50)).replace(/[,\s]/g, "");
  if (s === "") return { text: "", value: undefined };
  const m = /^(-?)(\d*)(\.?)(\d*)$/.exec(s);
  if (!m) return { text: raw, value: isNaN(Number(s)) ? raw : Number(s) };
  const dot = decimals === 0 ? "" : m[3], frac = m[4].slice(0, decimals ?? undefined);
  s = m[1] + m[2] + dot + frac;
  const whole = m[2].replace(/^0+(?=\d)/, "").replace(/\B(?=(\d{3})+$)/g, ",");
  return { text: m[1] + whole + dot + frac, value: m[2] || frac ? Number(s) : s };
}
/** The value as it stands in the box when nobody is typing. */
export function boxText(v: unknown, decimals?: number): string {
  if (typeof v !== "number") return v === undefined || v === null ? "" : String(v);
  const [w, frac = ""] = (decimals === undefined ? plain(v) : roundTo(v, decimals).toFixed(decimals)).split(".");
  return w.replace(/\B(?=(\d{3})+$)/g, ",") + (frac ? `.${frac}` : "");
}
const plain = (v: number) => (/e/.test(String(v)) ? v.toLocaleString("en-US", { useGrouping: false, maximumFractionDigits: 20 }) : String(v));
