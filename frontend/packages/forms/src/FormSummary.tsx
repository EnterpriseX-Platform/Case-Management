"use client";
// What stands beside a form while it is filled in: what it comes to, and what is still open.
import type { Field } from "@lowcode/core/types";
import { t } from "@lowcode/core/i18n";
import { type Line } from "./arrange";

export default function FormSummary({ lines, open, all, heads, onShow }: {
  lines: Line[]; /** fields that must be filled in and are not, or are wrong */ open: Field[]; /** how many must be filled in */ all: number;
  /** the headings of the form, to jump to */ heads?: { key: string; label: string; left: number }[]; onShow: (key: string) => void;
}) {
  const done = Math.max(0, all - open.length);
  return <aside className="fs" aria-label={t("Summary")}>
    {lines.length > 0 && <dl className="fs-sum">{lines.map((x) => <div key={x.key} className={x.main ? "main" : ""}><dt>{x.label}</dt><dd>{x.text}</dd></div>)}</dl>}
    {all > 0 && <div className="fs-left"><div className="fs-h" role="status"><b>{open.length ? t("Left to fill") : t("Ready to send")}</b><span>{done} / {all}</span></div>
      <div className="fs-bar" aria-hidden><i style={{ width: `${Math.round((done / all) * 100)}%` }} /></div>
      {!heads?.length && open.length > 0 && <ul>{open.slice(0, 5).map((f) => <li key={f.key}><button type="button" onClick={() => onShow(f.key)}>{f.label || t("a field")}</button></li>)}{open.length > 5 && <li className="muted">{t("and")} {open.length - 5} {t("more")}</li>}</ul>}</div>}
    {!!heads?.length && <ol className="fs-toc" aria-label={t("On this page")}>{heads.map((h) => <li key={h.key}><button type="button" onClick={() => onShow(h.key)}><span>{h.label}</span>{h.left > 0 ? <small>{t("Left to fill")} {h.left}</small> : null}</button></li>)}</ol>}
  </aside>;
}
