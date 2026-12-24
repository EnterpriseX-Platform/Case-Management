"use client";
// What a dashboard can count, and conditions chosen from lists rather than typed.
import { useState } from "react";
import { fiscal, t } from "@lowcode/core/i18n";
import { money } from "@lowcode/core/format";
import type { DataFieldDef } from "@lowcode/core/types";
import Dropdown from "./Dropdown";
import DateInput, { showDate } from "./DateInput";
export type Rule = { field: string; op: string; value?: string };
export const MOVES = "#moves";
export const STATUS = [{ value: "running", label: "In progress" }, { value: "completed", label: "Completed" }, { value: "cancelled", label: "Cancelled" }, { value: "failed", label: "Stopped by an error" }];

export type Subject = { key: string; processId?: string; name: string; stages: { value: string; label: string }[]; fields: DataFieldDef[]; /** fields whose rows can be counted */ tables?: DataFieldDef[]; /** facts about the organisation of a case, with their whole names */ facts?: DataFieldDef[] };
type Opt = { value: string; label: string };
export type DashField = { value: string; label: string; type: string; /** a number that is an amount */ money?: boolean; hint?: string; options?: { value: string; label: string }[] };

const SLA = ["On time", "Past goal", "Overdue", "No SLA"];

/** The fields of one subject, or of all of them; a field only some have says which. */
export function dashFields(subjects: Subject[], process: string | undefined, work: boolean, rows?: string): DashField[] {
  const of = process ? subjects.filter((s) => s.key === process) : subjects;
  const stages = merged(of.flatMap((s) => s.stages));
  const out: DashField[] = work ? [
    { value: "step", label: t("Step"), type: "text" }, { value: "assignee", label: t("Assignee"), type: "text" }, { value: "role", label: t("Role or queue"), type: "text" },
    { value: "sla", label: t("Deadline status"), type: "choice", options: SLA.map((x) => ({ value: x, label: t(x) })) },
    { value: "lateDays", label: t("Days late"), type: "number" }, { value: "urgency", label: t("Urgency"), type: "number" }, { value: "ageHours", label: t("Age (hours)"), type: "number" },
  ] : [{ value: "cycleDays", label: t("Days to close"), type: "number" }, { value: "ageDays", label: t("Age of open cases (days)"), type: "number" }];
  out.push(...(process ? [] : [{ value: "processKey", label: t("Case type"), type: "choice", options: subjects.map((s) => ({ value: s.key, label: s.name })) }]),
    { value: "stage", label: t("Stage"), type: "choice", options: stages },
    { value: "status", label: t("Status"), type: "choice", options: STATUS.map((o) => ({ ...o, label: t(o.label) })) },
    { value: "createdBy", label: t("Opened by"), type: "text" }, { value: "fiscalYear", label: t("Budget year of the case"), type: "choice", options: years() });
  const seen = new Map<string, { f: DataFieldDef[]; in: string[] }>();
  of.forEach((s) => s.fields.forEach((f) => { const x = seen.get(f.key); if (x) { x.in.push(s.name); x.f.push(f); } else seen.set(f.key, { f: [f], in: [s.name] }); }));
  seen.forEach(({ f: fs, in: names }) => {
    // one key can have another label and other choices in another case type
    const f = fs[0], label = Array.from(new Set(fs.map((x) => x.label))).join(" / "), options = merged(fs.flatMap((x) => (x.options ?? []) as Opt[]));
    out.push({
      value: "data." + f.key, label: f.type === "count" ? `${label}: ${t("number of rows")}` : label, type: f.type === "count" || f.type === "money" ? "number" : options.length ? "choice" : f.type, money: fs.some((x) => x.type === "money") || undefined,
      options: options.length ? options : undefined, hint: names.length < of.length ? names.join(", ") : undefined,
    });
  });
  // the ministry, type and other facts of the organisation of a case
  const facts = new Map<string, DataFieldDef>(of.flatMap((s) => s.facts ?? []).map((f) => [f.key, f]));
  facts.forEach((f) => out.push({ value: f.key, label: f.key.startsWith("org.attr.") ? `${t("Organisation")}: ${f.label}` : t(f.label), type: f.options?.length ? "choice" : "text", options: f.options?.length ? (f.options as Opt[]) : undefined }));
  if (rows === MOVES) return [{ value: "move.from", label: t("From stage"), type: "choice", options: stages }, { value: "move.to", label: t("To stage"), type: "choice", options: stages }, { value: "move.days", label: t("Days in the stage before"), type: "number" }, ...out];
  const table = rows && of.flatMap((s) => s.tables ?? []).find((x) => "data." + x.key === rows);
  // of a row its own columns come first; the totals of the table say nothing about one row
  return table ? [...rowFields(table), ...out.filter((f) => !f.value.startsWith(rows + "."))] : out;
}
/** The columns of a table as fields of one row. */
function rowFields(table: DataFieldDef): DashField[] {
  return ((table.columns ?? []) as DataFieldDef[]).filter((c) => !c.columns?.length).map((c) => { const options = (c.options ?? []) as Opt[]; return {
    value: `data.${c.key}`, label: `${t("Row")}: ${c.label}`, type: c.type === "money" ? "number" : options.length ? "choice" : c.type === "boolean" ? "bool" : c.type, money: c.type === "money" || undefined, options: options.length ? options : undefined }; });
}
/** The budget years around now; the next one starts on 1 October. */
function years(): Opt[] {
  const d = new Date(), now = d.getFullYear() + (d.getMonth() >= 9 ? 1 : 0);
  return Array.from({ length: 8 }, (_, i) => ({ value: String(now + 2 - i), label: fiscal(now + 2 - i) }));
}

