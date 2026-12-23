"use client";
// The filters the reader of a dashboard has, and what is filtered now.
import { useEffect, useState } from "react";
import { t } from "@lowcode/core/i18n";
import DateInput from "@lowcode/ui/DateInput";
import Dropdown from "@lowcode/ui/Dropdown";
import { Toggle } from "@lowcode/ui/Toggle";
import { DashField, optionsOf, ruleWords } from "@lowcode/ui/RuleList";
import type { Dash, ReaderFilter, Rule } from "./model";
import { GROUP, setFilter } from "./reader";
import { groupName } from "./words";

/** The value of one filter: choices, from - to, or a part of the text. */
export function FilterValue({ f, field, rules, onChange }: { f: ReaderFilter; field?: DashField; rules: Rule[]; onChange: (r: Rule[]) => void }) {
  const name = f.label || field?.label || f.field, of = (op: string) => rules.find((r) => r.field === f.field && r.op === op)?.value ?? "", opts = optionsOf(field);
  const put = (op: string, value: string) => onChange([...rules.filter((r) => r.field === f.field && r.op !== op && r.op !== GROUP), ...(value ? [{ field: f.field, op, value }] : [])]);
  if (opts.length) {
    const now = of("in");
    return f.many ? <Dropdown multiple placeholder={t("All")} options={opts} value={now ? now.split(",") : []} onChange={(v: string[]) => put("in", v.join(","))} a={{ "aria-label": name }} />
      : <Dropdown placeholder={t("All")} options={[{ value: "", label: t("All") }, ...opts]} value={now} onChange={(v: string) => put("in", v)} a={{ "aria-label": name }} />;
  }
  if (field?.type === "date") return <span className="db-range"><DateInput value={of("gte")} label={`${name}: ${t("from")}`} onChange={(v) => put("gte", v)} /><span aria-hidden>–</span><DateInput value={of("lte")} label={`${name}: ${t("to")}`} onChange={(v) => put("lte", v)} /></span>;
  if (field?.type === "number") return <span className="db-range"><Typed number value={of("gte")} label={`${name}: ${t("at least")}`} hint={t("from")} onChange={(v) => put("gte", v)} /><span aria-hidden>–</span><Typed number value={of("lte")} label={`${name}: ${t("at most")}`} hint={t("to")} onChange={(v) => put("lte", v)} /></span>;
  return <Typed value={of("contains")} label={name} hint={t("contains")} onChange={(v) => put("contains", v)} />;
}
/** Text that counts once it is written, not with every letter. */
function Typed({ value, label, hint, number, onChange }: { value: string; label: string; hint?: string; number?: boolean; onChange: (v: string) => void }) {
  const [s, setS] = useState(value);
  useEffect(() => setS(value), [value]);
  const clean = number ? s.replace(/[,\s]/g, "") : s.trim(), bad = number && clean !== "" && isNaN(Number(clean));
  const done = () => { if (!bad && clean !== value) onChange(clean); };
  return <input value={s} aria-label={label} placeholder={hint} aria-invalid={bad || undefined} inputMode={number ? "decimal" : undefined} onChange={(x) => setS(x.target.value)} onBlur={done} onKeyDown={(ev) => ev.key === "Enter" && done()} />;
}

/** A rule of the reader in words; a focused group reads as it stood in the chart. */
export const chipWords = (r: Rule, fields: DashField[], filters?: ReaderFilter[]) => {
  const date = /^(created|closed)\.\w+$/.exec(r.field)?.[1] ?? r.field.split("|")[0], f = fields.find((x) => x.value === r.field || x.value === date), label = filters?.find((x) => x.field === r.field)?.label;
  if (r.op === GROUP) return `${label ?? f?.label ?? t(date === "created" ? "Opened" : date === "closed" ? "Closed" : r.field === "sla" ? "Deadline status" : r.field)}: ${groupName(r.field, r.value ?? "")}`;
  return ruleWords(r, label && f ? fields.map((x) => (x === f ? { ...f, label } : x)) : fields);
};

