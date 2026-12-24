"use client";
// The state after a form was sent: that it arrived, and what comes next. `line` is the same in one line, above a page.
import { t } from "@lowcode/core/i18n";
import type { ReactNode } from "react";

export default function Sent({ title, children, actions, line }: { title?: string; children?: ReactNode; actions?: ReactNode; line?: boolean }) {
  return <div className={"done-n" + (line ? " done-l" : "")} role="status">
    <svg viewBox="0 0 48 48" width={line ? 24 : 56} height={line ? 24 : 56} aria-hidden><circle cx="24" cy="24" r="22" /><path d="M14.500 24.500 21 31l13-14" /></svg>
    <div>{line ? <b>{title}</b> : <h2>{title ?? t("Sent")}</h2>}{children && <div className="done-t">{children}</div>}{actions && <div className="done-a">{actions}</div>}</div>
  </div>;
}
