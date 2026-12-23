"use client";
// A time chosen from a short list, or as a number and a unit. What is kept is
// always a time the system understands.
import { useState } from "react";
import Dropdown from "./Dropdown";
import { durParts, makeDur, Unit, UNITS } from "@lowcode/core/duration";
import { dur, durOpts } from "@lowcode/core/format";
import { t } from "@lowcode/core/i18n";

const OTHER = "other";

export default function DurPicker({ value, list, onChange, disabled, placeholder = "—" }: { value?: string; list: string[]; onChange: (x?: string) => void; disabled?: boolean; placeholder?: string }) {
  const [own, setOwn] = useState(false);
  const p = durParts(value) ?? { n: 1, unit: "D" as Unit };
  return <div className="dur">
    <Dropdown options={[...durOpts(list), { value: OTHER, label: t("Another time…") }]} fmt={dur} value={own ? OTHER : value} disabled={disabled} placeholder={placeholder}
      onChange={(x: string) => { setOwn(x === OTHER); onChange(x === OTHER ? makeDur(p.n, p.unit) : x || undefined); }} />
    {own && !disabled && <div className="dur-own">
      <input type="number" min={1} step={1} aria-label={t("Number")} value={p.n || ""} onChange={(x) => onChange(makeDur(Math.max(0, Math.floor(Number(x.target.value))), p.unit))} onBlur={() => { if (!p.n) onChange(makeDur(1, p.unit)); }} />
      <Dropdown options={UNITS.map((u) => ({ value: u.value, label: t(u.label) }))} value={p.unit} onChange={(u: string) => u && onChange(makeDur(p.n || 1, u as Unit))} />
    </div>}
    {!!value && !own && dur(value) === value && !value.startsWith("${") && <div className="ferr">{t("This is not a time: choose one from the list")}</div>}
  </div>;
}
