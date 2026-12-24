"use client";
// The case data of an app: every field in one short line on the left, what
// can be set about the chosen one on the right. Dragging changes the order.
// Every question of the forms is here by itself (backend/internal/app/formdata.go):
// its kind and choices are changed on the form, its name for the office, its
// personal-data class and where it shows are changed here.
import { useState } from "react";
import { DataFieldDef, DataRuleDef, Field } from "@/lib/api";
import { nextWhen, whenFilled } from "@lowcode/core/cond";
import { dataColumns, formColumns } from "@lowcode/core/datafields";
import { t } from "@/lib/i18n";
import { usePurposes } from "@/lib/privacy";
import { tx } from "@lowcode/core/text";
import { fieldKey } from "@lowcode/core/keys";
import Link from "@/components/TLink";
import Dropdown from "@lowcode/ui/Dropdown";
import { UsedIn } from "@/components/Kept";
import { RowProps } from "@lowcode/forms/StartRows";
import ChoiceSource from "@lowcode/forms/ChoiceSource";
import { ColumnsEditor, NumberLook } from "@lowcode/forms/FieldParts";
import { Toggle } from "@lowcode/ui/Toggle";
import { CondPicker, DatePicker, FormulaPicker, PickField } from "@lowcode/ui/Pickers";

const TYPES: [string, string][] = [["text", "Text"], ["longtext", "Long text"], ["number", "Number"], ["money", "Amount"], ["date", "Date"], ["boolean", "Yes / no"],
  ["enum", "Choice from a list"], ["table", "Table (rows)"], ["list", "List of values"], ["user", "Person"], ["org", "Organisation"], ["reference", "Link to another case"], ["file", "File"]];
const typeOf = (f: DataFieldDef) => (f.type === "list" && f.columns?.length ? "table" : f.type);
export const typeWords = (f: DataFieldDef) => t(TYPES.find(([k]) => k === typeOf(f))?.[1] ?? f.type);

const asField = (f: DataFieldDef) => ({ ...f, type: f.type === "enum" ? "select" : f.type }) as Field;

