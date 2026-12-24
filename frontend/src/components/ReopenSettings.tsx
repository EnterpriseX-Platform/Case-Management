"use client";
// The setting of a case type: may a closed case be opened again, by whom, for
// how long, and at which steps it goes on. Part of the version.
import { useState } from "react";
import { Err, Field } from "@/components/ui";
import { api, type ReopenRules, type Step } from "@/lib/api";
import { t } from "@/lib/i18n";
import { roleOptions } from "@/lib/rolenames";
import { said } from "@lowcode/core/said";
import Dropdown from "@lowcode/ui/Dropdown";
import { Toggle } from "@lowcode/ui/Toggle";
import { useUnsaved } from "@lowcode/ui/useUnsaved";

export default function ReopenSettings({ vid, value, steps, roles, disabled, onSaved }: { vid: string; value?: ReopenRules; steps: Step[]; roles: string[]; disabled?: boolean; onSaved: () => void }) {
  const [c, setC] = useState<ReopenRules | undefined>(value), [dirty, setDirty] = useState(false), [ok, setOk] = useState(false), [e, setE] = useState<string>();
  const guard = useUnsaved(dirty);
  const set = (x?: ReopenRules) => { setC(x); setDirty(true); setOk(false); setE(undefined); };
  const save = () => api.put(`/api/versions/${vid}/reopen`, { reopen: c ?? null }).then(() => { setDirty(false); setOk(true); onSaved(); }).catch((x) => setE(said(x)));
  const name = (k: string) => steps.find((x) => x.nodeId === k)?.name || t("A step without a name");
  return <section className="card">
    {guard}
    <div className="st-h"><h2>{t("Open closed cases again")}</h2>{!disabled && <span className="actions">{ok && <span className="small th-ok" role="status">{t("Saved")}</span>}<button type="button" className="btn-s" disabled={!dirty} onClick={save}>{t("Save")}</button></span>}</div>
    <Err e={e} />
    <div className="st-tg"><Toggle label={t("Let closed cases be opened again")} on={!!c} disabled={disabled} set={(on) => set(on ? { steps: [] } : undefined)} /></div>
    {c && <div className="mt">
      <div className="row2">
        <Field label={t("Who may")}><Dropdown multiple disabled={disabled} value={c.roles ?? []} placeholder={t("Whoever may manage the case")} options={roleOptions([...roles, ...(c.roles ?? [])])} onChange={(x: string[]) => set({ ...c, roles: x.length ? x : undefined })} /></Field>
        <Field label={t("Until how many days after closing")}><input inputMode="numeric" disabled={disabled} value={c.days || ""} placeholder={t("Without limit")} onChange={(x) => set({ ...c, days: Math.min(36500, Number(x.target.value.replace(/\D/g, ""))) || undefined })} /></Field>
      </div>
      <Field label={t("Steps to go on from")}><Dropdown multiple disabled={disabled} value={c.steps} placeholder={t("Choose")} fmt={name} options={steps.map((x) => ({ value: x.nodeId, label: name(x.nodeId) }))} onChange={(x: string[]) => set({ ...c, steps: x })} /></Field>
      <div className="st-tg"><Toggle label={t("Also cancelled cases")} on={!!c.cancelled} disabled={disabled} set={(on) => set({ ...c, cancelled: on || undefined })} /></div>
    </div>}
  </section>;
}
