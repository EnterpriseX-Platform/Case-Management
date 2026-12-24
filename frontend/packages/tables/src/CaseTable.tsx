"use client";
// Cases as a table on a wide screen and as rows on a narrow one. What stands
// in it was worked out by the server; here it is only put into words.
import { Record } from "@lowcode/ui/Record";
import { Status } from "@lowcode/ui/basic";
import { Tone } from "@lowcode/ui/Tone";
import { t, fiscal } from "@lowcode/core/i18n";
import { date, dt, fieldValue, th } from "@lowcode/core/format";
import Link from "@lowcode/core/nav";
import { host } from "@lowcode/core/host";
import { tone } from "@lowcode/core/tones";
import { tx } from "@lowcode/core/text";
import { isOwnColumn, pagesNear, span, type Answer, type Column, type Row } from "./caselist";

/** The name of a column: ours is translated, that of a field stands as its form has it, with its unit. */
export const heading = (c: { key: string; label: string; unit?: string }) => (isOwnColumn(c.key) ? t(c.label) : c.label) + (c.unit ? ` (${c.unit})` : "");

/** A value in words, for the screen and for screen readers. */
export function words(type: string | undefined, v: unknown, f?: { decimals?: number; unit?: string }): string {
  if (v === null || v === undefined || v === "") return "";
  switch (type) {
    case "time": return date(String(v));
    case "bool": return v ? t("Yes") : t("No");
    case "year": return fiscal(Number(v));
    case "progress": return `${v}%`;
    case "status": return th(String(v));
  }
  return fieldValue(v, { type, decimals: f?.decimals, unit: f?.unit });
}
const NUMBER = ["number", "money"];
const plain = (c: Column, v: unknown) => words(c.type, v, { decimals: c.decimals });
/** The value of a column in a row, wherever it stands in the answer. */
export const valueOf = (a: Answer, r: Row, key: string) => { const i = a.columns.findIndex((c) => c.key === key); return i < 0 ? r.parts?.[key] : r.cells[i]; };
export const columnOf = (a: Answer, key?: string) => a.parts?.find((c) => c.key === key) ?? a.columns.find((c) => c.key === key);
/** Several values in one small line. A bare number or day does not say what it is, so its heading goes along. */
export function lineOf(a: Answer, r: Row, keys: string[] = []): string {
  return keys.map((k) => {
    const c = columnOf(a, k), v = valueOf(a, r, k);
    if (!c || v === null || v === undefined || v === "" || v === false) return "";
    if (c.key === "late") return t("Overdue");
    const w = words(c.type, v, c);
    return c.long || NUMBER.includes(c.type) || ["time", "date", "progress", "year", "bool"].includes(c.type) ? `${heading({ ...c, unit: undefined })} ${w}` : w;
  }).filter(Boolean).join(" · ");
}
/** The name of a state on the ground of the page, its colour as a dot. */
export const DotPill = ({ color, children }: { color?: string; children: React.ReactNode }) => <span className={(tone(color) + " cl-pill").trim()}>{children}</span>;
/** The button to the work the reader has to do. */
export function ActLink({ a, r }: { a: Answer; r: Row }) {
  const href = r.act ? host().href?.("work", r.act) : undefined;
  return href && a.view.act ? <Link className={(a.view.act.main ? "btn" : "btn-s") + " cl-act"} href={href} aria-label={`${tx(a.view.act.label)}: ${r.title || r.number}`}>{tx(a.view.act.label)}</Link> : null;
}
/** Columns that say how a case stands: they keep the room their words need. */
const STATE = ["stage", "summary"];
const right = (c: Column) => (NUMBER.includes(c.type) ? " num" : "");

function Cell({ c, v, r, dots, whole }: { c: Column; v: unknown; r: Row; dots?: boolean; /** the bar is of 100: the figure is the percentage */ whole?: boolean }) {
  if (c.key === "status") return <Status s={r.status} />;
  if (c.key === "step" && !v && r.status !== "running") return <Status s={r.status} />; // it is nowhere any more
  if (c.key === "late") return v ? <span className="late-t">{t("Overdue")}</span> : null;
  const bar = r.bars?.[c.key], text = plain(c, v);
  if (bar !== undefined) return <span className="cx-bar"><span aria-hidden><i style={{ width: `${bar}%` }} /></span>{c.type === "progress" ? text : whole ? `${text}%` : <>{text} <small className="muted">{bar}%</small></>}</span>;
  if (c.type === "time" && v) return <span title={dt(String(v))}>{text}{c.key === "dueAt" && r.late && <span className="late-t"> {t("Overdue")}</span>}</span>;
  if (dots && STATE.includes(c.key) && text) return <DotPill color={r.tones?.[c.key]}>{text}</DotPill>;
  return <Tone color={r.tones?.[c.key]}>{text}</Tone>;
}