export function ReaderFilters({ d, fields, where, onChange }: { d: Dash; fields: DashField[]; where: Rule[]; onChange: (r: Rule[]) => void }) {
  return <>{(d.filters ?? []).map((f) => { const field = fields.find((x) => x.value === f.field); return (
    <div key={f.field} className="db-rf" role="group" aria-label={f.label || field?.label || f.field}><span>{f.label || field?.label || f.field}</span><FilterValue f={f} field={field} rules={where} onChange={(r) => onChange(setFilter(where, f.field, r))} /></div>); })}</>;
}
export function ReaderChips({ d, fields, where, onChange }: { d: Dash; fields: DashField[]; where: Rule[]; onChange: (r: Rule[]) => void }) {
  if (!where.length) return null;
  return <div className="wq-chips db-chips" role="group" aria-label={t("Filtered by")}>{where.map((r, i) => { const words = chipWords(r, fields, d.filters); return (
    <span key={i} className={"wq-chip" + (r.op === GROUP ? " db-foc" : "")}>{words}<button type="button" aria-label={`${t("Remove")}: ${words}`} onClick={() => onChange(where.filter((_, j) => j !== i))}>×</button></span>); })}
    <button type="button" className="link small" onClick={() => onChange([])}>{t("Clear all")}</button></div>;
}

/** The builder's list of them: the field, its name, one or several choices, what is chosen at first. */
export function FilterSettings({ filters, fields, onChange }: { filters?: ReaderFilter[]; fields: DashField[]; onChange: (f?: ReaderFilter[]) => void }) {
  const list = filters ?? [], put = (x: ReaderFilter[]) => onChange(x.length ? x : undefined), set = (i: number, p: Partial<ReaderFilter>) => put(list.map((f, j) => (j === i ? { ...f, ...p } : f)));
  const free = fields.filter((x) => !list.some((f) => f.field === x.value));
  const move = (i: number, by: number) => { const n = [...list]; [n[i], n[i + by]] = [n[i + by], n[i]]; put(n); };
  return <div>
    <h3>{t("Filters for the reader")}</h3>
    {!list.length && <p className="small muted">{t("The reader chooses values of these fields; every panel, list and file then follows.")}</p>}
    {list.map((f, i) => { const field = fields.find((x) => x.value === f.field), many = optionsOf(field).length > 0; return (
      <div key={f.field} className="db-vared">
        <div className="db-mname"><b className="db-fname">{field?.label ?? f.field.replace(/^data\./, "")}</b>
          {i > 0 && <button type="button" className="fb-x" aria-label={`${t("Move up")}: ${field?.label ?? f.field}`} onClick={() => move(i, -1)}>↑</button>}
          <button type="button" className="fb-x" aria-label={`${t("Remove")}: ${field?.label ?? f.field}`} onClick={() => put(list.filter((_, j) => j !== i))}>×</button></div>
        <input value={f.label ?? ""} placeholder={field?.label} aria-label={t("Name on the page")} onChange={(x) => set(i, { label: x.target.value || undefined })} />
        {many && <Toggle label={t("Several choices at once")} on={!!f.many} set={(v) => set(i, { many: v || undefined, first: v ? f.first : f.first?.map((r) => ({ ...r, value: r.value?.split(",")[0] })) })} />}
        <div className="fb-prop"><span>{t("Chosen when the page opens")}</span><FilterValue f={f} field={field} rules={f.first ?? []} onChange={(r) => set(i, { first: r.length ? r : undefined })} /></div>
      </div>); })}
    <Dropdown placeholder={`+ ${t("Filter for the reader")}`} options={free} value="" onChange={(v: string) => v && put([...list, { field: v, ...(optionsOf(fields.find((x) => x.value === v)).length ? { many: true } : {}) }])} />
  </div>;
}