export default function DataFields({ data, process, stages, picks, forms = [], disabled, onChange }: {
  /** the forms the case type uses, for their names */ forms?: { key: string; name: string }[];
  /** case type, to tell where a field is used */ process?: string;
  data: DataFieldDef[]; stages: { value: string; label: string }[]; picks: PickField[]; disabled?: boolean; onChange: (d: DataFieldDef[]) => void;
}) {
  const purposes = usePurposes();
  const [sel, setSel] = useState(0);
  const [q, setQ] = useState("");
  const [drag, setDrag] = useState<number>();
  const [over, setOver] = useState<number>();
  const f = data[sel];
  const set = (p: Partial<DataFieldDef>) => onChange(data.map((x, i) => (i === sel ? { ...x, ...p } : x)));
  const formOf = (x: DataFieldDef) => (x.form ? forms.find((y) => y.key === x.form)?.name ?? x.form : undefined);
  // questions of the forms are data too: a field made here never takes the name of one
  const newKey = (label: string, skip = -1) => fieldKey(label, "field", [...data.filter((_, j) => j !== skip).map((x) => x.key), ...picks.map((x) => x.value).filter((k) => k !== data[skip]?.key)]);
  const add = () => {
    const at = f ? sel + 1 : data.length;
    const n = data.slice(); n.splice(at, 0, { key: newKey(""), label: "", type: "text" });
    onChange(n); setSel(at); setQ("");
    setTimeout(() => document.querySelector<HTMLInputElement>(".md-side input")?.focus(), 30);
  };
  const drop = (at: number) => {
    if (drag === undefined || drag === at) return;
    const n = data.slice(); const [x] = n.splice(drag, 1); const to = drag < at ? at - 1 : at; n.splice(to, 0, x); onChange(n); setSel(to);
  };
  const retype = (v: string) => set({ type: v === "table" ? "list" : v, calc: undefined, columns: v === "table" ? f.columns?.length ? f.columns : [{ key: "item", label: t("Item"), type: "text" }, { key: "amount", label: t("Amount"), type: "money" }] : undefined,
    from: v === "enum" ? f.from : undefined, other: v === "enum" ? f.other : undefined, options: v === "enum" && !f.from ? f.options?.length ? f.options : [{ value: "option", label: t("Option A") }] : undefined });
  const shown = data.map((x, i) => ({ x, i })).filter(({ x }) => !q || `${x.label} ${x.key}`.toLowerCase().includes(q.toLowerCase()));
  return (
    <>
    <p className="muted small data-about">{t("Every question of the forms is data of the case by itself. Here you give it the name the office uses, say whether it is personal data, and where it shows. Add a field only for data that no form asks for.")}</p>
    <div className="md2">
      <div className="md-list">
        <div className="md-bar">
          <input type="search" value={q} placeholder={`${t("Search")} (${data.length})`} aria-label={t("Search")} onChange={(e) => setQ(e.target.value)} />
          {!disabled && <button type="button" className="btn-s" onClick={add}>+ {t("Add field")}</button>}
        </div>
        <ul>
          {shown.map(({ x, i }) => (
            <li key={i} className={(i === sel ? "on" : "") + (over === i ? " drop" : "")} draggable={!disabled && !q}
              onDragStart={() => setDrag(i)} onDragEnd={() => { setDrag(undefined); setOver(undefined); }}
              onDragOver={(e) => { if (drag !== undefined) { e.preventDefault(); setOver(i); } }} onDrop={(e) => { e.preventDefault(); drop(i); }}>
              <button type="button" aria-current={i === sel || undefined} onClick={() => setSel(i)}>
                <span className="md-n">{x.label || <i className="muted">{t("No name yet")}</i>}{x.required && <b className="req"> *</b>}</span>
                <span className="md-t">{typeWords(x)}{x.calc ? `, ${t("Calculated")}` : ""}{x.form ? `, ${formOf(x)}` : ""}</span>
                {x.personal && <span className="tag">{t(x.purpose ? "Personal" : "Personal, no purpose")}</span>}
                {x.summary && <span className="tag">{t("In the header")}</span>}
              </button>
            </li>
          ))}
          {!shown.length && <li className="md-none">{t(data.length ? "No results" : "No case data yet")}</li>}
        </ul>
      </div>
      <aside className="md-side fb-props">
        {!f ? <p className="muted">{t("Choose a field, or add one.")}</p> : <>
          <div className="fb-prop"><span>{t("Label")}</span><input value={f.label} disabled={disabled}
            onChange={(e) => set({ label: e.target.value, ...(f.form ? { named: true } : !f.key || /^field\d*$/.test(f.key) ? { key: newKey(e.target.value, sel) } : {}) })} /></div>
          <div className="fb-prop"><span>{t("Name in English")}</span><input value={f.labelEn ?? ""} disabled={disabled} onChange={(e) => set({ labelEn: e.target.value || undefined })} /></div>
          <div className="fb-prop dev-only"><span>{t("Key")}</span><input className="mono" value={f.key} disabled={disabled || !!f.form} onChange={(e) => set({ key: e.target.value.replace(/[^\w]/g, "") })} /></div>
          {f.form ? <p className="small muted">{t("A question of the form")} <Link href={`/designer/forms/${f.form}`}>{formOf(f)}</Link>, {typeWords(f)}. {t("Its kind, choices and checks are changed there.")}</p> : <>
          <div className="fb-prop"><span>{t("Type")}</span><Dropdown options={TYPES.filter(([k]) => k !== "file" || f.type === "file").map(([value, l]) => ({ value, label: t(l) }))} value={typeOf(f)} disabled={disabled} onChange={(v) => v && retype(v)} /></div>
          {f.type === "enum" && <ChoiceSource key={f.key} f={asField(f)} beside={data.map(asField)} disabled={disabled} onChange={set} />}
          {typeOf(f) === "table" && <ColumnsEditor inForm={false} key={f.key} cols={formColumns(f.columns)} outer={data.map(asField)} disabled={disabled} above={picks.filter((p) => !p.value.includes(":"))} onChange={(c) => set({ columns: dataColumns(c) })} />}
          {typeOf(f) === "table" && <RowProps start={false} disabled={disabled} f={{ columns: formColumns(f.columns), groupBy: f.groupBy, rowNo: f.rowNo }} upd={(p) => set(p as Partial<DataFieldDef>)} />}
          {f.type === "date" ? <div className="fb-prop"><span>{t("Calculated from")}</span><DatePicker key={f.key} disabled={disabled} fields={picks.filter((x) => x.value !== f.key)} expr={f.calc} onChange={(x) => set({ calc: x, ...(x ? { required: false } : {}) })} /></div>
            : ["number", "money"].includes(f.type) || f.calc
            ? <div className="fb-prop"><span>{t("Calculated from")}</span><FormulaPicker key={f.key} disabled={disabled} fields={picks.filter((x) => x.value !== f.key)} expr={f.calc} onChange={(x) => set({ calc: x, ...(x ? { required: false } : {}) })} /></div> : null}
          {["number", "money"].includes(f.type) && <NumberLook f={f} disabled={disabled} onChange={set} />}
          {f.unit && <div className="fb-prop"><span>{t("Unit")} ({t("English")})</span><input value={f.unitEn ?? ""} maxLength={40} disabled={disabled} onChange={(e) => set({ unitEn: e.target.value || undefined })} /></div>}
          {!f.calc && <Toggle label={t("Required")} disabled={disabled} on={!!f.required} set={(v) => set({ required: v || undefined, ...(v ? {} : { requiredIn: undefined }) })} />}
          {f.required && !f.calc && stages.length > 0 && <div className="fb-prop"><span>{t("Required in")}</span><Dropdown multiple options={stages} value={f.requiredIn ?? []} disabled={disabled} onChange={(x) => set({ requiredIn: x })} placeholder={t("Any stage")} /></div>}
          </>}
          <Toggle label={t("Show in the case header")} disabled={disabled} on={!!f.summary} set={(v) => set({ summary: v || undefined })} />
          {f.type === "org" && <Toggle label={t("Case organisation")} disabled={disabled} on={!!f.caseOrganization} set={(v) => set({ caseOrganization: v || undefined })} />}
          <div className="fb-prop"><span>{t("Personal data")}</span><Dropdown disabled={disabled} options={[{ value: "", label: t("No") }, { value: "personal", label: t("Yes") }, { value: "sensitive", label: t("Yes, sensitive (health, belief, biometrics …)") }]} value={f.personal ?? ""} placeholder={t("No")} onChange={(v) => set({ personal: v || undefined, ...(v ? {} : { purpose: undefined }) })} /></div>
          {f.personal && <div className="fb-prop"><span>{t("Used for")}</span><Dropdown disabled={disabled} options={(purposes ?? []).filter((p) => !p.off || p.key === f.purpose).map((p) => ({ value: p.key, label: tx(p.name) }))} value={f.purpose} placeholder={t(purposes?.length ? "Choose a purpose" : "No purposes yet: Admin, Personal data")} onChange={(v) => set({ purpose: v || undefined })} /></div>}
          <div className="fb-prop"><span>{t("Helper text")}</span><input value={f.help ?? ""} disabled={disabled} onChange={(e) => set({ help: e.target.value || undefined })} /></div>
          {process && f.key && <UsedIn kind="field" id={`${process}.${f.key}`} />}
          {!disabled && !f.form && <button type="button" className="link danger" onClick={() => { onChange(data.filter((_, j) => j !== sel)); setSel(Math.max(0, sel - 1)); }}>{t("Remove field")}</button>}
        </>}
      </aside>
    </div>
    </>
  );
}

