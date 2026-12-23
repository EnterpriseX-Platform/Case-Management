"use client";
// Warns before unsaved work is left: when the tab closes, and when a link of
// the page leads somewhere else.
import { useEffect, useRef } from "react";
import { useDialog } from "@/components/useDialog";
import { t } from "@/lib/i18n";
import { useRouter } from "@/lib/nav";

export function useUnsaved(dirty: boolean): React.ReactNode {
  const { confirm, node } = useDialog();
  const r = useRouter();
  const now = useRef({ dirty, confirm, r });
  now.current = { dirty, confirm, r };
  useEffect(() => {
    const leave = (ev: BeforeUnloadEvent) => { if (now.current.dirty) ev.preventDefault(); };
    const click = (ev: MouseEvent) => {
      const a = (ev.target as Element | null)?.closest?.("a[href]") as HTMLAnchorElement | null;
      if (!now.current.dirty || !a || a.target || a.hasAttribute("download") || ev.button || ev.ctrlKey || ev.metaKey || ev.shiftKey) return;
      const to = new URL(a.href);
      if (to.origin !== location.origin || to.pathname === location.pathname) return;
      ev.preventDefault(); ev.stopPropagation();
      void now.current.confirm(t("Leave without saving?"), { ok: t("Leave"), danger: true, body: <p>{t("What you changed here since the last save is lost.")}</p> })
        .then((ok) => { if (ok) now.current.r.push(to.pathname + to.search); });
    };
    window.addEventListener("beforeunload", leave);
    document.addEventListener("click", click, true); // before the link itself hears it
    return () => { window.removeEventListener("beforeunload", leave); document.removeEventListener("click", click, true); };
  }, []);
  return node;
}
