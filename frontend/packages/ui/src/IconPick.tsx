"use client";
import { useEffect, useRef } from "react";
import { t } from "@lowcode/core/i18n";
import Icon, { ICONS } from "./Icon";

/** Chooses a picture from those of the system; the usual one is kept as "none chosen". */
export default function IconPick({ value, usual = "page", off, onChange }: { value?: string; usual?: string; off?: boolean; onChange: (x?: string) => void }) {
  const ref = useRef<HTMLDetailsElement>(null);
  useEffect(() => { const f = (e: MouseEvent) => { if (ref.current?.open && !ref.current.contains(e.target as Node)) ref.current.open = false; }; document.addEventListener("mousedown", f); return () => document.removeEventListener("mousedown", f); }, []);
  const at = value || usual, close = () => { if (ref.current) ref.current.open = false; };
  if (off) return at ? <Icon name={at} /> : null;
  return <details className="ic-p" ref={ref} onKeyDown={(e) => { if (e.key === "Escape") close(); }}><summary aria-label={t("Icon")}><Icon name={at || "plus"} /></summary>
    <div className="ic-g">{ICONS.map((x) => <button key={x} type="button" aria-label={x} aria-pressed={x === at} className={x === at ? "on" : ""} onClick={() => { onChange(x === usual ? undefined : x); close(); }}><Icon name={x} /></button>)}</div></details>;
}