/** Choices by their stored value; one that means different things has all its words. */
function merged(os: Opt[]): Opt[] {
  const by = new Map<string, Set<string>>();
  os.forEach((o) => by.set(o.value, (by.get(o.value) ?? new Set()).add(o.label)));
  return Array.from(by, ([value, labels]) => ({ value, label: Array.from(labels).join(" / ") }));
}

const E = { value: "filled", label: "is filled" }, F = { value: "empty", label: "is empty" };
const NUM = [{ value: "gte", label: "≥" }, { value: "gt", label: ">" }, { value: "lte", label: "≤" }, { value: "lt", label: "<" }, { value: "eq", label: "=" }, { value: "ne", label: "≠" }, E, F];
const DATE = [{ value: "lt", label: "before" }, { value: "lte", label: "up to" }, { value: "gte", label: "from" }, { value: "gt", label: "after" }, { value: "eq", label: "on" }, E, F];
const CHOICE = [{ value: "in", label: "is one of" }, { value: "ne", label: "is not" }, E, F];
const TEXT = [{ value: "contains", label: "contains" }, { value: "eq", label: "is" }, { value: "ne", label: "is not" }, E, F];
const opsOf = (f?: DashField) => (f?.type === "number" ? NUM : f?.type === "date" ? DATE : f?.type === "choice" || f?.type === "bool" ? CHOICE : TEXT);
/** What can be chosen as the value of a field; nothing: it is written. */
export const optionsOf = (f?: DashField): Opt[] => choices(f);
const choices = (f?: DashField): Opt[] => (f?.type === "bool" ? [{ value: "true", label: t("Yes") }, { value: "false", label: t("No") }] : f?.options ?? []);

export function ruleWords(r: Rule, fields: DashField[]) {
  const f = fields.find((x) => x.value === r.field);
  if (r.op === "group") return `${f?.label ?? r.field.replace(/^data\./, "")}: ${r.value}`;
  const op = [...opsOf(f), ...NUM, ...TEXT, ...CHOICE].find((o) => o.value === r.op);
  const opts = choices(f);
  const one = (v: string) => opts.find((o) => o.value === v)?.label ?? (f?.type === "date" ? (v === "today" ? t("today") : showDate(v) || v) : f?.money && v ? money(v) : v);
  const val = r.op === "filled" || r.op === "empty" ? "" : (r.value ?? "").split(r.op === "in" ? "," : "\u0000").map((v) => one(v.trim())).join(", ");
  return `${f?.label ?? r.field.replace(/^data\./, "")} ${t(op?.label ?? r.op)} ${val}`.trim();
}