/** Rules across fields, each written as a sentence: when … it must be true that … or else say … */
export function DataRules({ rules, picks, disabled, onChange }: { rules: DataRuleDef[]; picks: PickField[]; disabled?: boolean; onChange: (r: DataRuleDef[]) => void }) {
  const [open, setOpen] = useState(-1);
  const set = (i: number, p: Partial<DataRuleDef>) => onChange(rules.map((r, j) => (j === i ? { ...r, ...p } : r)));
  return (
    <section className="mt">
      <h3>{t("Validation rules")}</h3>
      <p className="muted small">{t("Checked every time the case is saved, whichever form was used.")}</p>
      {rules.map((r, i) => (
        <div key={i} className={"fc" + (open === i ? " on" : "")}>
          <button type="button" className="fc-h" aria-expanded={open === i} onClick={() => setOpen(open === i ? -1 : i)}><span>{r.message || <i className="muted">{t("No message yet")}</i>}</span></button>
          {open === i && <div className="data-rule">
          <div className="fb-prop"><span>{t("Must be true")}</span><CondPicker disabled={disabled} fields={picks} expr={r.check} onChange={(x) => set(i, { check: x ?? "", when: nextWhen(r, x ?? "") })} /></div>
          <div className="fb-prop"><span>{t("Only when")}</span><CondPicker disabled={disabled} fields={picks} expr={r.when} onChange={(x) => set(i, { when: x })} />
            {!!r.when && r.when === whenFilled(r.check) && <div className="small muted">{t("Added by itself, so an empty field does not break the rule. Remove it to check every time.")}</div>}
            {!disabled && !r.when && whenFilled(r.check) && <button type="button" className="link" onClick={() => set(i, { when: whenFilled(r.check) })}>{t("Check only when both are filled in")}</button>}</div>
          <div className="fb-prop"><span>{t("Message when it is not")}</span><input disabled={disabled} value={r.message} onChange={(x) => set(i, { message: x.target.value })} />
            {!disabled && <button type="button" className="link danger" onClick={() => onChange(rules.filter((_, j) => j !== i))}>{t("Remove")}</button>}</div>
          </div>}
        </div>
      ))}
      {!disabled && <button type="button" className="btn-s" onClick={() => { onChange([...rules, { check: "", message: "" }]); setOpen(rules.length); }}>+ {t("Add rule")}</button>}
    </section>
  );
}
