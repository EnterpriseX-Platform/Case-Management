"use client";
// Other versions of a micro app for some of its cases: a table of rules read
// from the top, the last line being the version chosen above.
import { useEffect, useState } from "react";
import Dropdown from "@lowcode/ui/Dropdown";
import { Toggle } from "@lowcode/ui/Toggle";
import { api, AskedField, Version } from "@/lib/api";
import type { AppPart } from "@/lib/app";
import { move } from "@/lib/appdraft";
import { fiscal, t } from "@/lib/i18n";
import { PartPick, PickRule, ruleText, saysNothing } from "@/lib/pick";
import { useLoad } from "@lowcode/core/useLoad";

const CHOICE = ["select", "radio", "enum"], AMOUNT = ["number", "money"];

function Amount({ value, label, disabled, set }: { value?: number; label: string; disabled: boolean; set: (n?: number) => void }) {
  const [s, setS] = useState(value === undefined ? "" : String(value));
  useEffect(() => setS((x) => ((x === "" ? undefined : Number(x)) === value ? x : value === undefined ? "" : String(value))), [value]); // the lines were moved
  return <input className="r" inputMode="decimal" aria-label={label} placeholder={label} disabled={disabled} value={s} onChange={(x) => { const v = x.target.value.replace(/[^\d.]/g, ""); setS(v); set(v === "" || Number.isNaN(Number(v)) ? undefined : Number(v)); }} />;
}

export default function VersionRules({ p, versions, set, readOnly }: { p: AppPart; versions: Version[]; set: (p: AppPart) => void; readOnly: boolean }) {
  const { data: asked } = useLoad(() => api.get<AskedField[]>(`/api/versions/${p.versionId}/asked`).catch(() => [] as AskedField[]), [p.versionId]);
  const k = p.pick;
  const ch = (x: Partial<PartPick>) => set({ ...p, pick: { ...k!, ...x } });
  const rules = k?.rules ?? [];
  const put = (i: number, x: Partial<PickRule>) => ch({ rules: rules.map((r, j) => (j === i ? { ...r, ...x } : r)) });
  const start = (asked ?? []).filter((f) => f.start);
  const lines = (types: string[]) => [{ value: "", label: t("None") }, ...start.filter((f) => types.includes(f.type)).map((f) => ({ value: f.key, label: f.label || f.key }))];
  const kinds = start.find((f) => f.key === k?.kind)?.options ?? [];
  const amount = start.find((f) => f.key === k?.amount);
  const now = new Date().getFullYear();
  const years = Array.from(new Set([now - 1, now, now + 1, now + 2, now + 3, ...rules.flatMap((r) => (r.year ? [r.year] : []))])).sort();
  const first = (types: string[]) => start.find((f) => types.includes(f.type))?.key;
  const add = () => { const v = versions.find((x) => x.id !== p.versionId) ?? versions[0]; if (v) ch({ rules: [...rules, { versionId: v.id, versionNo: v.no }] }); };
  return <div className="vr">
    <Toggle label={t("Use other versions for some cases")} on={!!k?.on} disabled={readOnly} set={(on) => set({ ...p, pick: k ? { ...k, on } : { on, kind: first(CHOICE), amount: first(AMOUNT), rules: [] } })} />
    {k?.on && <>
      <p className="small muted">{t("Read from the top: the first line that fits decides. Who opens a case answers these questions first. Open cases stay on their version.")}</p>
      <div className="row2">
        <div className="fld"><span className="fld-l">{t("Question about the type of request")}</span><Dropdown a={{ "aria-label": t("Question about the type of request") }} disabled={readOnly} value={k.kind ?? ""} options={lines(CHOICE)} onChange={(v) => ch({ kind: v || undefined, rules: rules.map((r) => ({ ...r, value: undefined })) })} /></div>
        <div className="fld"><span className="fld-l">{t("Question about the amount")}</span><Dropdown a={{ "aria-label": t("Question about the amount") }} disabled={readOnly} value={k.amount ?? ""} options={lines(AMOUNT)} onChange={(v) => ch({ amount: v || undefined, rules: v ? rules : rules.map((r) => ({ ...r, min: undefined, max: undefined })) })} /></div>
      </div>
      <div className="vr-t" role="table" aria-label={t("Rules for the version")}>
        {rules.map((r, i) => <div role="row" className="vr-r" key={`${rules.length}.${i}.${r.versionId}.${r.value ?? ""}`} aria-label={`${i + 1}. ${ruleText(r, kinds, amount)}`}>
          <span role="cell" className="vr-n">{i + 1}</span>
          {k.kind && <span role="cell"><small>{t("Type of request")}</small><Dropdown a={{ "aria-label": t("Type of request") }} disabled={readOnly} value={r.value ?? ""} options={[{ value: "", label: t("Any") }, ...kinds]} onChange={(v) => put(i, { value: v || undefined })} /></span>}
          <span role="cell"><small>{t("Fiscal year")}</small><Dropdown a={{ "aria-label": t("Fiscal year") }} disabled={readOnly} value={r.year ? String(r.year) : ""} options={[{ value: "", label: t("Any year") }, ...years.map((y) => ({ value: String(y), label: fiscal(y) }))]} onChange={(v) => put(i, { year: v ? Number(v) : undefined })} /></span>
          {k.amount && <span role="cell"><small>{t("Amount")}</small><span className="vr-a"><Amount label={t("from")} value={r.min} disabled={readOnly} set={(min) => put(i, { min })} /><Amount label={t("at most")} value={r.max} disabled={readOnly} set={(max) => put(i, { max })} /></span></span>}
          <span role="cell"><small>{t("Uses")}</small><Dropdown a={{ "aria-label": t("Version") }} disabled={readOnly} value={r.versionId} options={versions.map((v) => ({ value: v.id, label: `${t("Version")} ${v.no}` }))} onChange={(v) => { const x = versions.find((y) => y.id === v); if (x) put(i, { versionId: x.id, versionNo: x.no }); }} /></span>
          {!readOnly && <span role="cell" className="nf-a">
            <button className="btn-s" disabled={i === 0} aria-label={t("Move up")} onClick={() => ch({ rules: move(rules, i, -1) })}>↑</button>
            <button className="btn-s" disabled={i === rules.length - 1} aria-label={t("Move down")} onClick={() => ch({ rules: move(rules, i, 1) })}>↓</button>
            <button className="btn-s" aria-label={t("Remove")} onClick={() => ch({ rules: rules.filter((_, j) => j !== i) })}>×</button></span>}
          {saysNothing(r) && <span className="ferr" role="cell">{t("Choose at least one condition")}</span>}
        </div>)}
        <div role="row" className="vr-r vr-else"><span role="cell" className="vr-n">{rules.length + 1}</span><span role="cell">{t("All other cases")}: <b>{t("Version")} {p.versionNo}</b></span></div>
      </div>
      {!readOnly && <button className="btn-s" disabled={versions.length < 2} onClick={add}>{t("Add a rule")}</button>}
      {versions.length < 2 && <p className="small muted">{t("This micro app has only one version. Make another version of it first.")}</p>}
    </>}
  </div>;
}
