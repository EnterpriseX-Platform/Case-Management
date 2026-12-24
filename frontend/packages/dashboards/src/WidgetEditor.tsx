"use client";
// The settings of one widget, in the order people think of them: what it is
// about, what is counted, how it is divided, and which cases are left out.
import { useState } from "react";
import { t } from "@lowcode/core/i18n";
import Dropdown from "@lowcode/ui/Dropdown";
import { Toggle } from "@lowcode/ui/Toggle";
import { TonePick } from "@lowcode/ui/Tone";
import { toneOf } from "./figures";
import FormatEditor from "./FormatEditor";
import KindPicker from "./KindPicker";
import { AGGS, countsMoney, DATES, fieldFor, fieldsOf, isLong, isUsed, limitTo, Measure, MOVES, named, OPS, periodDate, regroup, timeGroup, timeOf, UNITS, usable, Widget, without } from "./model";
import { DashField, dashFields, optionsOf, RuleList, Subject } from "@lowcode/ui/RuleList";

export const isWork = (w?: Widget) => w?.type === "work" || w?.type === "sla" || w?.source === "work";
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
      <Dropdown options={[none, ...dates, ...fields.filter((f) => (f.type !== "number" || f.value === "fiscalYear") && !isLong(f.type) && (times || f.type !== "date"))]} value={field}
        onChange={(v) => onChange(!v ? undefined : isDate(v) ? timeGroup(v, time?.unit ?? "month") : v)} />
      {isDate(field) && <Dropdown options={UNITS.map((u) => ({ ...u, label: t(u.label) }))} value={time?.unit ?? "day"} onChange={(u) => onChange(timeGroup(field, u))} />}
    </div>
  );
}

