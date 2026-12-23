"use client";
// The setting of a case type: may a new case begin from an earlier one, what
// is not copied, and what the chain of such cases shows. Part of the version.
import { useState } from "react";
import Dropdown from "@lowcode/ui/Dropdown";
import { Toggle } from "@lowcode/ui/Toggle";
import { Err } from "@/components/ui";
import { useUnsaved } from "@lowcode/ui/useUnsaved";
import { api, AskedField, Continue, ProcessDef } from "@/lib/api";
import { canCopy } from "@/lib/continue";
import { t } from "@/lib/i18n";
import { said } from "@lowcode/core/said";

export default function ContinueSettings({ vid, value, own, types, fields, disabled, onSaved }: { vid: string; value?: Continue; own: string; types: ProcessDef[]; fields: AskedField[]; disabled?: boolean; onSaved: () => void }) {
  const [c, setC] = useState<Continue | undefined>(value);
  const [dirty, setDirty] = useState(false);
  const [ok, setOk] = useState(false);
  const [e, setE] = useState<string>();
  const guard = useUnsaved(dirty);
  const set = (x?: Continue) => { setC(x); setDirty(true); setOk(false); setE(undefined); };
  const save = () => api.put(`/api/versions/${vid}/continue`, { continue: c ?? null }).then(() => { setDirty(false); setOk(true); onSaved(); }).catch((x) => setE(said(x)));
  const skip = c?.skip ?? [], cols = c?.columns ?? [], from = c?.from ?? [];
  const name = (k: string) => types.find((x) => x.key === k)?.name ?? k;
  const label = (k: string) => fields.find((x) => x.key === k)?.label ?? k;
  const start = fields.filter(canCopy);
  const drop = (xs: string[], k: string) => { const n = xs.filter((x) => x !== k); return n.length ? n : undefined; };
  return <section className="card">
    {guard}
    <div className="st-h"><h2>{t("Start from an earlier case")}</h2>{!disabled && <span className="actions">{ok && <span className="small th-ok" role="status">{t("Saved")}</span>}<button className="btn-s" disabled={!dirty} onClick={save}>{t("Save")}</button></span>}</div>
    <p className="muted small">{t("Who opens a new case can choose a finished one. Its answers are filled in, and the cases stay linked year after year.")}</p>
    <Err e={e} />
    <div className="st-tg"><Toggle label={t("Let a new case begin from an earlier one")} on={!!c} disabled={disabled} set={(on) => set(on ? {} : undefined)} /></div>
    {c && <div className="cn-s">
      <fieldset disabled={disabled}><legend>{t("Cases to begin from")}</legend>
        <ul className="cn-l"><li>{name(own)}</li>{from.map((k) => <li key={k}>{name(k)}{!disabled && <button className="btn-s" aria-label={`${t("Remove")} ${name(k)}`} onClick={() => set({ ...c, from: drop(from, k) })}>×</button>}</li>)}</ul>
        {!disabled && <Dropdown a={{ "aria-label": t("Add a case type") }} placeholder={t("Add a case type")} value="" options={types.filter((x) => x.key !== own && !from.includes(x.key)).map((x) => ({ value: x.key, label: x.name }))} onChange={(k) => k && set({ ...c, from: [...from, k] })} />}
        {from.length > 0 && <p className="small muted">{t("Answers are copied where both case types ask the same question.")}</p>}
      </fieldset>
      <fieldset disabled={disabled}><legend>{t("Answers that are copied")}</legend>
        {start.length ? <div className="cn-f">{start.map((f) => <label key={f.key}><input type="checkbox" checked={!skip.includes(f.key)} onChange={(x) => set({ ...c, skip: x.target.checked ? drop(skip, f.key) : [...skip, f.key] })} /> {f.label || f.key}</label>)}</div>
          : <p className="muted">{t("The first step has no form with questions yet.")}</p>}
        <p className="small muted">{t("Files, results of a calculation and what later steps decided are never copied.")}</p>
      </fieldset>
      <fieldset disabled={disabled}><legend>{t("Columns when the years are compared")}</legend>
        <ul className="cn-l">{cols.map((k) => <li key={k}>{label(k)}{!disabled && <button className="btn-s" aria-label={`${t("Remove")} ${label(k)}`} onClick={() => set({ ...c, columns: drop(cols, k) })}>×</button>}</li>)}</ul>
        {!disabled && cols.length < 8 && <Dropdown a={{ "aria-label": t("Add a column") }} placeholder={t("Add a column")} value="" options={fields.filter((f) => !cols.includes(f.key) && !["file", "table"].includes(f.type)).map((f) => ({ value: f.key, label: f.label || f.key }))} onChange={(k) => k && set({ ...c, columns: [...cols, k] })} />}
        <p className="small muted">{t("Year, number, organisation and status are always shown.")}</p>
      </fieldset>
    </div>}
  </section>;
}
