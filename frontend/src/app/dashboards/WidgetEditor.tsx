"use client";
// The settings of one widget, in the order people think of them: what it is
// about, what is counted, how it is divided, and which cases are left out.
import { useState } from "react";
import { t } from "@/lib/i18n";
import Dropdown from "@/components/Dropdown";
import { Toggle } from "@/components/FieldParts";
import { AGGS, DATES, isUsed, limitTo, Measure, named, OPS, periodDate, regroup, timeGroup, timeOf, UNITS, usable, Widget, without } from "./model";
import { DashField, dashFields, RuleList, Subject } from "./fields";

export const isWork = (w?: Widget) => w?.type === "work" || w?.type === "sla" || w?.source === "work";
const LONG = ["longtext", "richtext", "textarea"];
const none = { value: "", label: "—" };

type Seg = { v: string; l: string };
const Choose = ({ of, value, set }: { of: Seg[]; value: string; set: (v: string) => void }) => (
  <div className="fb-seg">{of.map((x) => <button type="button" key={x.v} className={value === x.v ? "on" : ""} aria-pressed={value === x.v} onClick={() => set(x.v)}>{x.l}</button>)}</div>
);

/** The dates the period can apply to; "" follows what is counted. */
function PeriodDate({ value, auto, fields, onChange }: { value?: string; auto: string; fields: DashField[]; onChange: (v?: string) => void }) {
  const dates = [...DATES.map((d) => ({ ...d, label: t(d.label) })), ...fields.filter((f) => f.type === "date")];
  const word = dates.find((d) => d.value === auto)?.label;
  return (
    <div className="fb-prop"><span>{t("The period applies to")}</span>
      <Dropdown options={[{ value: "", label: word ? `${t("Automatic")}: ${word}` : t("Automatic: by what is counted") }, ...dates]} value={value ?? ""} placeholder={word ? `${t("Automatic")}: ${word}` : t("Automatic: by what is counted")} onChange={(v) => onChange(v || undefined)} /></div>
  );
}

/** What to group by: a field, or a date with the length of time. */
function GroupBy({ label, value, fields, times, onChange }: { label: string; value?: string; fields: DashField[]; times: boolean; onChange: (v?: string) => void }) {
  const time = timeOf(value), field = time?.date ?? value ?? "";
  const isDate = (v: string) => v === "created" || v === "closed" || fields.find((f) => f.value === v)?.type === "date";
  const dates = times ? [{ value: "created", label: t("Day it was opened") }, { value: "closed", label: t("Day it was closed") }] : [];
  return (
    <div className="fb-prop"><span>{label}</span>
      <Dropdown options={[none, ...dates, ...fields.filter((f) => (f.type !== "number" || f.value === "fiscalYear") && !LONG.includes(f.type) && (times || f.type !== "date"))]} value={field}
        onChange={(v) => onChange(!v ? undefined : isDate(v) ? timeGroup(v, time?.unit ?? "month") : v)} />
      {isDate(field) && <Dropdown options={UNITS.map((u) => ({ ...u, label: t(u.label) }))} value={time?.unit ?? "day"} onChange={(u) => onChange(timeGroup(field, u))} />}
    </div>
  );
}

