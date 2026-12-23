"use client";
// A day (with the Buddhist year in Thai) and a time; the value is an ISO time.
import { fromLocal, toLocal } from "@lowcode/core/format";
import { t } from "@lowcode/core/i18n";
import DateInput from "./DateInput";

export default function DateTime({ label, value, onChange, empty }: { label: string; value?: string; onChange: (v?: string) => void; empty?: string }) {
  const [d = "", h = ""] = toLocal(value).split("T");
  return <div className="fld"><span className="fld-l">{label}</span>
    <div className="dtm"><DateInput label={label} value={d} onChange={(v) => onChange(v ? fromLocal(`${v}T${h || "08:30"}`) : undefined)} />
      {d ? <input type="time" aria-label={`${label}: ${t("Time")}`} value={h} onChange={(x) => x.target.value && onChange(fromLocal(`${d}T${x.target.value}`))} /> : <span className="small muted">{empty}</span>}</div></div>;
}
