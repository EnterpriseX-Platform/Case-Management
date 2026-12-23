"use client";
// How a list of cases looks: columns, conditions, groups and totals, colours.
// The same panel on the case list and in the app builder; everything is chosen.
import { useMemo, useState } from "react";
import Dropdown, { type Option } from "@lowcode/ui/Dropdown";
import { RuleList, dashFields, ruleWords, type DashField, type Subject } from "@lowcode/ui/RuleList";
import { COLUMNS, type CaseView, type Mark, type Rule } from "./caselist";
import { t } from "@lowcode/core/i18n";
import { orgNames, useOrgNames } from "@lowcode/core/orgs";

/** What a condition can ask: what dashboards know of cases, and what only a list shows. */
export function useListFields(subjects?: Subject[]): { rules: DashField[]; columns: Option[]; types: Record<string, string> } {
  useOrgNames();
  const orgs = Object.keys(orgNames).length;
  return useMemo(() => {
    const subs = subjects ?? [], of = dashFields(subs, undefined, false).filter((f) => f.value !== "processKey" || subs.length > 1);
    const name = (k: string) => t(COLUMNS.find((c) => c.key === k)!.label);
    const own: DashField[] = [
      { value: "title", label: name("title"), type: "text" }, { value: "step", label: name("step"), type: "text" }, { value: "assignee", label: name("assignee"), type: "text" },
      { value: "dueAt", label: name("dueAt"), type: "date" }, { value: "late", label: name("late"), type: "bool" }, { value: "createdAt", label: name("createdAt"), type: "date" },
      { value: "updatedAt", label: name("updatedAt"), type: "date" }, { value: "progress", label: name("progress"), type: "number" },
      { value: "organisation", label: name("organisation"), type: orgs ? "choice" : "text", options: orgs ? Object.entries(orgNames).map(([value, label]) => ({ value, label })) : undefined },
    ];
    const types: Record<string, string> = {};
    COLUMNS.forEach((c) => { types[c.key] = c.type; });
    subs.forEach((s) => s.fields.forEach((f) => { types["data." + f.key] ??= f.type === "count" ? "number" : f.type; }));
    const data = of.filter((f) => f.value.startsWith("data."));
    return { rules: [...of.filter((f) => !f.value.startsWith("data.")), ...own, ...data], columns: [...COLUMNS.filter((c) => c.key !== "caseType" || subs.length !== 1).map((c) => ({ value: c.key, label: t(c.label) })), ...data.map((f) => ({ value: f.value, label: f.label, hint: f.hint }))], types };
  }, [subjects, orgs]);
}

const MARKS = [{ value: "red", label: "Red" }, { value: "amber", label: "Amber" }, { value: "blue", label: "Blue" }, { value: "green", label: "Green" }];
const TABS = [["columns", "Columns"], ["filter", "Conditions"], ["group", "Order and groups"], ["colour", "Colours"]] as const;

