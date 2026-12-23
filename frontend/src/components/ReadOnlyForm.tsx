"use client";
// Read-only pages of a form as something to read, not a form with grey
// boxes: labels beside values, tables as tables, and what was left empty
// folded away. The part names on top jump to their place.
import { useOrgNames } from "@/lib/orgs";
import { usePeople } from "@/lib/people";
import { Field as F, FormPage } from "@/lib/api";
import { fieldValue } from "@/lib/format";
import { locale, t } from "@/lib/i18n";
import { FileField } from "./Files";
import { isShown } from "./FormRenderer";
import { Fragment, useRef } from "react";

const filled = (v: unknown) => v !== undefined && v !== null && v !== "" && !(Array.isArray(v) && !v.length);
type Part = { key: string; title: string; fields: F[] };

/** Splits the pages into parts at their section headings. */
export function partsOf(pages: FormPage[], fields: F[], data: Record<string, any>, first?: string): Part[] {
  const out: Part[] = [];
  for (const p of pages) {
    let cur: Part = { key: p.key, title: p.title, fields: [] };
    for (const f of fields) {
      if ((f.page ?? first) !== p.key || !isShown(f, data)) continue;
      if (f.type === "section") {
        if (cur.fields.length) out.push(cur);
        cur = { key: f.key, title: f.label, fields: [] };
      } else cur.fields.push(f);
    }
    if (cur.fields.length) out.push(cur);
  }
  return out;
}

export default function ReadOnlyForm({ parts, data }: { parts: Part[]; data: Record<string, any> }) {
  useOrgNames();
  usePeople(parts.some((p) => p.fields.some(isPerson)));
  const root = useRef<HTMLDivElement>(null);
  const show = (k: string) => root.current?.querySelector(`[data-part="${CSS.escape(k)}"]`)?.scrollIntoView({ block: "start" });
  return (
    <div className="ro" ref={root}>
      {parts.length > 1 && (
        <nav className="ro-nav" aria-label={t("Parts")}>
          {parts.map((p) => <button key={p.key} type="button" onClick={() => show(p.key)}>{p.title}</button>)}
        </nav>
      )}
      {parts.map((p) => {
        const has = p.fields.filter((f) => filled(data[f.key]));
        const none = p.fields.filter((f) => !filled(data[f.key]));
        return (
          <section key={p.key} data-part={p.key} className="ro-part">
            <h3>{p.title}</h3>
            <dl>
              {has.map((f) => {
                const v = data[f.key];
                const wide = f.type === "table" || f.type === "file" || f.type === "textarea" || (typeof v === "string" && v.length > 80);
                return (
                  <div key={f.key} data-field={f.key} className={wide ? "wide" : ""}>
                    <dt>{f.label}</dt>
                    <dd>{f.type === "table" && Array.isArray(v) ? <RoTable f={f} rows={v} /> : f.type === "file" ? <FileField value={v} onChange={() => {}} readOnly /> : fieldValue(v, f as any)}</dd>
                  </div>
                );
              })}
            </dl>
            {none.length > 0 && <details className="ro-none"><summary>{t("Left empty")} ({none.length})</summary><p>{none.map((f) => f.label).join(" · ")}</p></details>}
          </section>
        );
      })}
    </div>
  );
}

/** A field, or a table with a column, that holds a person. */
export const isPerson = (f: { type: string; columns?: { type: string }[] }): boolean => f.type === "user" || !!f.columns?.some(isPerson);

export function RoTable({ f, rows }: { f: { columns?: F[] }; rows: Record<string, any>[] }) {
  // columns nobody filled only take room
  const all = (f.columns ?? []).filter((c) => rows.some((r) => filled(r[c.key])));
  const cols = all.filter((c) => c.type !== "table"), inner = all.filter((c) => c.type === "table");
  const num = (c: F) => c.type === "number" || c.type === "money";
  const sum = (c: F) => rows.reduce((n, r) => n + (Number(r[c.key]) || 0), 0);
  return (
    <div className="ro-scroll">
      <table className="tbl ro-tbl">
        <thead><tr>{cols.map((c) => <th key={c.key} scope="col" className={num(c) ? "num" : ""}>{c.label}</th>)}</tr></thead>
        <tbody>{rows.map((r, i) => <Fragment key={i}>
          <tr className={inner.length ? "tin-p" : undefined}>{cols.map((c) => <td key={c.key} className={num(c) ? "num" : ""}>{filled(r[c.key]) ? fieldValue(r[c.key], c as any) : ""}</td>)}</tr>
          {inner.filter((c) => filled(r[c.key])).map((c) => <tr key={c.key} className="tin-sub"><td colSpan={cols.length}><div className="tin-l">{c.label}</div><RoTable f={c} rows={r[c.key]} /></td></tr>)}
        </Fragment>)}</tbody>
        {cols.some((c) => c.total) && <tfoot><tr>{cols.map((c, i) => <td key={c.key} className={num(c) ? "num" : ""}>{c.total ? sum(c).toLocaleString(locale(), { maximumFractionDigits: 6 }) : i === 0 ? t("Total") : ""}</td>)}</tr></tfoot>}
      </table>
    </div>
  );
}