/** A list of conditions that must all hold, each one line in words. */
export function RuleList({ rules, fields, onChange, add }: { rules?: Rule[]; fields: DashField[]; onChange: (r?: Rule[]) => void; add?: string }) {
  const [at, setAt] = useState<number>(); // the rule being written; rules.length: a new one
  const list = rules ?? [];
  const put = (r: Rule) => { onChange(at === list.length ? [...list, r] : list.map((x, i) => (i === at ? r : x))); setAt(undefined); };
  const cut = (i: number) => { const n = list.filter((_, j) => j !== i); onChange(n.length ? n : undefined); setAt(undefined); };
  return (
    <div className="rl">
      {list.map((r, i) => at === i ? <RuleForm key={i} start={r} fields={fields} onDone={put} onCancel={() => setAt(undefined)} /> : (
        <div key={i} className="rl-r"><button type="button" onClick={() => setAt(i)}>{ruleWords(r, fields)}</button><button type="button" className="fb-x" aria-label={`${t("Remove")}: ${ruleWords(r, fields)}`} onClick={() => cut(i)}>×</button></div>
      ))}
      {at === list.length ? <RuleForm fields={fields} onDone={put} onCancel={() => setAt(undefined)} /> : <button type="button" className="link small" onClick={() => setAt(list.length)}>+ {add ?? t("Condition")}</button>}
    </div>
  );
}

function RuleForm({ start, fields, onDone, onCancel }: { start?: Rule; fields: DashField[]; onDone: (r: Rule) => void; onCancel: () => void }) {
  const [r, setR] = useState<Rule>(start ?? { field: "", op: "eq" });
  const f = fields.find((x) => x.value === r.field);
  const ops = opsOf(f), opts = choices(f);
  const needs = r.op !== "filled" && r.op !== "empty";
  const value = r.value ?? "";
  return (
    <div className="rl-f">
      <Dropdown options={fields} value={r.field} placeholder={t("Field")} onChange={(v) => setR({ field: v, op: opsOf(fields.find((x) => x.value === v))[0].value })} />
      {r.field && <Dropdown options={[...ops, ...(ops.some((o) => o.value === r.op) ? [] : [{ value: r.op, label: r.op === "eq" ? "is" : r.op }])].map((o) => ({ ...o, label: t(o.label) }))} value={r.op} onChange={(v) => setR({ ...r, op: v })} />}
      {r.field && needs && (opts.length && r.op === "in" ? <Dropdown multiple options={opts} value={value ? value.split(",") : []} onChange={(v: string[]) => setR({ ...r, value: v.join(",") })} />
        : opts.length ? <Dropdown options={opts} value={value} allowCustom onChange={(v) => setR({ ...r, value: v })} />
        : f?.type === "date" ? <>
          <div className="fb-seg"><button type="button" className={value === "today" ? "on" : ""} onClick={() => setR({ ...r, value: "today" })}>{t("Today")}</button><button type="button" className={value !== "today" ? "on" : ""} onClick={() => setR({ ...r, value: "" })}>{t("A date")}</button></div>
          {value !== "today" && <DateInput value={value} label={t("Value")} onChange={(v) => setR({ ...r, value: v })} />}</>
        : <input value={value} inputMode={f?.type === "number" ? "decimal" : undefined} aria-label={t("Value")} placeholder={t("Value")} onChange={(x) => setR({ ...r, value: x.target.value })}
            onKeyDown={(ev) => { if (ev.key === "Enter" && value) onDone(r); }} />)}
      <div className="rl-b"><button type="button" className="btn-s" onClick={onCancel}>{t("Cancel")}</button>
        <button type="button" className="btn-s" disabled={!r.field || (needs && (!value || (f?.type === "number" && isNaN(Number(value)))))} onClick={() => onDone(needs ? r : { field: r.field, op: r.op })}>{t("Use")}</button></div>
    </div>
  );
}
