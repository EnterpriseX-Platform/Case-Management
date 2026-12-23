"use client";
// What a panel shows, in the words of its builder: opened on screen, always
// there in print.
import { useEffect, useId, useRef, useState } from "react";
import { t } from "@lowcode/core/i18n";

export default function Help({ title, text }: { title: string; text: string }) {
  const [at, setAt] = useState<{ left: number; top: number }>();
  const id = useId(), box = useRef<HTMLSpanElement>(null);
  const press = (ev: React.MouseEvent<HTMLButtonElement>) => {
    ev.stopPropagation();
    if (at) return setAt(undefined);
    // measured on the screen, set in the page's own (perhaps enlarged) pixels
    const z = parseFloat(document.documentElement.style.getPropertyValue("zoom")) || 1, r = ev.currentTarget.getBoundingClientRect(), W = window.innerWidth / z, w = Math.min(300, W - 16);
    setAt({ left: Math.max(8, Math.min(r.left / z - w / 2, W - w - 8)), top: r.bottom / z + 4 });
  };
  useEffect(() => {
    if (!at) return;
    const shut = () => setAt(undefined), away = (ev: MouseEvent) => { if (!box.current?.contains(ev.target as Node)) shut(); }, esc = (ev: KeyboardEvent) => ev.key === "Escape" && shut();
    document.addEventListener("mousedown", away); document.addEventListener("keydown", esc); window.addEventListener("scroll", shut, true);
    return () => { document.removeEventListener("mousedown", away); document.removeEventListener("keydown", esc); window.removeEventListener("scroll", shut, true); };
  }, [at]);
  return <span ref={box} className="db-help"><button type="button" aria-expanded={!!at} aria-controls={id} aria-label={`${t("What this panel shows")}: ${title}`} onClick={press}>?</button>
    <span id={id} role="note" hidden={!at} style={at}>{text}</span></span>;
}
