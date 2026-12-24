// A report written as a document: its blocks, the questions asked when it is
// run and the figures its texts hold (backend internal/app/reportdoc.go).
import { limitTo, type Measure, type Widget } from "@lowcode/dashboards/model";
import type { ReportTemplate } from "./model.ts";

export type Signer = { role?: string; name?: string; post?: string };
export type Block = { id: string; type: "heading" | "text" | "data" | "break" | "sign"; text?: string; data?: Widget; /** the answers do not change it */ free?: boolean; sign?: Signer[] };
export type Value = { id: string; measure: Measure };
export type Ask = { kind: "year" | "org" | "status"; default?: string; ofCase?: boolean; fields?: Record<string, string> };
export type Head = { picture?: string; bare?: boolean; org?: string; unit?: string };

/** What the server worked out, in words. */
export type DocTable = { head: string[]; num: boolean[]; rows: string[][]; cases?: string[] };
export type DocChart = { kind: "bars" | "lines" | "names"; labels: string[]; series: { name: string; values: (number | null)[]; earlier?: boolean; goal?: boolean; percent?: boolean; /** amounts */ money?: boolean }[] };
export type DocBlock = { id: string; type: string; title?: string; text?: string; figures?: { label: string; value: string; below?: string }[]; chart?: DocChart; table?: DocTable; sign?: Signer[]; note?: string; err?: string };
export type ReportDoc = {
  id?: string; name: string; lang: string; wide?: boolean; period: string; asked: { key?: string; label: string; value: string }[]; answers: Record<string, string>;
  head?: { picture?: string; org?: string; unit?: string }; values: Record<string, string>; blocks: DocBlock[]; at: string;
};

export const newId = () => Math.random().toString(36).slice(2, 10);

/** The parts one can put in, in the order people write a report. */
export const PARTS: { value: string; label: string }[] = [
  { value: "heading", label: "Section heading" }, { value: "text", label: "Text with live values" }, { value: "figures", label: "Key figures" }, { value: "chart", label: "Chart" },
  { value: "pivot", label: "Summary table" }, { value: "cases", label: "Table of cases" }, { value: "sign", label: "Places to sign" }, { value: "break", label: "Start a new page" },
];
/** Which of them a block is. */
export const partOf = (b: Block) => (b.type === "data" ? (b.data?.type === "chart" && b.data.chart === "table" ? "pivot" : b.data?.type ?? "") : b.type);

export function newBlock(part: string, t: (s: string) => string, process?: string): Block {
  const id = newId(), about = process ? { process } : {}, count: Measure = { label: t("Number of cases"), agg: "count" };
  const data = (w: Partial<Widget>): Block => ({ id, type: "data", data: { type: part, title: "", w: 12, ...about, ...w } });
  switch (part) {
    case "heading": return { id, type: "heading", text: "" };
    case "text": return { id, type: "text", text: "" };
    case "break": return { id, type: "break" };
    case "sign": return { id, type: "sign", sign: [{ role: t("Prepared by (signature)") }, { role: t("Approved by (signature)") }] };
    case "figures": return data({ measures: [count] });
    case "chart": return data({ groupBy: "created.month", chart: "bars", measures: [count] });
    case "pivot": return data({ type: "chart", chart: "table", groupBy: "stage", measures: [count] });
    default: return data({ columns: ["stage", "status"], limit: 200 });
  }
}

/** Moves the block at `from` to before the one at `to`. */
export function moveBlock(bs: Block[], from: number, to: number): Block[] {
  if (from === to || from + 1 === to || !bs[from]) return bs;
  const out = bs.slice(), [x] = out.splice(from, 1);
  out.splice(to > from ? to - 1 : to, 0, x);
  return out;
}

/** The case types a report is about; "" stands for all of them. */
export function typesOf(r: Pick<ReportTemplate, "blocks" | "values">): string[] {
  const of = (w?: Widget) => (!w ? [] : w.process ? [w.process] : (w.measures ?? []).filter((m) => m.agg !== "calc").map((m) => m.process ?? "").concat(w.measures?.length ? [] : [""]));
  return Array.from(new Set([...(r.blocks ?? []).flatMap((b) => of(b.data)), ...(r.values ?? []).map((v) => v.measure.process ?? "")]));
}

