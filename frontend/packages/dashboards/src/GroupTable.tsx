"use client";
// Groups with their figures as a table: colours of limits, shares, differences,
// a total row. It also stands behind every chart for people who hear the page.
import { t } from "@lowcode/core/i18n";
import { colOf, formatOf } from "./ChartBody";
import { Result, TOTAL, Widget } from "./model";
import { limitCss, unitOf, write } from "./figures";
import { colName, groupName, headName } from "./words";

/** pick: the row of the total is -1. */
export default function GroupTable({ w, res, pick, hidden }: { w: Widget; res: Result; pick?: (i: number, j: number) => void; hidden?: boolean }) {
  const cell = (v: string | number | null, i: number, j: number) => {
    if (v == null) return "—";
    const c = colOf(res, j), x = write(Number(v), formatOf(w, c), c.format === "percent" || c.kind === "share" || c.kind === "change"), css = limitCss(x.color);
    const text = `${(c.kind === "diff" || c.kind === "change") && Number(v) > 0 ? "+" : ""}${x.text}`, opens = pick && !!v && (!c.kind || c.kind === "prev" || c.kind === "total");
    const inner = css && !hidden ? <span className="db-lim" style={{ "--lim": css } as React.CSSProperties}>{text}</span> : text;
    return opens ? <button type="button" className="link" onClick={() => pick(i, j)}>{inner}</button> : inner;
  };
  // the unit stands once over its column, not in every cell
  const head = (j: number) => { const c = colOf(res, j), unit = c.format === "percent" || c.kind === "share" || c.kind === "change" ? "" : unitOf(formatOf(w, c)); return colName(w, res, j) + (unit ? ` (${unit})` : ""); };
  const line = (r: (string | number | null)[], i: number) => <tr key={i} className={i < 0 ? "db-total" : undefined}>{r.map((v, j) => (j ? <td key={j} className="r" data-l={head(j - 1)}>{cell(v, i, j - 1)}</td> : <th key={j} scope="row">{groupName(w.groupBy, String(i < 0 ? TOTAL : v))}</th>))}</tr>;
  return <table className="tbl db-tbl db-groups"><caption className="sr-only">{w.title}</caption>
    <thead><tr>{res.columns.map((_, i) => <th key={i} scope="col" className={i ? "r" : ""}>{i ? head(i - 1) : headName(w, res) || <span className="sr-only">{t("Group")}</span>}</th>)}</tr></thead>
    <tbody>{res.rows.map(line)}</tbody>{res.foot && <tfoot>{line(res.foot, -1)}</tfoot>}</table>;
}
