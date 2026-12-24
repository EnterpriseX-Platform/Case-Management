"use client";
// One choice with its name above it.
import Dropdown, { type Option } from "@lowcode/ui/Dropdown";

export default function Pick({ label, value, options, onChange }: { label: string; value: string; options: Option[]; onChange: (v: string) => void }) {
  return <div className="fld"><span className="fld-l">{label}</span><Dropdown value={value} placeholder={options.find((o) => o.value === value)?.label ?? options[0]?.label} options={options} onChange={(x) => onChange(x ?? "")} a={{ "aria-label": `${label}: ${options.find((o) => o.value === value)?.label ?? ""}` }} /></div>;
}