export default function WidgetEditor({ w, subjects, onChange }: { w: Widget; subjects: Subject[]; onChange: (p: Partial<Widget>) => void }) {
  const work = isWork(w);
  const fields = dashFields(subjects, w.process, work);
  const ms = named(w.measures ?? []);
  const setM = (i: number, p: Partial<Measure>) => onChange({ measures: ms.map((m, j) => (j === i ? { ...m, ...p } : m)) });
  const single = w.type === "pivot" || !!w.splitBy;
  const measured = ["chart", "figures", "pivot"].includes(w.type), grouped = w.type === "chart" || w.type === "pivot";
  const autos = new Set((measured ? ms.filter((m) => m.agg !== "calc" && !m.dateField) : [undefined]).map((m) => periodDate({ ...w, dateField: undefined }, m)));
  // figures of several case types: what is "agency" in one can be "owner unit" in another
  const types = w.process || w.type !== "chart" ? [] : Array.from(new Set(ms.filter((m) => m.agg !== "calc" && m.process).map((m) => m.process!)));
  const time = timeOf(w.groupBy);
  const first = Math.max(0, ms.findIndex((m) => !m.hide)); // the one a divided panel shows
  return <>
    <div className="fb-prop"><span>{t("About")}</span>
      <Dropdown options={[{ value: "", label: t("All case types") }, ...subjects.map((s) => ({ value: s.key, label: s.name }))]} value={w.process ?? ""} placeholder={t("All case types")} onChange={(v) => onChange(limitTo(w, v || undefined))} /></div>
    {grouped && <div className="fb-prop"><span>{t("Counts")}</span><Choose of={[{ v: "cases", l: t("Cases") }, { v: "work", l: t("Open work") }]} value={w.source ?? "cases"}
      set={(v) => onChange({ source: v, ...regroup(w, v === "work" ? "step" : "created.month"), splitBy: undefined, dateField: undefined, compare: undefined, compareTo: undefined })} /></div>}
    {measured && <div className="fb-prop"><span>{w.type === "figures" ? t("Figures") : t("Measures")}</span>
      {ms.map((m, i) => (single && i !== first ? null : <MeasureRow key={m.id} i={i} ms={ms} w={w} single={single} subjects={subjects} onChange={(p) => setM(i, p)}
        onRemove={single || ms.length < 2 ? undefined : () => onChange({ measures: without(ms, i) })} />))}
      {!single && <button type="button" className="link small" onClick={() => onChange({ measures: [...ms, { label: t(work ? "Items" : "Cases"), agg: "count" }] })}>+ {w.type === "figures" ? t("Figure") : t("Measure")}</button>}
    </div>}
    {grouped && <>
      <GroupBy label={w.type === "pivot" ? t("Rows") : t("Group by")} value={w.groupBy} fields={fields} times={!work} onChange={(groupBy) => onChange(regroup(w, groupBy))} />
      {(types.length > 1 || ms.some((m) => m.groupBy)) && w.groupBy && types.map((p) => {
        const own = ms.find((m) => m.process === p && m.groupBy)?.groupBy, mine = dashFields(subjects, p, false);
        const at = own ?? w.groupBy!, day = timeOf(at)?.date ?? at;
        const opts = time ? [{ value: "created", label: t("Day it was opened") }, { value: "closed", label: t("Day it was closed") }, ...mine.filter((f) => f.type === "date")]
          : mine.filter((f) => f.type !== "number" && f.type !== "date" && !LONG.includes(f.type));
        return <div key={p} className="db-by"><span className="small muted">{t("In")} {subjects.find((s) => s.key === p)?.name ?? p}</span>
          <Dropdown options={opts} value={opts.some((o) => o.value === day) ? day : ""} placeholder={t("Choose the field that means the same")} onChange={(v) => {
            const g = !v ? undefined : time ? timeGroup(v, time.unit) : v;
            onChange({ measures: ms.map((m) => (m.process === p && m.agg !== "calc" ? { ...m, groupBy: g === w.groupBy ? undefined : g } : m)) });
          }} /></div>;
      })}
      <GroupBy label={w.type === "pivot" ? t("Columns") : t("Split by")} value={w.splitBy} fields={fields} times={false} onChange={(splitBy) => onChange({ splitBy })} />
      {!time && w.groupBy && <div className="fb-prop"><span>{t("Order")}</span><Choose of={[{ v: "", l: t("Largest first") }, { v: "name", l: t("By name") }]} value={w.sort ?? ""} set={(v) => onChange({ sort: v || undefined })} /></div>}
    </>}
    {w.type === "chart" && <div className="fb-prop"><span>{t("Show as")}</span><Choose of={[{ v: "bars", l: t("Bars") }, { v: "lines", l: t("Lines") }, { v: "table", l: t("Table") }]} value={w.chart ?? "bars"} set={(v) => onChange({ chart: v })} /></div>}
    {w.type === "cases" && <div className="fb-prop"><span>{t("Columns")}</span><Dropdown multiple options={[...fields, { value: "created.day", label: t("Opened") }, { value: "closed.day", label: t("Closed") }]} value={w.columns ?? ["stage", "status"]} onChange={(v: string[]) => onChange({ columns: v.length ? v : undefined })} /></div>}
    {!work && !["text", "query"].includes(w.type) && <PeriodDate value={w.dateField} auto={autos.size === 1 ? Array.from(autos)[0] : ""} fields={fields} onChange={(dateField) => onChange({ dateField })} />}
    {!work && (w.type === "figures" || (w.type === "chart" && !w.splitBy)) && <>
      <Toggle label={t("Compare with an earlier time")} on={!!w.compare} set={(v) => onChange({ compare: v || undefined })} />
      {w.compare && <Choose of={[{ v: "", l: t("The period before") }, { v: "year", l: t("A year before") }]} value={w.compareTo ?? ""} set={(v) => onChange({ compareTo: v || undefined })} />}
    </>}
    {!["text", "query"].includes(w.type) && <div className="fb-prop"><span>{t("Only where")}</span><RuleList rules={w.where} fields={fields} onChange={(where) => onChange({ where })} /></div>}
    {["cases", "work", "chart", "pivot"].includes(w.type) && !time && <div className="fb-prop"><span>{t("Rows shown at most")}</span><input inputMode="numeric" value={w.limit ?? ""} aria-label={t("Rows shown at most")} placeholder={measured ? "50" : "20"} onChange={(x) => onChange({ limit: Number(x.target.value.replace(/\D/g, "")) || undefined })} /></div>}
  </>;
}

