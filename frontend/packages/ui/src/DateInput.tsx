"use client";
// A date as people of the language write it: day/month/year, with the Buddhist
// year in Thai. The value stays yyyy-mm-dd. Typing and the calendar both work.
import { useEffect, useRef, useState } from "react";
import { currentLang, t } from "@lowcode/core/i18n";

const add = () => (currentLang() === "th" ? 543 : 0);
export const showDate = (v?: string) => {
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(v ?? "");
  return m ? `${m[3]}/${m[2]}/${Number(m[1]) + add()}` : "";
};
/** Reads what was typed; a year above 2400 is a Buddhist one in either language. */
export function readDate(s: string): string | undefined {
  const m = /^\s*(\d{1,2})\s*[/.\- ]\s*(\d{1,2})\s*[/.\- ]\s*(\d{4})\s*$/.exec(s);
  if (!m) return undefined;
  const y = Number(m[3]) > 2400 ? Number(m[3]) - 543 : Number(m[3]);
  const d = new Date(Date.UTC(y, Number(m[2]) - 1, Number(m[1])));
  if (d.getUTCMonth() !== Number(m[2]) - 1 || d.getUTCDate() !== Number(m[1]) || y < 1800) return undefined;
  return d.toISOString().slice(0, 10);
}

export default function DateInput({ value, onChange, disabled, a, label, min, max }: {
  value?: string; onChange: (v: string) => void; disabled?: boolean; a?: React.InputHTMLAttributes<HTMLInputElement>; label?: string; /** the days the calendar offers */ min?: string; max?: string;
}) {
  const [s, setS] = useState(showDate(value));
  const [bad, setBad] = useState(false);
  const pick = useRef<HTMLInputElement>(null);
  const sent = useRef(value ?? "");
  useEffect(() => { if ((value ?? "") !== sent.current) { sent.current = value ?? ""; setS(showDate(value)); setBad(false); } }, [value]);
  const send = (v: string) => { sent.current = v; onChange(v); };
  const type = (x: string) => {
    setS(x);
    const d = readDate(x);
    setBad(false);
    if (d) send(d); else if (sent.current) send("");
  };
  return (
    <span className="di">
      <input {...a} aria-label={a?.id ? undefined : label} type="text" inputMode="numeric" autoComplete="off" disabled={disabled} placeholder={t("dd/mm/yyyy")}
        value={s} aria-invalid={bad || a?.["aria-invalid"] || undefined} onChange={(e) => type(e.target.value)}
        onBlur={() => { const d = readDate(s); if (d) setS(showDate(d)); setBad(!!s.trim() && !d); }} />
      {!disabled && <button type="button" className="di-b" aria-label={t("Choose from the calendar")} onClick={() => { try { pick.current?.showPicker(); } catch { pick.current?.focus(); } }}>
        <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" aria-hidden><path d="M2 3.5h12v10H2zM2 6.5h12M5 2v3M11 2v3" /></svg></button>}
      <input ref={pick} className="di-n" type="date" min={min} max={max} tabIndex={-1} aria-hidden value={value ?? ""} onChange={(e) => { setS(showDate(e.target.value)); setBad(false); send(e.target.value); }} />
      {bad && <span className="err-t">{t("Not a date. Write day/month/year")}</span>}
    </span>
  );
}