export default function CaseListSettings({ v, set, subjects, conditions = true }: { v: CaseView; set: (x: Partial<CaseView>) => void; subjects?: Subject[]; /** the page has its own filters */ conditions?: boolean }) {
  const f = useListFields(subjects);
  const [tab, setTab] = useState<string>("columns");
  const label = (k: string) => f.columns.find((c) => c.value === k)?.label ?? f.rules.find((r) => r.value === k)?.label ?? k.replace(/^data\./, "");
  const numeric = (k: string) => ["money", "number"].includes(f.types[k]);
  const sums = (k: string) => numeric(k) && k.startsWith("data.") && (v.totals?.length ? v.totals.includes(k) : f.types[k] === "money");
  const total = (k: string) => {
    const now = v.columns.filter(sums), next = now.includes(k) ? now.filter((x) => x !== k) : [...now, k];
    set({ totals: next.length ? next : ["-"] });
  };
  const move = (i: number, d: number) => { const n = v.columns.slice(); [n[i], n[i + d]] = [n[i + d], n[i]]; set({ columns: n }); };
  const bar = (k: string, of: string) => { const b = { ...(v.bars ?? {}) }; if (of) b[k] = of; else delete b[k]; set({ bars: Object.keys(b).length ? b : undefined }); };
  const groups = f.columns.filter((c) => ["caseType", "stage", "status", "step", "assignee", "createdBy", "organisation", "fiscalYear"].includes(c.value) || (c.value.startsWith("data.") && !numeric(c.value) && f.types[c.value] !== "longtext"));
  return (
    <div className="cx-set">
      <div className="fb-seg" role="tablist" aria-label={t("Adjust list")}>{TABS.filter(([k]) => conditions || k !== "filter").map(([k, l]) => <button key={k} type="button" role="tab" aria-selected={tab === k} className={tab === k ? "on" : ""} onClick={() => setTab(k)}>{t(l)}</button>)}</div>
      {tab === "columns" && <>
        <div className="cx-cols">{v.columns.map((k, i) => (
          <div key={k} className="cx-col">
            <button type="button" className="wq-mv" aria-label={`${t("Move up")}: ${label(k)}`} disabled={i === 0} onClick={() => move(i, -1)}>↑</button>
            <button type="button" className="wq-mv" aria-label={`${t("Move down")}: ${label(k)}`} disabled={i === v.columns.length - 1} onClick={() => move(i, 1)}>↓</button>
            <span>{label(k)}</span>
            {numeric(k) && k.startsWith("data.") && <label className="cx-ck"><input type="checkbox" checked={sums(k)} onChange={() => total(k)} />{t("Total")}</label>}
            {numeric(k) && <Dropdown placeholder={t("No bar")} value={v.bars?.[k] ?? ""} onChange={(x) => bar(k, x)} options={[{ value: "", label: t("No bar") }, { value: "100", label: t("Bar of 100") }, ...f.columns.filter((c) => c.value !== k && numeric(c.value)).map((c) => ({ value: c.value, label: `${t("Bar of")} ${c.label}` }))]} />}
            <button type="button" className="fb-x" aria-label={`${t("Remove")}: ${label(k)}`} disabled={v.columns.length < 2} onClick={() => set({ columns: v.columns.filter((x) => x !== k) })}>×</button>
          </div>))}</div>
        <div className="cx-add"><Dropdown placeholder={t("Add column")} value="" options={f.columns.filter((c) => !v.columns.includes(c.value))} onChange={(x) => x && set({ columns: [...v.columns, x] })} /></div>
      </>}
      {tab === "filter" && <>
        <div className="cx-2"><Pick label={t("Cases")} value={v.scope ?? ""} onChange={(x) => set({ scope: x || undefined })} options={[{ value: "", label: t("All that the person may see") }, { value: "mine", label: t("Opened by the person") }, { value: "org", label: t("Of the person's organisation") }, { value: "held", label: t("The person has work in") }]} /></div>
        <RuleList rules={v.filters} fields={f.rules} onChange={(filters) => set({ filters })} />
      </>}
      {tab === "group" && <div className="cx-2">
        <Pick label={t("Sort by")} value={v.sortBy ?? ""} onChange={(x) => set({ sortBy: x || undefined })} options={[{ value: "", label: t("Newest first") }, ...f.columns]} />
        {v.sortBy && <Pick label={t("Sort direction")} value={v.sortDesc ? "desc" : ""} onChange={(x) => set({ sortDesc: !!x })} options={[{ value: "", label: t("Smallest or first letter first") }, { value: "desc", label: t("Largest or last letter first") }]} />}
        <Pick label={t("Group by")} value={v.groupBy ?? ""} onChange={(x) => set({ groupBy: x || undefined })} options={[{ value: "", label: t("No groups") }, ...groups]} />
        <Pick label={t("Rows on a page")} value={String(v.size || 25)} onChange={(x) => set({ size: Number(x) || undefined })} options={["10", "25", "50", "100", "200"].map((x) => ({ value: x, label: x }))} />
        <Pick label={t("Row height")} value={v.density ?? ""} onChange={(x) => set({ density: x || undefined })} options={[{ value: "", label: t("Normal") }, { value: "compact", label: t("Compact") }]} />
      </div>}
      {tab === "colour" && <Marks marks={v.highlight ?? []} columns={v.columns.map((k) => ({ value: k, label: label(k) }))} fields={f.rules} onChange={(highlight) => set({ highlight: highlight.length ? highlight : undefined })} />}
    </div>
  );
}

function Pick({ label, value, options, onChange }: { label: string; value: string; options: Option[]; onChange: (v: string) => void }) {
  return <div className="fld"><span className="fld-l">{label}</span><Dropdown value={value} placeholder={options.find((o) => o.value === value)?.label ?? options[0]?.label} options={options} onChange={(x) => onChange(x ?? "")} a={{ "aria-label": `${label}: ${options.find((o) => o.value === value)?.label ?? ""}` }} /></div>;
}

/** Colours by rule: the first that fits colours the row, or one cell. */
function Marks({ marks, columns, fields, onChange }: { marks: Mark[]; columns: Option[]; fields: DashField[]; onChange: (m: Mark[]) => void }) {
  const put = (i: number, x: Partial<Mark>) => onChange(marks.map((m, j) => (j === i ? { ...m, ...x } : m)));
  return (
    <div className="cx-marks">
      {marks.length === 0 && <p className="small muted">{t("Colours make what matters stand out: overdue cases, large amounts, what waits for an answer.")}</p>}
      {marks.map((m, i) => (
        <div key={i} className="cx-mark">
          <div className="cx-dots" role="radiogroup" aria-label={t("Colour")}>{MARKS.map((c) => <button key={c.value} type="button" role="radio" aria-checked={m.color === c.value} aria-label={t(c.label)} title={t(c.label)} className={`cx-dot hl-${c.value}` + (m.color === c.value ? " on" : "")} onClick={() => put(i, { color: c.value })} />)}</div>
          <Dropdown value={m.column ?? ""} placeholder={t("The whole row")} options={[{ value: "", label: t("The whole row") }, ...columns]} onChange={(x) => put(i, { column: x || undefined })} />
          <RuleList rules={m.when} fields={fields} add={t("when")} onChange={(when) => put(i, { when: when ?? [] })} />
          <button type="button" className="fb-x" aria-label={`${t("Remove")}: ${m.when.map((r) => ruleWords(r, fields)).join(", ")}`} onClick={() => onChange(marks.filter((_, j) => j !== i))}>×</button>
        </div>))}
      <button type="button" className="link small" onClick={() => onChange([...marks, { color: "red", when: [] }])}>+ {t("Colour")}</button>
    </div>
  );
}
export type { Rule };
