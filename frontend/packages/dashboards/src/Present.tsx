"use client";
// One panel large, and a whole dashboard panel by panel on the full screen:
// arrow keys or the buttons go on, Escape ends it.
import { useCallback, useEffect, useRef, useState } from "react";
import { t } from "@lowcode/core/i18n";

export type Slide = { key: string; title: string; help?: string; body: React.ReactNode };

export default function Present({ slides, start = 0, screen, about, onClose }: { slides: Slide[]; start?: number; /** the whole screen, not only the window */ screen?: boolean; /** the dashboard with its period */ about: string; onClose: () => void }) {
  const [at, setAt] = useState(start);
  const box = useRef<HTMLDivElement>(null), end = useRef(onClose);
  end.current = onClose;
  const go = useCallback((by: number) => setAt((x) => Math.max(0, Math.min(slides.length - 1, x + by))), [slides.length]);
  useEffect(() => {
    const el = box.current!, back = document.activeElement as HTMLElement | null;
    let was = false; // the browser may refuse the full screen: the window is filled all the same
    el.focus();
    if (screen) el.requestFullscreen?.().then(() => { was = true; }).catch(() => {});
    const full = () => { if (was && !document.fullscreenElement) end.current(); };
    const keys = (ev: KeyboardEvent) => {
      if (document.querySelector(".db-present .db-drill")) return; // the list of cases is on top
      if (ev.key === "Escape") end.current();
      else if (ev.key === "Tab") { // the focus stays in the window
        const f = Array.from(el.querySelectorAll<HTMLElement>('button:not(:disabled), a[href], input, [tabindex="0"]')).filter((x) => x.getClientRects().length > 0), last = f[f.length - 1];
        if (f.length && (ev.shiftKey ? document.activeElement === f[0] || document.activeElement === el : document.activeElement === last)) { ev.preventDefault(); (ev.shiftKey ? last : f[0]).focus(); }
      } else if ((ev.target as HTMLElement).closest?.("input, textarea")) return;
      else if (["ArrowRight", "PageDown"].includes(ev.key)) go(1);
      else if (["ArrowLeft", "PageUp"].includes(ev.key)) go(-1);
      else if (ev.key === "Home") go(-slides.length);
      else if (ev.key === "End") go(slides.length);
    };
    const over = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    document.addEventListener("fullscreenchange", full); window.addEventListener("keydown", keys);
    return () => {
      document.body.style.overflow = over;
      document.removeEventListener("fullscreenchange", full); window.removeEventListener("keydown", keys);
      if (document.fullscreenElement === el) document.exitFullscreen().catch(() => {});
      back?.focus?.();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  const s = slides[Math.min(at, slides.length - 1)];
  if (!s) return null;
  return <div ref={box} tabIndex={-1} className="db-present" role="dialog" aria-modal="true" aria-label={s.title || about}>
    <div className="db-ph"><div><span className="small muted">{about}</span><h2 aria-live="polite">{s.title}</h2></div>
      {slides.length > 1 && <div className="db-pn"><button type="button" className="btn-s" disabled={!at} onClick={() => go(-1)}>{t("Previous")}</button><span className="small">{at + 1} / {slides.length}</span><button type="button" className="btn-s" disabled={at >= slides.length - 1} onClick={() => go(1)}>{t("Next")}</button></div>}
      <button type="button" className="btn-s" onClick={onClose}>{t("Close")}</button></div>
    {s.help && <p className="small muted db-phelp">{s.help}</p>}
    <div key={s.key} className="db-pb" data-room>{s.body}</div>
  </div>;
}
