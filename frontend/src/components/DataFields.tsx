"use client";
// The case data of an app: every field in one short line on the left, what
// can be set about the chosen one on the right. Dragging changes the order.
import { useState } from "react";
import { DataFieldDef, DataRuleDef } from "@/lib/api";
import { nextWhen, whenFilled } from "@/lib/cond";
import { dataColumns, formColumns } from "@/lib/datafields";
import { t } from "@/lib/i18n";
import { usePurposes } from "@/lib/privacy";
import { tx } from "@/lib/text";
import { identKey } from "@/lib/keys";
import Dropdown from "@/components/Dropdown";
import { UsedIn } from "@/components/Kept";
import { ColumnsEditor, OptionsEditor, Toggle } from "@/components/FieldParts";
import { CondPicker, FormulaPicker, PickField } from "@/components/Pickers";

const TYPES: [string, string][] = [["text", "Text"], ["longtext", "Long text"], ["number", "Number"], ["money", "Amount"], ["date", "Date"], ["boolean", "Yes / no"],
  ["enum", "Choice from a list"], ["table", "Table (rows)"], ["list", "List of values"], ["user", "Person"], ["org", "Organisation"], ["reference", "Link to another case"]];
const typeOf = (f: DataFieldDef) => (f.type === "list" && f.columns?.length ? "table" : f.type);
export const typeWords = (f: DataFieldDef) => t(TYPES.find(([k]) => k === typeOf(f))?.[1] ?? f.type);

export default function DataFields({ data, process, stages, picks, disabled, onChange }: {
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
  const add = () => {
    const at = f ? sel + 1 : data.length;
    const n = data.slice(); n.splice(at, 0, { key: identKey("", "field", data.map((x) => x.key)), label: "", type: "text" });
    onChange(n); setSel(at); setQ("");
    setTimeout(() => document.querySelector<HTMLInputElement>(".md-side input")?.focus(), 30);
  };
  const drop = (at: number) => {
    if (drag === undefined || drag === at) return;
    const n = data.slice(); const [x] = n.splice(drag, 1); const to = drag < at ? at - 1 : at; n.splice(to, 0, x); onChange(n); setSel(to);
  };
  const retype = (v: string) => set({ type: v === "table" ? "list" : v, calc: undefined, columns: v === "table" ? f.columns?.length ? f.columns : [{ key: "item", label: t("Item"), type: "text" }, { key: "amount", label: t("Amount"), type: "money" }] : undefined,
    options: v === "enum" ? f.options?.length ? f.options : [{ value: "option", label: t("Option A") }] : undefined });
  const shown = data.map((x, i) => ({ x, i })).filter(({ x }) => !q || `${x.label} ${x.key}`.toLowerCase().includes(q.toLowerCase()));
  return (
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
                <span className="md-t">{typeWords(x)}{x.calc ? ` · ${t("Calculated")}` : ""}</span>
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
            onChange={(e) => set({ label: e.target.value, ...(!f.key || /^field\d*$/.test(f.key) ? { key: identKey(e.target.value, "field", data.filter((_, j) => j !== sel).map((y) => y.key)) } : {}) })} /></div>
          <div className="fb-prop dev-only"><span>{t("Key")}</span><input className="mono" value={f.key} disabled={disabled} onChange={(e) => set({ key: e.target.value.replace(/[^\w]/g, "") })} /></div>
          <div className="fb-prop"><span>{t("Type")}</span><Dropdown options={TYPES.map(([value, l]) => ({ value, label: t(l) }))} value={typeOf(f)} disabled={disabled} onChange={(v) => v && retype(v)} /></div>
          {f.type === "enum" && <OptionsEditor key={f.key} options={f.options ?? []} disabled={disabled} onChange={(o) => set({ options: o })} />}
          {typeOf(f) === "table" && <ColumnsEditor key={f.key} cols={formColumns(f.columns)} disabled={disabled} above={picks.filter((p) => !p.value.includes(":"))} onChange={(c) => set({ columns: dataColumns(c) })} />}
          {["number", "money"].includes(f.type) || f.calc
            ? <div className="fb-prop"><span>{t("Calculated from")}</span><FormulaPicker key={f.key} disabled={disabled} fields={picks.filter((x) => x.value !== f.key)} expr={f.calc} onChange={(x) => set({ calc: x, ...(x ? { required: false } : {}) })} /></div> : null}
          {!f.calc && <Toggle label={t("Required")} disabled={disabled} on={!!f.required} set={(v) => set({ required: v || undefined, ...(v ? {} : { requiredIn: undefined }) })} />}
          {f.required && !f.calc && stages.length > 0 && <div className="fb-prop"><span>{t("Required in")}</span><Dropdown multiple options={stages} value={f.requiredIn ?? []} disabled={disabled} onChange={(x) => set({ requiredIn: x })} placeholder={t("Any stage")} /></div>}
          <Toggle label={t("Show in the case header")} disabled={disabled} on={!!f.summary} set={(v) => set({ summary: v || undefined })} />
          {f.type === "org" && <Toggle label={t("Case organisation")} disabled={disabled} on={!!f.caseOrganization} set={(v) => set({ caseOrganization: v || undefined })} />}
          <div className="fb-prop"><span>{t("Personal data")}</span><Dropdown disabled={disabled} options={[{ value: "", label: t("No") }, { value: "personal", label: t("Yes") }, { value: "sensitive", label: t("Yes, sensitive (health, belief, biometrics …)") }]} value={f.personal ?? ""} placeholder={t("No")} onChange={(v) => set({ personal: v || undefined, ...(v ? {} : { purpose: undefined }) })} /></div>
          {f.personal && <div className="fb-prop"><span>{t("Used for")}</span><Dropdown disabled={disabled} options={(purposes ?? []).filter((p) => !p.off || p.key === f.purpose).map((p) => ({ value: p.key, label: tx(p.name) }))} value={f.purpose} placeholder={t(purposes?.length ? "Choose a purpose" : "No purposes yet: Admin, Personal data")} onChange={(v) => set({ purpose: v || undefined })} /></div>}
          <div className="fb-prop"><span>{t("Helper text")}</span><input value={f.help ?? ""} disabled={disabled} onChange={(e) => set({ help: e.target.value || undefined })} /></div>
          {process && f.key && <UsedIn kind="field" id={`${process}.${f.key}`} />}
          {!disabled && <button type="button" className="link danger" onClick={() => { onChange(data.filter((_, j) => j !== sel)); setSel(Math.max(0, sel - 1)); }}>{t("Remove field")}</button>}
        </>}
      </aside>
    </div>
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
          {open === i && <div className="dr">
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
