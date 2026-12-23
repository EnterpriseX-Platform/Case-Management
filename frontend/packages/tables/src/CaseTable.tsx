"use client";
// Cases as a table on a wide screen and as rows on a narrow one. What stands
// in it was worked out by the server; here it is only put into words.
import { Record } from "@lowcode/ui/Record";
import { Status } from "@lowcode/ui/basic";
import { Tone } from "@lowcode/ui/Tone";
import { t, fiscal } from "@lowcode/core/i18n";
import { date, dt, fieldValue, th } from "@lowcode/core/format";
import { isOwnColumn, pagesNear, span, type Answer, type Column, type Row } from "./caselist";

/** The name of a column: ours is translated, that of a field stands as its form has it. */
export const heading = (c: { key: string; label: string }) => (isOwnColumn(c.key) ? t(c.label) : c.label);

/** A value in words, for the screen and for screen readers. */
export function words(type: string | undefined, v: unknown): string {
  if (v === null || v === undefined || v === "") return "";
  switch (type) {
    case "time": return date(String(v));
    case "bool": return v ? t("Yes") : t("No");
    case "year": return fiscal(Number(v));
    case "progress": return `${v}%`;
    case "status": return th(String(v));
  }
  return fieldValue(v, { type });
}
const NUMBER = ["number", "money"];
const right = (c: Column) => (NUMBER.includes(c.type) ? " num" : "");

function Cell({ c, v, r }: { c: Column; v: unknown; r: Row }) {
  if (c.key === "status") return <Status s={r.status} />;
  if (c.key === "step" && !v && r.status !== "running") return <Status s={r.status} />; // it is nowhere any more
  if (c.key === "late") return v ? <span className="late-t">{t("Overdue")}</span> : null;
  const bar = r.bars?.[c.key], text = words(c.type, v);
  if (bar !== undefined) return <span className="cx-bar"><span aria-hidden><i style={{ width: `${bar}%` }} /></span>{c.type === "progress" ? text : <>{text} <small className="muted">{bar}%</small></>}</span>;
  if (c.type === "time" && v) return <span title={dt(String(v))}>{text}{c.key === "dueAt" && r.late && <span className="late-t"> {t("Overdue")}</span>}</span>;
  return <Tone color={r.tones?.[c.key]}>{text}</Tone>;
}

export default function CaseTable({ a, sort, onSort, types, dense }: {
  a: Answer; sort?: { sort?: string; desc?: boolean }; onSort?: (key: string) => void; /** more than one case type is in the list */ types?: boolean; dense?: boolean;
}) {
  const cols = a.columns, has = (k: string) => cols.some((c) => c.key === k);
  const link = Math.max(0, cols.findIndex((c) => c.key === (has("title") ? "title" : "number")));
  const by = sort?.sort ? sort : { sort: a.view.sortBy, desc: a.view.sortDesc };
  const sums = (s: Record<string, number> | undefined, first: React.ReactNode, cls: string, key: string) => (
    <tr key={key} className={cls}>{cols.map((c, i) => <td key={c.key} data-l={i ? heading(c) : undefined} className={"num-s" + right(c) + (i && s?.[c.key] === undefined ? " e" : "")}>
      {i === 0 && <span className="cx-first">{first}</span>}{c.total && s?.[c.key] !== undefined ? <b>{words(c.type, s[c.key])}</b> : null}</td>)}</tr>
  );
  let at = -1;
  return (
    <div className="cx-wrap wq-scroll">
      <table className={"tbl cx" + (dense || a.view.density === "compact" ? " cx-dense" : "")}>
        <thead><tr>{cols.map((c) => {
          const on = by.sort === c.key;
          return <th key={c.key} className={right(c).trim()} aria-sort={on ? (by.desc ? "descending" : "ascending") : undefined}>
            {onSort ? <button type="button" className="wq-th" onClick={() => onSort(c.key)}>{heading(c)}<span aria-hidden>{on ? (by.desc ? " ↓" : " ↑") : ""}</span></button> : heading(c)}</th>;
        })}</tr></thead>
        <tbody>
          {a.rows.flatMap((r) => {
            const g = a.groups?.[r.group ?? 0], out: React.ReactNode[] = [];
            if (g && (r.group ?? 0) !== at) {
              at = r.group ?? 0;
              out.push(sums(g.sums, <>{words(a.groupType, g.label) || t("Not filled in")} ({g.count.toLocaleString()})</>, "cx-g", "g" + at));
            }
            out.push(<tr key={r.id} className={r.color ? "hl-" + r.color : undefined}>{cols.map((c, i) => {
              const v = r.cells[i], empty = i !== link && (v === null || v === undefined || v === "" || v === false) && !(c.key === "step" && r.status !== "running");
              return <td key={c.key} data-l={heading(c)} className={((i === link ? "cx-main" : "") + right(c) + (["time", "date"].includes(c.type) ? " nw" : "") + (empty ? " e" : "") + (r.colors?.[c.key] ? ` cx-c hl-${r.colors[c.key]}` : "")).trim() || undefined}>
                {i === link ? <><Record id={r.id}>{words(c.type, v) || r.number}</Record>
                  {!dense && <div className="small muted">{[!has("number") && r.number, types && !has("caseType") && r.type].filter(Boolean).join(", ")}</div>}</> : <Cell c={c} v={v} r={r} />}
              </td>;
            })}</tr>);
            return out;
          })}
        </tbody>
        {a.sums && Object.keys(a.sums).length > 0 && a.total > 0 && <tfoot>{sums(a.sums, t("Total"), "cx-sum", "sum")}</tfoot>}
      </table>
    </div>
  );
}

/** "Showing 26–50 of 312" and the way to the other pages. */
export function Pages({ a, onPage }: { a: Answer; onPage: (p: number) => void }) {
  const s = span(a);
  return (
    <nav className="cx-pages" aria-label={t("Pages")}>
      <span aria-live="polite">{t("Showing")} {s.from.toLocaleString()}–{s.to.toLocaleString()} {t("of")} {a.total.toLocaleString()}</span>
      {s.last > 1 && <div>
        <button type="button" className="cx-pg" disabled={a.page <= 1} onClick={() => onPage(a.page - 1)}>{t("Previous page")}</button>
        {pagesNear(a.page, s.last).map((p, i) => p ? <button key={p} type="button" className={"cx-pg cx-no" + (p === a.page ? " on" : "")} aria-current={p === a.page ? "page" : undefined} aria-label={`${t("Page")} ${p}`} onClick={() => onPage(p)}>{p.toLocaleString()}</button> : <span key={"gap" + i} aria-hidden>…</span>)}
        <button type="button" className="cx-pg" disabled={a.page >= s.last} onClick={() => onPage(a.page + 1)}>{t("Next page")}</button></div>}
    </nav>
  );
}

/** Notes of the server in the language of the reader; the numbers in them stay. */
export function Note({ text }: { text?: string }) {
  if (!text) return null;
  const n = /\d+/.exec(text)?.[0] ?? "";
  return <div className="small muted cx-note">{t(text.replace(/\d+/, "{n}")).replace("{n}", Number(n || 0).toLocaleString())}</div>;
}
