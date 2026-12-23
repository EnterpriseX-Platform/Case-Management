// Case numbers built from parts: what they look like, and what is wrong with
// a row of parts. The server checks the same (casenumber.go).
import { t } from "./i18n.ts";

export type NumberPart = { kind: "prefix" | "text" | "year" | "month" | "org" | "field" | "run"; text?: string; be?: boolean; digits?: number; field?: string; codes?: Record<string, string>; restart?: boolean };
export type NumberFormat = { parts: NumberPart[] };

export const PARTS: [NumberPart["kind"], string][] = [["prefix", "Prefix of the case type"], ["text", "Fixed text"], ["year", "Year"], ["month", "Month"], ["org", "Code of the organisation"], ["field", "An answer of the start form"], ["run", "Running number"]];
/** The numbers the case type has without a form of its own. */
export const USUAL: NumberPart[] = [{ kind: "prefix" }, { kind: "text", text: "-" }, { kind: "year", digits: 4, restart: true }, { kind: "text", text: "-" }, { kind: "run", digits: 5 }];

export const newPart = (kind: NumberPart["kind"]): NumberPart => kind === "text" ? { kind, text: "-" } : kind === "year" ? { kind, be: true, digits: 4, restart: true } : kind === "run" ? { kind, digits: 4 } : kind === "field" ? { kind, field: "" } : { kind };
/** Kinds that can stand there once more. */
export const mayAdd = (ps: NumberPart[]) => PARTS.filter(([k]) => k === "text" || k === "field" || !ps.some((p) => p.kind === k));

/** An answer as it stands in a number. */
export const numberWord = (v?: string) => (v ?? "").trim().toUpperCase().replace(/[^\p{L}\p{M}\p{Nd}.-]/gu, "").slice(0, 20) || "0";

export type Sample = { prefix: string; now: Date; org?: string; answers?: Record<string, string> };
export function example(ps: NumberPart[], s: Sample, n = 1): string {
  return ps.map((p) => {
    if (p.kind === "prefix") return s.prefix;
    if (p.kind === "text") return p.text ?? "";
    if (p.kind === "year") { const y = String(s.now.getFullYear() + (p.be ? 543 : 0)); return p.digits === 2 ? y.slice(-2) : y; }
    if (p.kind === "month") return String(s.now.getMonth() + 1).padStart(2, "0");
    if (p.kind === "org") return numberWord(s.org ?? "ORG");
    if (p.kind === "field") { const v = s.answers?.[p.field ?? ""] ?? ""; return p.codes?.[v] || numberWord(v || "ABC"); }
    return String(n).padStart(p.digits ?? 4, "0");
  }).join("");
}

const TEXT = /^[\p{L}\p{M}\p{N}/._()-]{1,20}$/u;
export function numberWrong(ps: NumberPart[]): string | undefined {
  if (ps.filter((p) => p.kind === "run").length !== 1) return t("Add a running number, so that no two cases have the same");
  for (const p of ps) {
    if (p.kind === "text" && !TEXT.test(p.text ?? "")) return t("A fixed text has 1 to 20 letters, digits or the signs - / . _ ( ) and no spaces");
    if (p.kind === "field" && !p.field) return t("Choose which answer stands in the number");
    if (p.kind === "field" && Object.values(p.codes ?? {}).some((c) => c && !TEXT.test(c))) return t("A fixed text has 1 to 20 letters, digits or the signs - / . _ ( ) and no spaces");
    if (p.kind === "month" && p.restart && !ps.some((x) => x.kind === "year")) return t("To count from 1 every month, put the year into the number too");
  }
  return undefined;
}

/** When the count starts again, in words. */
export function restartText(ps: NumberPart[]): string {
  const on = (k: string) => ps.some((p) => p.kind === k && p.restart);
  const each = [on("month") ? t("month") : on("year") ? t("year") : "", on("org") ? t("organisation") : "", on("field") ? t("answer") : ""].filter(Boolean);
  return each.length ? `${t("The count starts from 1 again for every")} ${each.join(` ${t("and")} `)}` : t("The count never starts again");
}
