"use client";
// The stages of a flow that was drawn: which steps belong to them is settled in
// the drawing, how they are called and coloured is settled here.
import { useEffect, useState } from "react";
import { api, type CaseModel, type StageDef } from "@/lib/api";
import { t } from "@/lib/i18n";
import { withWords } from "@/lib/stagewords";
import { PublicStage, StageEn } from "@/components/PublicStage";
import { Err } from "@/components/ui";
import { TonePick } from "@lowcode/ui/Tone";
import { useUnsaved } from "@lowcode/ui/useUnsaved";

export default function StageWords({ vid, model, draft, onSaved }: { vid: string; model: CaseModel; draft: boolean; onSaved: () => void }) {
  const [stages, setStages] = useState<StageDef[]>(model.stages ?? []), [dirty, setDirty] = useState(false), [e, setE] = useState<string>(), [msg, setMsg] = useState<string>();
  useEffect(() => { setStages(model.stages ?? []); setDirty(false); }, [model]);
  const unsaved = useUnsaved(dirty);
  const set = (i: number, p: Partial<StageDef>) => { setStages(stages.map((x, j) => (j === i ? { ...x, ...p } : x))); setDirty(true); setMsg(undefined); };
  const save = async () => {
    try {
      const now = await api.get<CaseModel>(`/api/versions/${vid}/model`); // the rest of the case data may have changed meanwhile
      await api.put(`/api/versions/${vid}/model`, { ...now, stages: withWords(now.stages ?? [], stages) });
      setE(undefined); setDirty(false); setMsg(t("Saved")); onSaved();
    } catch (x) { setE((x as Error).message); }
  };
  return (
    <section className="card mt st-w">
      <div className="pg-dash bk-h"><h3>{t("Stages")}</h3>{draft && <button type="button" className="btn" disabled={!dirty} onClick={save}>{t("Save")}</button>}</div>
      <Err e={e} />{msg && <div className="ok">{msg}</div>}{unsaved}
      <table className="tbl map">
        <thead><tr><th>{t("Colour")}</th><th>{t("Name")}</th><th>{t("Name in English")}</th><th>{t("Name shown to the applicant")}</th></tr></thead>
        <tbody>{stages.map((s, i) => <tr key={s.key}>
          <td><TonePick value={s.color} label={s.name} disabled={!draft} onChange={(color) => set(i, { color })} /></td>
          <td>{draft ? <input value={s.name} aria-label={t("Stage name")} onChange={(x) => set(i, { name: x.target.value })} /> : s.name}</td>
          <td>{draft ? <StageEn value={s.nameEn} name={s.name} onChange={(nameEn) => set(i, { nameEn })} /> : s.nameEn}</td>
          <td><PublicStage value={s.publicName} name={s.name} disabled={!draft} onChange={(publicName) => set(i, { publicName })} /></td>
        </tr>)}</tbody>
      </table>
    </section>
  );
}