export default function CaseTable({ a, sort, onSort, types, dense }: {
  a: Answer; sort?: { sort?: string; desc?: boolean }; onSort?: (key: string) => void; /** more than one case type is in the list */ types?: boolean; dense?: boolean;
}) {
  const acts = !!a.view.act && a.rows.some((r) => r.act), dots = a.view.look === "cards";
  const cols = a.columns, has = (k: string) => cols.some((c) => c.key === k);
  const link = Math.max(0, cols.findIndex((c) => c.key === (has("title") ? "title" : "number")));
  const by = sort?.sort ? sort : { sort: a.view.sortBy, desc: a.view.sortDesc };
  const sums = (s: Record<string, number> | undefined, first: React.ReactNode, cls: string, key: string) => (
    <tr key={key} className={cls}>{cols.map((c, i) => <td key={c.key} data-l={i ? heading(c) : undefined} className={"num-s" + right(c) + (i && s?.[c.key] === undefined ? " e" : "")}>
      {i === 0 && <span className="cx-first">{first}</span>}{c.total && s?.[c.key] !== undefined ? <b>{plain(c, s[c.key])}</b> : null}</td>)}{acts && <td className="e" />}</tr>
  );
  let at = -1;
  return (
    <div className="cx-wrap wq-scroll">
      <table className={"tbl cx" + (dense || a.view.density === "compact" ? " cx-dense" : "")}>
        <thead><tr>{cols.map((c) => {
          const on = by.sort === c.key;
          return <th key={c.key} className={right(c).trim()} aria-sort={on ? (by.desc ? "descending" : "ascending") : undefined}>
            {onSort ? <button type="button" className="wq-th" onClick={() => onSort(c.key)}>{heading(c)}<span aria-hidden>{on ? (by.desc ? " ↓" : " ↑") : ""}</span></button> : heading(c)}</th>;
        })}{acts && <th><span className="sr-only">{tx(a.view.act!.label)}</span></th>}</tr></thead>
        <tbody>
          {a.rows.flatMap((r) => {
            const g = a.groups?.[r.group ?? 0], out: React.ReactNode[] = [];
            if (g && (r.group ?? 0) !== at) {
              at = r.group ?? 0;
              out.push(sums(g.sums, <>{words(a.groupType, g.label) || t("Not filled in")} ({g.count.toLocaleString()})</>, "cx-g", "g" + at));
            }
            out.push(<tr key={r.id} className={r.color ? "hl-" + r.color : undefined}>{cols.map((c, i) => {
              const v = r.cells[i], empty = i !== link && (v === null || v === undefined || v === "" || v === false) && !(c.key === "step" && r.status !== "running"), keys = (c.under ?? []).filter((k) => !(i === link && k === "number" && !words(c.type, v))), long = keys.filter((k) => columnOf(a, k)?.long);
              // a long text has a line of its own
              const lines = [lineOf(a, r, keys.filter((k) => !long.includes(k))), ...long.map((k) => lineOf(a, r, [k]))].filter(Boolean), under = lines.length > 0, small = under && lines.map((x) => <div key={x} className="small muted cl-under">{x}</div>);
              return <td key={c.key} data-l={heading(c)} className={((i === link ? "cx-main" : "") + right(c) + (["time", "date"].includes(c.type) || c.key === "number" ? " nw" : "") + (STATE.includes(c.key) ? " cx-st" : "") + (empty && !under ? " e" : "") + (r.colors?.[c.key] ? ` cx-c hl-${r.colors[c.key]}` : "")).trim() || undefined}>
                {i === link ? <><Record id={r.id}>{words(c.type, v) || r.number}</Record>
                  {!dense && <div className="small muted">{[!has("number") && !c.under?.includes("number") && r.number, types && !a.oneType && !has("caseType") && r.type].filter(Boolean).join(", ")}</div>}</> : under ? <div className="cl-two"><Cell c={c} v={v} r={r} dots={dots} whole={a.view.bars?.[c.key] === "100"} />{small}</div> : <Cell c={c} v={v} r={r} dots={dots} whole={a.view.bars?.[c.key] === "100"} />}
                {i === link && small}
              </td>;
            })}{acts && <td className={r.act ? "nw cl-acts" : "e"}><ActLink a={a} r={r} /></td>}</tr>);
            return out;
          })}
        </tbody>
        {a.sums && Object.keys(a.sums).length > 0 && a.total > 1 && <tfoot>{sums(a.sums, t("Total"), "cx-sum", "sum")}</tfoot>}
      </table>
    </div>
  );
}

/** "Showing 26–50 of 312" and the way to the other pages. */
export function Pages({ a, onPage }: { a: Pick<Answer, "page" | "size" | "total">; onPage: (p: number) => void }) {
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
