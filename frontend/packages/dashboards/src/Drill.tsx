"use client";
// The cases or work behind a figure, and the lists of case panels.
import { useEffect, useRef, useState } from "react";
import { money } from "@lowcode/core/format";
import { numberText } from "@lowcode/core/numbers";
import { fiscal, locale, t } from "@lowcode/core/i18n";
import { Record } from "@lowcode/ui/Record";
import { asked } from "./query";
import { showDate } from "@lowcode/ui/DateInput";
import { Err } from "@lowcode/ui/basic";
import { MOVES, Result, Rule, STATUS, Widget } from "./model";

export type DashFilter = { days: number; from?: string; to?: string; process?: string; where?: Rule[]; /** only for the case it stands beside */ match?: Rule[] };
export type Place = { row: string; col?: string; measure?: number; earlier?: boolean };

const num = (v: number) => v.toLocaleString(locale(), { maximumFractionDigits: 2 });
/** A cell in words: numbers with separators, statuses and dates as people write them. */
export function cell(v: unknown, col = "", amount?: boolean, decimals?: number): string {
  if (v == null || v === "") return "—";
  if (typeof v === "number") return col === "fiscalYear" ? fiscal(v) : numberText({ type: "number", decimals }, v) ?? (amount ? money(v) : num(v));
  if (typeof v === "boolean" || v === "true" || v === "false") return t(String(v) === "true" ? "Yes" : "No");
  const s = String(v);
  if (/^\d{4}-\d{2}-\d{2}($|T)/.test(s)) return showDate(s);
  if (col === "Budget year" || col === "fiscalYear") return fiscal(s);
  if (col === "Status" || col === "status") return t(STATUS.find((x) => x.value === s)?.label ?? s);
  return s;
}

export function CaseTable({ res, late }: { res: Result; late?: boolean }) {
  const cols = res.columns.filter((c) => c !== "_id");
  const isNum = (j: number) => res.rows.some((r) => typeof r[j] === "number") && res.fields?.[j] !== "fiscalYear";
  return (
    <div className="db-scroll"><table className="tbl db-tbl"><thead><tr>{cols.map((c, j) => <th key={j} className={isNum(j) ? "r" : ""}>{t(c)}</th>)}</tr></thead>
      <tbody>{res.rows.map((r, i) => <tr key={i} className={late && r[3] ? "late" : ""}>{cols.map((c, j) => <td key={j} className={isNum(j) ? "r" : ""}>{j === 0 ? <Record id={String(r[r.length - 1])}>{String(r[0])}</Record> : cell(r[j], res.fields?.[j] || c, res.money?.includes(res.fields?.[j] ?? ""), res.decimals?.[res.fields?.[j] ?? ""])}</td>)}</tr>)}</tbody></table>
      {(res.total ?? 0) > res.rows.length && <p className="small muted">{t("Showing")} {num(res.rows.length)} {t("of")} {num(res.total!)}</p>}</div>
  );
}

/** What was pressed: its cases, and the way to look at the whole page for it alone. */
export default function Drill({ w, filter, at, name, focus, onClose }: { w: Widget; filter: DashFilter; at: Place; name: string; focus?: () => void; onClose: () => void }) {
  const [res, setRes] = useState<Result>();
  const [err, setErr] = useState<string>();
  const x = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    const back = document.activeElement as HTMLElement | null;
    x.current?.focus();
    asked(w, filter, at).then(setRes).catch((y) => setErr(y.message));
    // the topmost window closes, not the one under it
    const h = (ev: KeyboardEvent) => { if (ev.key === "Escape") { ev.stopPropagation(); onClose(); } };
    window.addEventListener("keydown", h, true);
    return () => { window.removeEventListener("keydown", h, true); back?.focus?.(); };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  const work = !!res?.columns.includes("Step"), rows = !!w.rows && w.rows !== MOVES;
  return (
    <div className="modal-bg" onMouseDown={(ev) => { ev.stopPropagation(); if (ev.target === ev.currentTarget) onClose(); }} onClick={(ev) => ev.stopPropagation()}>
      <div className="modal db-drill" role="dialog" aria-modal="true" aria-label={`${w.title}: ${name}`}>
        <div className="modal-head"><div><span className="small muted">{w.title}</span><h3>{name}{res && <span className="muted">, {num(res.total ?? res.rows.length)} {t(work ? "items" : rows ? "rows" : "cases")}</span>}</h3></div>
          <button ref={x} className="modal-x" aria-label={t("Close")} onClick={onClose}>×</button></div>
        <div className="modal-body">
          {focus && <p className="db-focus"><button type="button" className="btn-s" onClick={() => { onClose(); focus(); }}>{t("Focus the page on this")}</button><span className="small muted">{t("Every panel then counts only this group.")}</span></p>}
          <Err e={err} />{!res && !err && <div className="db-wait" />}{res && (res.rows.length ? <CaseTable res={res} late={work} /> : <p className="muted">{t("No data for this period")}</p>)}</div>
      </div>
    </div>
  );
}
