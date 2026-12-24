"use client";
// The settings of one block of a report.
import { RichEdit } from "@lowcode/ui/RichText";
import { Toggle } from "@lowcode/ui/Toggle";
import Dropdown from "@lowcode/ui/Dropdown";
import { t } from "@/lib/i18n";
import { AGGS, fieldFor, fieldsOf, Measure } from "@lowcode/dashboards/model";
import { dashFields, RuleList, Subject } from "@lowcode/ui/RuleList";
import WidgetEditor from "@lowcode/dashboards/WidgetEditor";
import { Block, CASE_PLACES, nextValue, PLACES, Signer, Value } from "../doc";
import type { ReportTemplate } from "../model";

type P = { r: ReportTemplate; b: Block; subjects: Subject[]; set: (p: Partial<Block>) => void; setReport: (p: Partial<ReportTemplate>) => void };

/** What a report made of one case can say: its facts and its answers. */
const ofCase = (subjects: Subject[]) => {
  const seen = new Set<string>(), hint = t("In a document of one case");
  return [...CASE_PLACES.map(([value, l]) => ({ value, label: t(l), hint })), ...subjects.flatMap((s) => [...s.fields.filter((f) => !f.key.includes(".")), ...(s.tables ?? [])]).filter((f) => !seen.has(f.key) && seen.add(f.key)).map((f) => ({ value: `data.${f.key}`, label: f.label || f.key, hint }))];
};

export default function BlockPanel({ r, b, subjects, set, setReport }: P) {
  if (b.type === "break") return <p className="small muted">{t("What comes after starts on a new page of the printed report.")}</p>;
  if (b.type === "sign") return <Signers of={b.sign ?? []} set={(sign) => set({ sign })} />;
  const slots = [...PLACES.map(([value, l]) => ({ value, label: t(l) })), ...(r.values ?? []).map((v) => ({ value: v.id, label: v.measure.label })), ...ofCase(subjects)];
  if (b.type === "heading") return <>
    <label className="fb-prop"><span>{t("Heading")}</span><input autoFocus value={b.text ?? ""} onChange={(x) => set({ text: x.target.value })} /></label>
    <div className="fb-prop"><span>{t("Put a live value in it")}</span><Dropdown value={undefined} placeholder="Choose" options={slots} onChange={(v) => v && set({ text: `${b.text ?? ""} {{${v}}}`.trim() })} /></div></>;
  if (b.type === "text") return <Text r={r} b={b} slots={slots} subjects={subjects} set={set} setReport={setReport} />;
  const w = b.data!;
  return <>
    <label className="fb-prop"><span>{t("Title above it")}</span><input value={w.title} onChange={(x) => set({ data: { ...w, title: x.target.value } })} /></label>
    <WidgetEditor w={w} subjects={subjects} onChange={(p) => set({ data: { ...w, ...p } })} />
    {!!r.ask?.length && <Toggle label={t("Follows the questions asked when it is run")} on={!b.free} set={(v) => set({ free: v ? undefined : true })} />}
    {b.free && <p className="small muted">{t("It always shows the period set for the report and every organisation. For all years choose “No period: all cases” above.")}</p>}
  </>;
}

function Text({ r, b, slots, subjects, set, setReport }: P & { slots: { value: string; label: string }[] }) {
  const values = r.values ?? [];
  const put = (id: string, m: Partial<Measure>) => setReport({ values: values.map((v) => (v.id === id ? { ...v, measure: { ...v.measure, ...m } } : v)) });
  const add = () => {
    const id = nextValue(r), text = (b.text ?? "").trimEnd();
    setReport({ values: [...values, { id, measure: { label: t("Number of cases"), agg: "count", process: subjects.length === 1 ? subjects[0].key : undefined } }], blocks: r.blocks!.map((x) => (x.id === b.id ? { ...x, text: `${text}${text ? " " : ""}{{${id}}}` } : x)) });
  };
  const here = values.filter((v) => (b.text ?? "").includes(`{{${v.id}}}`));
  return <>
    <div className="fb-prop"><span>{t("Text")}</span><RichEdit label={t("Text")} rows={9} value={b.text ?? ""} slots={slots} onChange={(text) => set({ text })} /></div>
    <p className="small muted">{t("Words in {{ }} are filled in when the report is run. Choose them from “Put in data”.")}</p>
    <div className="fb-prop"><span>{t("Figures counted for this text")}</span>
      <div className="rb-vals">{here.map((v) => <ValueEdit key={v.id} v={v} subjects={subjects} set={(m) => put(v.id, m)} />)}</div>
      <button type="button" className="link small" onClick={add}>+ {t("Count or add up something")}</button></div>
  </>;
}

/** One figure of a text: what is counted, of which cases. */
function ValueEdit({ v, subjects, set }: { v: Value; subjects: Subject[]; set: (m: Partial<Measure>) => void }) {
  const m = v.measure, fields = dashFields(subjects, m.process, false);
  return (
    <details><summary><b>{m.label}</b> <span className="muted">{`{{${v.id}}}`}</span></summary><div>
      <label className="fb-prop"><span>{t("What it is called")}</span><input value={m.label} onChange={(x) => set({ label: x.target.value })} /></label>
      <div className="fb-prop"><span>{t("About")}</span><Dropdown options={[{ value: "", label: t("All case types") }, ...subjects.map((s) => ({ value: s.key, label: s.name }))]} value={m.process ?? ""} placeholder="All case types" onChange={(p) => set({ process: p || undefined, where: undefined, field: m.agg === "count" ? undefined : m.field })} /></div>
      <div className="fb-prop"><span>{t("What is worked out")}</span>
        <Dropdown options={AGGS.map((a) => ({ ...a, label: t(a.label) }))} value={m.agg} onChange={(agg) => agg && set({ agg, field: fieldFor(agg, m.field, fieldsOf(agg, fields)) })} />
        {m.agg !== "count" && <Dropdown options={fieldsOf(m.agg, fields)} value={m.field} placeholder="Of" onChange={(field) => set({ field })} />}</div>
      <div className="fb-prop"><span>{t("Only where")}</span><RuleList rules={m.where} fields={fields} onChange={(where) => set({ where })} /></div>
    </div></details>
  );
}

function Signers({ of, set }: { of: Signer[]; set: (s: Signer[]) => void }) {
  const put = (i: number, p: Partial<Signer>) => set(of.map((s, n) => (n === i ? { ...s, ...p } : s)));
  return <div className="rb-vals">{of.map((s, i) => <div key={i} className="rb-sg">
    <input aria-label={t("Signs as")} placeholder={t("Signs as, for example: prepared by")} value={s.role ?? ""} onChange={(x) => put(i, { role: x.target.value || undefined })} />
    <input aria-label={t("Name")} placeholder={t("Name (empty: a dotted line)")} value={s.name ?? ""} onChange={(x) => put(i, { name: x.target.value || undefined })} />
    <input aria-label={t("Position")} placeholder={t("Position")} value={s.post ?? ""} onChange={(x) => put(i, { post: x.target.value || undefined })} />
    {of.length > 1 && <button type="button" className="link small danger" onClick={() => set(of.filter((_, n) => n !== i))}>{t("Remove")}</button>}</div>)}
    <button type="button" className="link small" onClick={() => set([...of, {}])}>+ {t("Another person")}</button></div>;
}