export default function WidgetEditor({ w, subjects, onChange }: { w: Widget; subjects: Subject[]; onChange: (p: Partial<Widget>) => void }) {
  const work = isWork(w);
  const fields = dashFields(subjects, w.process, work, w.rows);
  const counted = !w.rows || w.rows === MOVES || w.process ? w.rows : undefined, tables = countable(subjects);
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
      <Dropdown options={[{ value: "", label: t("All case types") }, ...subjects.map((s) => ({ value: s.key, label: s.name }))]} value={w.process ?? ""} placeholder={t("All case types")} onChange={(v) => onChange({ ...limitTo(w, v || undefined), ...(w.rows && w.rows !== MOVES ? cases(w) : {}) })} /></div>
    {(measured || w.type === "cases") && <div className="fb-prop"><span>{t("Counts")}</span><Choose value={counted === MOVES ? "moves" : counted ? "rows" : w.source ?? "cases"}
      of={[{ v: "cases", l: t("Cases") }, ...(w.type !== "cases" ? [{ v: "work", l: t("Open work") }] : []), ...(tables.length ? [{ v: "rows", l: t("Rows of a table") }] : []), ...(grouped ? [{ v: "moves", l: t("Moves between stages") }] : [])]}
      set={(v) => { const mine = tables.find((x) => x.process === w.process) ?? tables[0];
        if (v === "rows") onChange(rowsOf(w, mine));
        else if (v === "moves") onChange({ ...cases(w), rows: MOVES, groupBy: "move.from", splitBy: "move.to", ...(w.type === "chart" ? { chart: "flow" } : {}), limit: undefined, others: undefined });
        else onChange({ ...cases(w), source: v, ...(grouped ? regroup(w, v === "work" ? "step" : "created.month") : {}), splitBy: undefined, dateField: undefined, compare: undefined, compareTo: undefined, change: undefined, ...(w.chart === "flow" ? { chart: "bars" } : {}) });
      }} />
      {counted && counted !== MOVES && <Dropdown options={tables} value={`${w.process}|${w.rows}`} onChange={(v) => { const x = tables.find((y) => y.value === v); if (x) onChange(rowsOf(w, x)); }} />}</div>}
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
          : mine.filter((f) => f.type !== "number" && f.type !== "date" && !isLong(f.type));
        return <div key={p} className="db-by"><span className="small muted">{t("In")} {subjects.find((s) => s.key === p)?.name ?? p}</span>
          <Dropdown options={opts} value={opts.some((o) => o.value === day) ? day : ""} placeholder={t("Choose the field that means the same")} onChange={(v) => {
            const g = !v ? undefined : time ? timeGroup(v, time.unit) : v;
            onChange({ measures: ms.map((m) => (m.process === p && m.agg !== "calc" ? { ...m, groupBy: g === w.groupBy ? undefined : g } : m)) });
          }} /></div>;
      })}
      <GroupBy label={w.type === "pivot" ? t("Columns") : t("Split by")} value={w.splitBy} fields={fields} times={false} onChange={(splitBy) => onChange({ splitBy })} />
      {!time && w.groupBy && <div className="fb-prop"><span>{t("Order")}</span><Choose of={[{ v: "", l: t("Largest first") }, { v: "name", l: t("By name") }]} value={w.sort ?? ""} set={(v) => onChange({ sort: v || undefined })} /></div>}
    </>}
    {w.type === "chart" && <KindPicker w={w} choices={optionsOf(fields.find((f) => f.value === w.groupBy)).length || undefined} onChange={onChange} />}
    {w.type === "cases" && <div className="fb-prop"><span>{t("Columns")}</span><Dropdown multiple options={[...fields, { value: "created.day", label: t("Opened") }, { value: "closed.day", label: t("Closed") }]} value={w.columns ?? (counted ? fields.filter((f) => f.value.startsWith(`${w.rows}.`)).slice(0, 6).map((f) => f.value) : ["stage", "status"])} onChange={(v: string[]) => onChange({ columns: v.length ? v : undefined })} /></div>}
    {!work && !["text", "query"].includes(w.type) && <PeriodDate value={w.dateField} auto={autos.size === 1 ? Array.from(autos)[0] : ""} fields={fields} onChange={(dateField) => onChange({ dateField })} />}
    {!work && (w.type === "figures" || (w.type === "chart" && !w.splitBy)) && <>
      <Toggle label={t("Compare with an earlier time")} on={!!w.compare} set={(v) => onChange({ compare: v || undefined })} />
      {w.compare && <Choose of={[{ v: "", l: t("The period before") }, { v: "year", l: t("A year before") }]} value={w.compareTo ?? ""} set={(v) => onChange({ compareTo: v || undefined })} />}
    </>}
    {grouped && <Extras w={w} time={!!time} split={single} numbers={fields.filter((f) => f.type === "number" && f.value.startsWith("data."))} onChange={onChange} />}
    {!["text", "query"].includes(w.type) && <div className="fb-prop"><span>{t("Only where")}</span><RuleList rules={w.where} fields={fields} onChange={(where) => onChange({ where })} /></div>}
    {["cases", "work", "chart", "pivot"].includes(w.type) && !time && <div className="fb-prop"><span>{t("Rows shown at most")}</span><input inputMode="numeric" value={w.limit ?? ""} aria-label={t("Rows shown at most")} placeholder={measured ? "50" : "20"} onChange={(x) => onChange({ limit: Number(x.target.value.replace(/\D/g, "")) || undefined })} /></div>}
    {["chart", "pivot"].includes(w.type) && !time && w.groupBy && <Toggle label={t("Put the other groups together as Others")} on={!!w.others} set={(v) => onChange({ others: v || undefined })} />}
    <label className="fb-prop"><span>{t("What this panel shows, for the reader")}</span><textarea rows={2} value={w.help ?? ""} onChange={(x) => onChange({ help: x.target.value || undefined })} /></label>
  </>;
}

type Rows = { value: string; label: string; process: string; rows: string };
/** Every table whose rows can be counted, with its case type. */
const countable = (subjects: Subject[]): Rows[] => subjects.flatMap((s) => (s.tables ?? []).map((x) => ({ value: `${s.key}|data.${x.key}`, label: `${t("Rows of")} ${x.label} ${t("in")} ${s.name}`, process: s.key, rows: `data.${x.key}` })));
const inRow = (w: Widget, f?: string) => !!f && !!w.rows && (f.startsWith(`${w.rows}.`) || f.startsWith("move."));
/** Back to whole cases: what was asked of a row goes. */
const cases = (w: Widget): Partial<Widget> => ({
  rows: undefined, source: undefined, columns: undefined, switch: inRow(w, w.switch) ? undefined : w.switch, groupBy: inRow(w, w.groupBy) ? "stage" : w.groupBy, splitBy: inRow(w, w.splitBy) ? undefined : w.splitBy,
  where: w.where?.filter((r) => !inRow(w, r.field)),
  ...(w.measures?.some((m) => inRow(w, m.field)) ? { measures: w.measures.map((m) => (inRow(w, m.field) ? { ...m, agg: "count", field: undefined } : m)) } : {}),
});
/** The rows of a table: of one case type, without what the one before had. */
const rowsOf = (w: Widget, x: Rows): Partial<Widget> => { const back = cases(w); return { ...back, ...limitTo({ ...w, ...back }, x.process), rows: x.rows, ...(w.chart === "flow" ? { chart: "bars" } : {}) }; };

