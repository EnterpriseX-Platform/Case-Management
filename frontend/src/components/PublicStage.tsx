"use client";
// The name of a stage as who applied reads it, in both languages.
import { t } from "@/lib/i18n";
import { part, Text, withPart } from "@lowcode/core/text";

export function PublicStage({ value, name, onChange, disabled }: { value?: Text; name: string; onChange: (x?: Text) => void; disabled?: boolean }) {
  const has = [part(value, "th"), part(value, "en")].filter(Boolean).join(" / ");
  const set = (l: "th" | "en", v: string) => { const x = withPart(value, l, v); onChange(part(x, "th") || part(x, "en") ? { th: part(x, "th"), en: part(x, "en") } : undefined); };
  return (
    <details className="fl-pub"><summary className="small">{t("Applicants see")}: {has || t("the same name")}</summary>
      {(["th", "en"] as const).map((l) => <label key={l} className="small"><span className="muted">{t(l === "th" ? "Thai" : "English")}</span>
        <input value={part(value, l)} disabled={disabled} maxLength={200} placeholder={name} aria-label={`${t("Name shown to the applicant")} (${t(l === "th" ? "Thai" : "English")})`} onChange={(x) => set(l, x.target.value)} /></label>)}
    </details>
  );
}
