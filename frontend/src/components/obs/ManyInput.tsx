"use client";
// A box for several values separated by commas. What is typed stays as it is
// while the values are read from it; pieces that cannot be used are named.
import { useId, useState } from "react";
import { t } from "@/lib/i18n";
import { Many, shown } from "@/lib/many";
import { put } from "@/lib/logql";

export default function ManyInput<T>({ kind, value, onChange, label, placeholder, className }: {
  kind: Many<T>; value: T; onChange: (v: T) => void; label: string; placeholder?: string; className?: string;
}) {
  const [typed, setTyped] = useState<string>();
  const [on, setOn] = useState(false);
  const id = useId();
  const text = shown(kind, value, typed);
  const bad = on ? [] : kind.bad(text); // not while somebody is still writing
  return <>
    <input className={className} aria-label={label} placeholder={placeholder} value={text} aria-invalid={bad.length > 0 || undefined} aria-describedby={bad.length ? id : undefined}
      onFocus={() => setOn(true)} onBlur={() => { setOn(false); if (!kind.bad(text).length) setTyped(undefined); }}
      onChange={(e) => { setTyped(e.target.value); onChange(kind.read(e.target.value)); }} />
    {bad.length > 0 && <span id={id} className="ferr" role="alert">{put(t("Not used: {text}. Write it as name=value."), { text: bad.join(", ") })}</span>}
  </>;
}
