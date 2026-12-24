"use client";
// What can be done with a page beside its main button: behind three dots, so
// that one button says what the page is for.
import { Children, useEffect, useId, useRef, useState } from "react";
import Icon from "@lowcode/ui/Icon";
import { t } from "@/lib/i18n";

export default function More({ children }: { children: React.ReactNode }) {
  const [open, setOpen] = useState(false), box = useRef<HTMLDivElement>(null), btn = useRef<HTMLButtonElement>(null), id = useId();
  useEffect(() => {
    if (!open) return;
    const away = (e: Event) => { if (!box.current?.contains(e.target as Node)) setOpen(false); };
    const esc = (e: KeyboardEvent) => { if (e.key === "Escape") { setOpen(false); btn.current?.focus(); } };
    document.addEventListener("mousedown", away); document.addEventListener("focusin", away); document.addEventListener("keydown", esc);
    return () => { document.removeEventListener("mousedown", away); document.removeEventListener("focusin", away); document.removeEventListener("keydown", esc); };
  }, [open]);
  if (!Children.toArray(children).length) return null;
  return <div className="dots" ref={box}>
    <button ref={btn} type="button" className="dots-b" aria-expanded={open} aria-controls={id} aria-label={t("More")} title={t("More")} onClick={() => setOpen(!open)}><Icon name="more" size={20} /></button>
    <div className="dots-pop" id={id} hidden={!open} onClick={() => { btn.current?.focus(); setOpen(false); }}>{children}</div>
  </div>;
}
