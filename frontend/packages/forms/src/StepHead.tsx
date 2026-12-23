"use client";
// The way through a form that is filled in step by step: where one is, how far it goes, and what is wrong where.
import { t } from "@lowcode/core/i18n";

export type Step = { key: string; title: string; help?: string; /** fields to put right */ bad?: number; /** fields that must be filled in and are not */ left?: number };
export default function StepHead({ steps, at, onGo }: { steps: Step[]; at: number; onGo: (i: number) => void }) {
  const now = steps[at];
  return <nav className="fh" aria-label={t("Steps of this form")}>
    <p className="fh-n">{t("Step")} {at + 1} {t("of")} {steps.length}</p>
    {now?.title && <h2 className="fh-t">{now.title}</h2>}
    {now?.help && <p className="fsection-h">{now.help}</p>}
    <ol>{steps.map((s, i) => <li key={s.key} className={(i === at ? "on" : i < at && !s.left ? "done" : "") + (s.bad ? " bad" : "")}>
      <button type="button" aria-current={i === at ? "step" : undefined} onClick={() => onGo(i)}><span>{s.title || t("Start")}</span>{s.bad ? <small>{t("To fix")} {s.bad}</small> : null}</button></li>)}</ol>
  </nav>;
}
