"use client";
// Undo, redo and the warning before leaving, for the builders of dashboards
// and pages.
import { useEffect, useRef, useState } from "react";
import { beforeLeaving } from "./leave";
import { begin, Hist, redo, step, taken, undo } from "./steps";

/** on: the builder is being used (its keys work). ask: whether to leave although something is not saved. */
export function useBuilder<T>(start: T, { on = true, ask }: { on?: boolean; ask: () => Promise<boolean> }) {
  const [h, setH] = useState<Hist<T>>(() => begin(start));
  const [saved, setSaved] = useState<T>(start);
  const [touched, setTouched] = useState(false); // something beside it that is saved with it
  const dirty = h.now !== saved || touched;
  const leave = useRef(ask);
  leave.current = ask;
  useEffect(() => {
    if (!dirty) return;
    const close = (ev: BeforeUnloadEvent) => ev.preventDefault();
    // links inside the app do not unload the page, so they are asked about here
    const link = (ev: MouseEvent) => {
      const a = (ev.target as HTMLElement).closest?.<HTMLAnchorElement>("a[href]");
      if (!a || a.target === "_blank" || ev.ctrlKey || ev.metaKey || ev.shiftKey) return;
      ev.preventDefault(); ev.stopPropagation();
      void leave.current().then((yes) => { if (yes) { window.removeEventListener("beforeunload", close); location.assign(a.href); } });
    };
    window.addEventListener("beforeunload", close);
    document.addEventListener("click", link, true);
    const gone = beforeLeaving(() => leave.current());
    return () => { gone(); window.removeEventListener("beforeunload", close); document.removeEventListener("click", link, true); };
  }, [dirty]);
  useEffect(() => {
    if (!on) return;
    const key = (ev: KeyboardEvent) => {
      const k = ev.key.toLowerCase();
      // a text box takes back its own typing
      if (!(ev.ctrlKey || ev.metaKey) || (k !== "z" && k !== "y") || (ev.target as HTMLElement).closest?.("input, textarea, [contenteditable=true]")) return;
      ev.preventDefault();
      setH(k === "y" || ev.shiftKey ? redo : undo);
    };
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, [on]);
  return {
    now: h.now, dirty, canUndo: h.past.length > 0, canRedo: h.next.length > 0,
    change: (x: T, whole?: boolean) => { const at = Date.now(); setH((c) => step(c, x, at, whole)); },
    /** Shows a change on its way (dragging) without a step of its own. */
    show: (f: (x: T) => T) => setH((c) => ({ ...c, now: f(c.now) })),
    /** The end of it: one step, from what it was before. */
    drop: (was: T, f: (x: T) => T) => setH((c) => step(c, f(c.now), 0, true, was)),
    touch: () => setTouched(true),
    undo: () => setH(undo), redo: () => setH(redo),
    /** What the server has now; `fresh` also forgets the steps. */
    settle: (x: T, fresh?: boolean) => { setH((c) => (fresh ? begin(x) : { ...c, now: x, at: 0 })); setSaved(x); setTouched(false); },
    /** The answer to a save of `sent`: what was changed since stays, and is not saved yet. */
    saved: (x: T, sent: T, more = false) => { setH((c) => taken(c, x, sent)); setSaved(x); setTouched(more); },
  };
}
