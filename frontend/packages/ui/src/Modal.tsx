"use client";
// A dialog in the middle of the page, or a sheet at its side where one fills
// in several fields: what the page says stays in view.
import { useEffect, useRef } from "react";
import { t } from "@lowcode/core/i18n";
import { onEscape } from "./escape";

export default function Modal({ title, onClose, children, footer, sheet }: {
  title: string; onClose: () => void; children: React.ReactNode; footer?: React.ReactNode; sheet?: boolean;
}) {
  const shut = useRef(onClose);
  shut.current = onClose;
  useEffect(() => onEscape(() => shut.current()), []);
  // the keyboard starts in the dialog, stays in it, and goes back to where it was
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const was = document.activeElement as HTMLElement | null, el = box.current;
    if (el && !el.contains(was)) (el.querySelector<HTMLElement>(".modal-body :is(input, textarea, select, button):not(:disabled), .modal-foot button:not(:disabled)") ?? el).focus({ preventScroll: true });
    return () => { if (was?.isConnected) was.focus({ preventScroll: true }); };
  }, []);
  const stay = (e: React.KeyboardEvent) => {
    if (e.key !== "Tab" || !box.current) return;
    const all = [...box.current.querySelectorAll<HTMLElement>("a[href], button:not(:disabled), input:not(:disabled), textarea:not(:disabled), select:not(:disabled), [tabindex='0']")].filter((x) => x.offsetParent !== null);
    if (!all.length) return;
    const first = all[0], last = all[all.length - 1], at = document.activeElement;
    if (e.shiftKey ? at === first || at === box.current : at === last) { e.preventDefault(); (e.shiftKey ? last : first).focus(); }
  };
  return (
    <div className={"modal-bg" + (sheet ? " sheet" : "")} onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className="modal" role="dialog" aria-modal="true" aria-label={title} ref={box} tabIndex={-1} onKeyDown={stay}>
        <div className="modal-head"><h3>{title}</h3><button className="modal-x" onClick={onClose} aria-label={t("Close")}>×</button></div>
        <div className="modal-body">{children}</div>
        {footer && <div className="modal-foot">{footer}</div>}
      </div>
    </div>
  );
}
