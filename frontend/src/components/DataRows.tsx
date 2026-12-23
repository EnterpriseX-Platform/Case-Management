"use client";
import { cell, Rows } from "@/lib/datasets";
import { locale, t } from "@/lib/i18n";

/** The rows of a data set as a table. */
export default function DataRowsTable({ d }: { d: Rows }) {
  const num = (k: string) => k === "number" || k === "int";
  return <div className="tbl-wrap" tabIndex={0} role="region" aria-label={t("Table")}><table className="tbl"><thead><tr>{d.cols.map((c) => <th key={c.name} className={num(c.kind) ? "num" : ""}>{c.field === "count" ? t("Count") : c.label}</th>)}</tr></thead>
    <tbody>{d.rows.map((r, i) => <tr key={i}>{r.map((v, j) => <td key={j} className={num(d.cols[j].kind) ? "num" : ""}>{cell(v, d.cols[j].kind, locale(), d.cols[j].money)}</td>)}</tr>)}</tbody></table></div>;
}
