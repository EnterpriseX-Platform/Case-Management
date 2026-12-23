"use client";
// How a group gives points: the criteria with their weights, the marks, and
// who confirms the outcome. Part of the settings of a step.
import type { Panel } from "./types";
import { t } from "@lowcode/core/i18n";
import { identKey } from "@lowcode/core/keys";
import { badRules, Criterion, scaleOf, ScoreRules, weights } from "./scores";
import Dropdown from "@lowcode/ui/Dropdown";
import { PickField } from "@lowcode/ui/Pickers";

type Opt = { value: string; label: string; hint?: string };
const num = (x: string) => (x === "" ? undefined : Number(x));

/** Points out of five for two criteria: something to change, not an empty page. */
export const START: ScoreRules = { scale: 5, pass: 60, criteria: [{ key: "c1", name: "", weight: 50 }, { key: "c2", name: "", weight: 50 }] };

export default function ScoreSetup({ p, set, roles, fields, amounts, disabled }: { p: Panel; set: (x: Partial<Panel>) => void; roles: Opt[]; fields: PickField[]; amounts: Opt[]; disabled?: boolean }) {
  const cs = p.criteria ?? [], sum = weights(p), bad = badRules(p);
  const put = (i: number, x: Partial<Criterion>) => set({ criteria: cs.map((c, j) => (j === i ? { ...c, ...x } : c)) });
  const n = (label: string, v: number | undefined, on: (x?: number) => void, max?: number, hint?: string) =>
    <label className="gs-upto"><span className="small muted">{t(label)}</span><input type="number" min={0} max={max} step="any" disabled={disabled} value={v ?? ""} placeholder={hint && t(hint)} onChange={(x) => on(num(x.target.value))} /></label>;
  return <>
    <div className="lbl">{t("Criteria")}</div>
    <div className="gs-levels">
      {cs.map((c, i) => (
        <div key={c.key} className="gs-level fl-crit">
          <span className="gs-no">{i + 1}</span>
          <input value={c.name} disabled={disabled} aria-label={`${t("Criterion")} ${i + 1}`} placeholder={t("What is judged")} onChange={(x) => put(i, { name: x.target.value })} />
          <button type="button" className="pk-x" disabled={disabled || cs.length < 2} aria-label={t("Remove")} onClick={() => set({ criteria: cs.filter((_, j) => j !== i) })}>×</button>
          <div className="fl-crit-n">
            {n("Weight", c.weight || undefined, (x) => put(i, { weight: x ?? 0 }))}
            {n("Lowest average", c.min, (x) => put(i, { min: x }), scaleOf(p), "None")}
          </div>
          <input className="fl-crit-h" value={c.help ?? ""} disabled={disabled} aria-label={`${t("What the points mean")} ${i + 1}`} placeholder={t("What the points mean")} onChange={(x) => put(i, { help: x.target.value || undefined })} />
        </div>
      ))}
      {!disabled && <button type="button" className="link" onClick={() => set({ criteria: [...cs, { key: identKey("", "c", cs.map((c) => c.key).concat("c")), name: "", weight: 10 }] })}>+ {t("Add a criterion")}</button>}
    </div>
    <div className="small muted">{t("Weights together")}: {sum}{sum !== 100 && `, ${t("They need not be 100: each counts by its share.")}`}</div>
    <div className="fl-crit-n">
      {n("Most points per criterion", p.scale, (scale) => set({ scale }), undefined, "100")}
      {n("Pass mark (of 100)", p.pass, (pass) => set({ pass }), 100)}
      {n("With conditions from (of 100)", p.cond, (cond) => set({ cond }), 100, "Not used")}
      {n("Members who must answer", p.quorum || undefined, (x) => set({ quorum: x ? Math.floor(x) : undefined }), undefined, "Everybody")}
    </div>
    {bad && <div className="ferr">{t(bad)}</div>}
    <div className="lbl">{t("Who confirms the outcome")}</div>
    <Dropdown disabled={disabled} options={roles} value={p.chair} allowCustom placeholder="Nobody: the marks decide" onChange={(x) => set({ chair: x || undefined })} />
    <div className="small muted">{t(p.chair ? "They see all points and may change the outcome, with a reason. They are asked as soon as enough members have answered." : "The step ends as soon as enough members have answered.")}</div>
    <div className="lbl">{t("Who may read the points of each member")}</div>
    <Dropdown multiple disabled={disabled} options={roles} value={p.seenBy ?? []} placeholder="Only those who manage the case" onChange={(x: string[]) => set({ seenBy: x.length ? x : undefined })} />
    <label className="chk"><input type="checkbox" disabled={disabled} checked={!!p.tellRequester} onChange={(x) => set({ tellRequester: x.target.checked || undefined })} /><span>{t("Whoever opened the case sees the outcome and the average, never who gave what")}</span></label>
    <details><summary>{t("Names of the outcomes")}</summary>
      {(["passed", "conditions", "failed"] as const).filter((k) => k !== "conditions" || p.cond !== undefined).map((k) => <label key={k} className="gs-upto"><span className="small muted">{t({ passed: "Pass", conditions: "Pass with conditions", failed: "Not pass" }[k])}</span>
        <input value={p[k] ?? ""} disabled={disabled} placeholder={t({ passed: "Pass", conditions: "Pass with conditions", failed: "Not pass" }[k])} onChange={(x) => set({ [k]: x.target.value || undefined })} /></label>)}
      <div className="lbl">{t("Put the score in")}</div>
      <Dropdown disabled={disabled} options={amounts} value={p.scoreField} placeholder="Not stored" onChange={(x) => set({ scoreField: x || undefined })} />
      <div className="lbl">{t("Put the name of the outcome in")}</div>
      <Dropdown disabled={disabled} options={fields.filter((f) => f.type === "text").map((f) => ({ value: f.value, label: f.label }))} value={p.outcomeField} placeholder="Not stored" onChange={(x) => set({ outcomeField: x || undefined })} />
    </details>
  </>;
}
