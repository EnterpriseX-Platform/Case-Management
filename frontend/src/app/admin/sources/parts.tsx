"use client";
// What the pages about outside systems share with the tab of an app.
import { Field } from "@/components/ui";
import { t } from "@/lib/i18n";
import type { SourceView } from "@/lib/linked";
import { stateOf } from "@/lib/linked";
import { part, withPart, type Text } from "@lowcode/core/text";
import { clock, fill, reasonText } from "@lowcode/data/words";

/** A name in both languages. */
export function Names({ label, value, set, disabled }: { label: string; value?: Text; set: (v: Text) => void; disabled?: boolean }) {
  return <div className="row2">{(["th", "en"] as const).map((l) => <Field key={l} label={`${label} (${l === "th" ? "ไทย" : "English"})`}><input disabled={disabled} value={part(value, l)} onChange={(x) => set(withPart(value, l, x.target.value))} /></Field>)}</div>;
}

export const KINDS: Record<string, string> = { postgres: "PostgreSQL", rest: "REST API" };
const STATE: Record<ReturnType<typeof stateOf>, string> = {
  works: "In working order", paused: "Paused until {until}", failing: "Does not answer", untried: "Not tried yet", nokey: "Password missing", barred: "Not allowed by the server", off: "Switched off",
};
const TONE: Partial<Record<ReturnType<typeof stateOf>, string>> = { works: "hl-green", paused: "hl-amber", nokey: "hl-amber", barred: "hl-red", failing: "hl-red" };
/** How a system is doing, in words; a colour only beside them. */
export function State({ s, why }: { s: SourceView; /** and what is the matter */ why?: boolean }) {
  const x = stateOf(s), reason = why && ["paused", "failing"].includes(x) ? reasonText(s.health?.code, { host: hostOf(s) }) : "";
  return <><span className="nw ox-state">{TONE[x] && <i className={`wq-dot ${TONE[x]}`} aria-hidden />} {fill(t(STATE[x]), { until: clock(s.health?.until ?? undefined) })}</span>{reason && <div className="small muted">{reason}{s.health.reference && ` ${fill(t("Reference {reference}"), { reference: s.health.reference })}`}</div>}</>;
}
export function hostOf(s: Pick<SourceView, "place">): string {
  if (s.place.kind === "postgres") return s.place.host ?? "";
  try { return new URL(s.place.base ?? "").host; } catch { return s.place.base ?? ""; }
}