type Subject = { key: string; fields: { key: string; type: string }[] };
/** The question about the organisation needs to know which field of each case type holds it: the first there is, unless somebody chose another. */
export function withOrgFields(r: ReportTemplate, subjects: Subject[]): ReportTemplate {
  const ask = r.ask?.find((a) => a.kind === "org");
  if (!ask) return r;
  const types = typesOf(r), used = types.includes("") ? subjects.map((s) => s.key) : types;
  const fields: Record<string, string> = {};
  for (const k of used) {
    const s = subjects.find((x) => x.key === k), have = ask.fields?.[k];
    const f = s?.fields.some((x) => x.key === have) || !s ? have : s.fields.find((x) => x.type === "org")?.key;
    if (f) fields[k] = f;
  }
  if (JSON.stringify(fields) === JSON.stringify(ask.fields ?? {})) return r;
  return { ...r, ask: r.ask!.map((a) => (a === ask ? { ...a, fields } : a)) };
}

/** Places every text may have besides its own figures. */
export const PLACES: [string, string][] = [["period", "Period of the report"], ["year", "Budget year"], ["organisation", "Organisation chosen"], ["status", "Status chosen"], ["today", "Day it is made"], ["by", "Who makes it"], ["office", "Name of our organisation"]];
/** What every case has, for a report made of one case. */
export const CASE_PLACES: [string, string][] = [["case.number", "Case no."], ["case.title", "Title of a case"], ["case.organisation", "Organisation"], ["case.stage", "Stage"], ["case.status", "Status"], ["case.created", "Opened"], ["case.by", "Opened by"]];

/** A name for the next figure that no text uses yet. */
export function nextValue(r: ReportTemplate): string {
  const texts = (r.blocks ?? []).map((b) => b.text ?? "").join(" ");
  let n = 1;
  while (r.values?.some((v) => v.id === "v" + n) || texts.includes(`{{v${n}}}`)) n++;
  return "v" + n;
}

/** Figures no text holds any more are not worked out. */
export function withoutUnused(r: ReportTemplate): ReportTemplate {
  const texts = (r.blocks ?? []).map((b) => b.text ?? "").join(" ");
  const values = (r.values ?? []).filter((v) => new RegExp(`\\{\\{\\s*${v.id}\\s*\\}\\}`).test(texts));
  return values.length === (r.values ?? []).length ? r : { ...r, values: values.length ? values : undefined };
}

/** The budget year of a day; it starts on 1 October. */
export const budgetYear = (d: Date) => d.getFullYear() + (d.getMonth() >= 9 ? 1 : 0);

/** The first draft of a report about some case types: it already says something. */
export function starterReport(name: string, types: { key: string; name: string }[], t: (s: string) => string): ReportTemplate {
  const one = types.length === 1 ? types[0].key : undefined, about = types.length ? types : [undefined];
  const count = (label: string, process?: string, status?: string): Measure => ({ label, agg: "count", ...(process ? { process } : {}), ...(status ? { where: [{ field: "status", op: "eq", value: status }] } : {}) });
  const several = types.length > 1, named = (x: string, p?: { name: string }) => (several ? `${p!.name}: ${t(x)}` : t(x));
  return {
    name, kind: "document", columns: [], head: {}, ask: [{ kind: "year" }], values: [{ id: "v1", measure: { ...count(t("Number of cases"), one) } }],
    blocks: [
      { id: newId(), type: "text", text: t("In this period there were {{v1}} cases.") },
      { id: newId(), type: "data", data: { type: "figures", title: t("Key figures"), w: 12, ...(one ? { process: one } : {}), measures: about.flatMap((p) => [count(named("Opened", p), several ? p!.key : undefined), count(named("Closed", p), several ? p!.key : undefined, "completed")]) } },
      ...about.map((p): Block => ({ id: newId(), type: "data", data: { type: "chart", title: named("Opened per month", p), w: 12, groupBy: "created.month", chart: "bars", ...(p ? limitTo({ type: "chart", title: "", w: 12 }, p.key) : {}), measures: [count(t("Number of cases"))] } })),
      { id: newId(), type: "sign", sign: [{ role: t("Prepared by (signature)") }] },
    ],
  };
}

/** What people see, and what of it the draft changes. */
export const draftOf = (r: ReportTemplate): ReportTemplate => ({ ...(r.draft ?? r), id: r.id, kind: "document", draft: undefined });
