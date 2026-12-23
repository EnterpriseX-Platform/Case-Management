"use client";
// A step that comes back by the calendar: how often, how many times, counted
// from when, and how long there is for each round. The days are shown as they
// will fall, so nobody has to work them out.
import { useState } from "react";
import type { Repeat } from "@/lib/api";
import { t } from "@/lib/i18n";
import { badRepeat, openDays, REPEAT, UNITS } from "@/lib/steps";
import { date } from "@lowcode/core/format";
import Dropdown from "@lowcode/ui/Dropdown";

const SHOWN = 4;
const int = (x: string) => (x === "" ? 0 : Math.floor(Number(x)));

export default function RepeatStep({ value: r, dates, disabled, onChange }: { value?: Repeat; /** date fields to count from */ dates: { value: string; label: string }[]; disabled?: boolean; onChange: (x?: Repeat) => void }) {
  const [today] = useState(() => new Date());
  const set = (x: Partial<Repeat>) => onChange({ ...r!, ...x });
  const bad = r && badRepeat(r), days = r && !bad ? openDays(r, today) : [];
  return <div className="fld">
    <label className="chk"><input type="checkbox" checked={!!r} disabled={disabled} onChange={(x) => onChange(x.target.checked ? REPEAT : undefined)} />
      <span>{t("Done again and again, by the calendar")}<small className="muted">{t("For example a report every quarter. Each round has its own answers and its own due day.")}</small></span></label>
    {r && <div className="rp">
      <div className="rp-l"><span>{t("every")}</span>
        <input type="number" min={1} max={120} aria-label={t("Time between two rounds")} value={r.every || ""} disabled={disabled} onChange={(x) => set({ every: int(x.target.value) })} />
        <Dropdown a={{ "aria-label": t("Unit of time") }} options={UNITS.map(([value, l]) => ({ value, label: t(l) }))} value={r.unit} disabled={disabled} onChange={(unit) => unit && set({ unit })} />
        <span>{t("in all")}</span>
        <input type="number" min={1} max={60} aria-label={t("Number of rounds")} value={r.times || ""} disabled={disabled} onChange={(x) => set({ times: int(x.target.value) })} /><span>{t("rounds")}</span></div>
      <div className="lbl">{t("Counted from")}</div>
      <Dropdown options={[{ value: "-", label: t("The day the case comes to this step") }, ...dates]} value={r.from ?? "-"} disabled={disabled} onChange={(x) => x && set({ from: x === "-" ? undefined : x })} />
      <div className="lbl">{t("The first round opens")}</div>
      <Dropdown options={[{ value: "later", label: t("After the first period has passed") }, { value: "now", label: t("On that day itself") }]} value={r.first || "now"} disabled={disabled} onChange={(x) => x && set({ first: x })} />
      <label className="lbl rp-w"><span>{t("Days to hand it in")}</span><input type="number" min={1} value={r.within ?? ""} placeholder={t("Until the next round opens")} disabled={disabled} onChange={(x) => set({ within: x.target.value === "" ? undefined : int(x.target.value) })} /></label>
      {bad ? <div className="ferr">{t(bad)}</div> : <div className="small muted" aria-live="polite">{r.from ? t("If that date were today, the rounds would open on") : t("A case that comes here today has its rounds on")}{" "}
        {days.slice(0, SHOWN).map((d) => date(d.toISOString())).join(", ")}{days.length > SHOWN && ` ${t("and")} ${days.length - SHOWN} ${t("more")}`}. {t("The case goes on when every round is handed in. A late round holds up no other.")}</div>}
    </div>}
  </div>;
}
