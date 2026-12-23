"use client";
// Warns before unsaved work is left: when the tab closes, and when a link of
// the page leads somewhere else.
import { useEffect, useRef } from "react";
import { useDialog } from "./useDialog";
import { t } from "@lowcode/core/i18n";
import { beforeLeaving } from "@lowcode/core/leave";
import { useGo } from "@lowcode/core/nav";

export function useUnsaved(dirty: boolean): React.ReactNode {
  const { confirm, node } = useDialog();
  const go = useGo();
  const now = useRef({ dirty, confirm, go });
  now.current = { dirty, confirm, go };
  useEffect(() => {
    const ask = async () => !now.current.dirty || now.current.confirm(t("Leave without saving?"), { ok: t("Leave"), danger: true, body: <p>{t("What you changed here since the last save is lost.")}</p> });
    const leave = (ev: BeforeUnloadEvent) => { if (now.current.dirty) ev.preventDefault(); };
    const click = (ev: MouseEvent) => {
      const a = (ev.target as Element | null)?.closest?.("a[href]") as HTMLAnchorElement | null;
      if (!now.current.dirty || !a || a.target || a.hasAttribute("download") || ev.button || ev.ctrlKey || ev.metaKey || ev.shiftKey) return;
      const to = new URL(a.href);
      if (to.origin !== location.origin || to.pathname === location.pathname) return;
      ev.preventDefault(); ev.stopPropagation();
      void ask().then((ok) => { if (ok) now.current.go(to.pathname + to.search); });
    };
    window.addEventListener("beforeunload", leave);
    document.addEventListener("click", click, true); // before the link itself hears it
    const gone = beforeLeaving(ask);
    return () => { gone(); window.removeEventListener("beforeunload", leave); document.removeEventListener("click", click, true); };
  }, []);
  return node;
}
