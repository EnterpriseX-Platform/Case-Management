"use client";
// How much may be asked of a system at once, and how long we wait.
import { Field } from "@/components/ui";
import { t } from "@/lib/i18n";
import { LIMITS, type Limits as Of, type Source } from "@/lib/linked";

const WORDS: Record<keyof Of, string> = {
  readSeconds: "Longest wait for reading (seconds)", writeSeconds: "Longest wait for writing (seconds)", rows: "Most rows on a page", kb: "Largest answer (KB)",
  together: "Calls at the same time", pauseAfter: "Failures in a row before a pause", pauseSeconds: "First pause (seconds)",
};
export default function Limits({ s, set }: { s: Source; set: (p: Partial<Source>) => void }) {
  return <section className="card"><div className="ox-h"><h2>{t("Limits")}</h2><span className="small muted">{t("for each server process")}</span></div>
    <div className="row3">{LIMITS.map(({ key, usual, most }) => <Field key={key} label={t(WORDS[key])} hint={`${t("at most")} ${most.toLocaleString()}`}>
      <input inputMode="numeric" placeholder={String(usual)} value={s.limits?.[key] || ""} aria-invalid={(s.limits?.[key] ?? 0) > most || undefined} onChange={(x) => set({ limits: { ...s.limits, [key]: Number(x.target.value.replace(/\D/g, "").slice(0, 5)) } })} /></Field>)}</div>
  </section>;
}
