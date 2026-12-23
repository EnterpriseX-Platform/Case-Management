"use client";
// Export, print and delete of one role on one case type. The rule keeps only
// what is taken away, so a role that was never touched keeps everything.
import { t } from "@/lib/i18n";
import type { Right } from "@/lib/api";

export const RIGHTS_OUT: { key: Right; label: string; hint: string; no: string }[] = [
  { key: "export", label: "Export to Excel", hint: "Lists, reports and dashboards as Excel files", no: "no export" },
  { key: "print", label: "Print and save as PDF", hint: "Lists, reports and dashboards as PDF, and the letters of a case", no: "no printing" },
  { key: "delete", label: "Delete files", hint: "Files attached to a case, also one's own", no: "no deleting" },
];

export const flipRight = (without: string[] | undefined, key: Right) => {
  const n = (without ?? []).includes(key) ? without!.filter((x) => x !== key) : [...(without ?? []), key];
  return n.length ? n : undefined;
};

export default function TakeOut({ without, onChange, disabled, label }: { without?: string[]; onChange: (w?: string[]) => void; disabled?: boolean; label?: string }) {
  return <>{RIGHTS_OUT.map((r) => (
    <label key={r.key} className="ig-ev" title={t(r.hint)}><input type="checkbox" disabled={disabled} aria-label={label ? `${label}: ${t(r.label)}` : undefined} checked={!without?.includes(r.key)} onChange={() => onChange(flipRight(without, r.key))} />{t(r.label)}</label>
  ))}</>;
}