/** What a table shows besides its figures, and what the reader may switch. */
function Extras({ w, time, split, numbers, onChange }: { w: Widget; time: boolean; split: boolean; numbers: DashField[]; onChange: (p: Partial<Widget>) => void }) {
  const table = w.type === "pivot" || w.chart === "table", amounts = numbers.filter((f) => !w.rows || f.value.startsWith(`${w.rows}.`));
  return <>
    {table && <div className="db-tog"><Toggle label={t("Total row")} on={!!w.total} set={(v) => onChange({ total: v || undefined })} />
      {split && w.splitBy && <Toggle label={t("Total column")} on={!!w.totalCol} set={(v) => onChange({ totalCol: v || undefined })} />}
      {!time && <Toggle label={t("Share of the total in %")} on={!!w.share} set={(v) => onChange({ share: v || undefined })} />}
      {!split && w.compare && <Toggle label={t("Difference and % against the earlier time")} on={!!w.change} set={(v) => onChange({ change: v || undefined })} />}</div>}
    {amounts.length > 0 && <div className="db-tog"><Toggle label={t("The reader may switch between count and amount")} on={!!w.switch} set={(v) => onChange({ switch: v ? w.measures?.find((m) => m.agg === "sum" && m.field)?.field ?? amounts[0].value : undefined })} />
      {w.switch && <Dropdown options={amounts} value={w.switch} onChange={(v) => onChange({ switch: v || undefined })} />}</div>}
  </>;
}

function MeasureRow({ i, ms, w, single, subjects, onChange, onRemove }: {
  i: number; ms: Measure[]; w: Widget; single: boolean; subjects: Subject[]; onChange: (p: Partial<Measure>) => void; onRemove?: () => void;
}) {
  const m = ms[i];
  const [more, setMore] = useState(!!(m.where?.length || m.process || m.goal || m.goalFrom || m.dateField || m.hide));
  const work = isWork(w), calc = m.agg === "calc";
  const fields: DashField[] = dashFields(subjects, w.process ?? m.process, work, w.rows);
  // of a row its own figures: an amount of the case would count once per row
  const numbers = fields.filter((f) => f.type === "number" && (!w.rows || inRow(w, f.value)));
  const kinds = fieldsOf("distinct", fields);
  const goals = !single && !work && w.type !== "pivot";
  const others = usable(ms, i).map((x) => ({ value: x.id ?? "", label: x.label }));
  const pickAgg = (v: string) => {
    if (v !== "calc") return onChange({ agg: v, op: undefined, a: undefined, b: undefined, field: fieldFor(v, m.field, v === "distinct" ? kinds : numbers) });
    // the two figures before it are what people mean most of the time
    onChange({ agg: "calc", op: "percent", a: others[1]?.value, b: others[0]?.value, field: undefined, process: undefined, where: undefined, groupBy: undefined, dateField: undefined });
  };
  return (
    <div className="db-measure">
      <div className="db-mname"><input value={m.label} onChange={(x) => onChange({ label: x.target.value })} aria-label={t("Label")} />{!single && !m.hide && w.type !== "pivot" && <TonePick value={toneOf(m.tone)} label={m.label} onChange={(tone) => onChange({ tone })} />}{onRemove && <button type="button" className="fb-x" aria-label={`${t("Remove")}: ${m.label}`} onClick={onRemove}>×</button>}</div>
      <input value={m.labelEn ?? ""} placeholder={t("Name in English")} aria-label={`${t("Name in English")}: ${m.label}`} onChange={(x) => onChange({ labelEn: x.target.value || undefined })} />
      <div className="db-mof">
        <Dropdown options={[...AGGS, ...(single && !calc ? [] : [{ value: "calc", label: "Calculated from two figures" }])].map((a) => ({ ...a, label: t(a.label) }))} value={m.agg} onChange={pickAgg} />
        {m.agg !== "count" && !calc && <Dropdown options={m.agg === "distinct" ? kinds : numbers} value={m.field} onChange={(v) => onChange({ field: v })} placeholder={t("Of")} />}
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
      {!m.hide && <FormatEditor f={m.format} percent={calc && m.op === "percent"} money={countsMoney(ms, m, (f) => !!fields.find((x) => x.value === f)?.money)} onChange={(format) => onChange({ format })} />}
      {!single && (m.hide || isUsed(ms, m)) && <Toggle label={t("Use only for the calculation, do not show")} on={!!m.hide} set={(v) => onChange({ hide: v || undefined })} />}
    </div>
  );
}