function MeasureRow({ i, ms, w, single, subjects, onChange, onRemove }: {
  i: number; ms: Measure[]; w: Widget; single: boolean; subjects: Subject[]; onChange: (p: Partial<Measure>) => void; onRemove?: () => void;
}) {
  const m = ms[i];
  const [more, setMore] = useState(!!(m.where?.length || m.process || m.goal || m.goalFrom || m.dateField || m.hide));
  const work = isWork(w), calc = m.agg === "calc";
  const fields: DashField[] = dashFields(subjects, w.process ?? m.process, work);
  const numbers = fields.filter((f) => f.type === "number");
  const goals = !single && !work && w.type !== "pivot";
  const others = usable(ms, i).map((x) => ({ value: x.id ?? "", label: x.label }));
  const pickAgg = (v: string) => {
    if (v !== "calc") return onChange({ agg: v, op: undefined, a: undefined, b: undefined, field: v === "count" ? undefined : m.field ?? numbers.find((n) => n.value.startsWith("data."))?.value ?? numbers[0]?.value });
    // the two figures before it are what people mean most of the time
    onChange({ agg: "calc", op: "percent", a: others[1]?.value, b: others[0]?.value, field: undefined, process: undefined, where: undefined, groupBy: undefined, dateField: undefined });
  };
  return (
    <div className="db-measure">
      <div className="db-mname"><input value={m.label} onChange={(x) => onChange({ label: x.target.value })} aria-label={t("Label")} />{onRemove && <button type="button" className="fb-x" aria-label={`${t("Remove")}: ${m.label}`} onClick={onRemove}>×</button>}</div>
      <div className="db-mof">
        <Dropdown options={[...AGGS, ...(single && !calc ? [] : [{ value: "calc", label: "Calculated from two figures" }])].map((a) => ({ ...a, label: t(a.label) }))} value={m.agg} onChange={pickAgg} />
        {m.agg !== "count" && !calc && <Dropdown options={numbers} value={m.field} onChange={(v) => onChange({ field: v })} placeholder={t("Of")} />}
      </div>
      {calc && (others.length < 2 ? <p className="small muted">{t("First add the two figures it is worked out from.")}</p> : <div className="db-calc">
        <Dropdown options={others} value={m.a} placeholder={t("Figure")} onChange={(v) => onChange({ a: v })} />
        <Dropdown options={OPS.map((o) => ({ ...o, label: t(o.label) }))} value={m.op} onChange={(v) => onChange({ op: v })} />
        <Dropdown options={others} value={m.b} placeholder={t("Figure")} onChange={(v) => onChange({ b: v })} />
      </div>)}
      {more || (calc && goals && (m.goal || m.goalFrom)) ? <>
        {!w.process && !calc && <Dropdown options={[{ value: "", label: t("All case types") }, ...subjects.map((s) => ({ value: s.key, label: s.name }))]} value={m.process ?? ""} placeholder={t("All case types")} onChange={(v) => onChange({ process: v || undefined, groupBy: undefined })} />}
        {!calc && <RuleList rules={m.where} fields={fields} add={t("Only where")} onChange={(where) => onChange({ where })} />}
        {!calc && !work && !single && <PeriodDate value={m.dateField} auto={periodDate(w, { ...m, dateField: undefined })} fields={fields} onChange={(dateField) => onChange({ dateField })} />}
        {goals && <div className="db-goal"><span>{t("Aim")}</span>
          {others.length > 0 && <Choose of={[{ v: "n", l: t("Number") }, { v: "m", l: t("Another figure") }]} value={m.goalFrom ? "m" : "n"} set={(v) => onChange(v === "m" ? { goal: undefined, goalFrom: others[0].value } : { goalFrom: undefined })} />}
          {m.goalFrom ? <Dropdown options={others} value={m.goalFrom} onChange={(v) => onChange({ goalFrom: v || undefined })} />
            : <input inputMode="decimal" key={m.goal} defaultValue={m.goal ?? ""} aria-label={t("Aim")} onBlur={(x) => { const n = Number(x.target.value.replace(/,/g, "")); if ((n || undefined) !== m.goal) onChange({ goal: n > 0 ? n : undefined }); }} />}
        </div>}
      </> : (!calc || goals) && <button type="button" className="link small" onClick={() => setMore(true)}>{t(calc ? "Aim" : goals ? "Case type, conditions, period, aim" : "Case type and conditions")}</button>}
      {!single && (m.hide || isUsed(ms, m)) && <Toggle label={t("Use only for the calculation, do not show")} on={!!m.hide} set={(v) => onChange({ hide: v || undefined })} />}
    </div>
  );
}
