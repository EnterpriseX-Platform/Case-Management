"use client";
// Read-only pages of a form as something to read, not a form with grey
// boxes: labels beside values, tables as tables, and what was left empty
// folded away. The part names on top jump to their place.
import { useOrgNames } from "@lowcode/core/orgs";
import { usePeople } from "@lowcode/core/people";
import type { Field as F, FormPage } from "@lowcode/core/types";
import { fieldValue } from "@lowcode/core/format";
import { t } from "@lowcode/core/i18n";
import { headOf, isNumber, totalText } from "@lowcode/core/numbers";
import { shown } from "@lowcode/ui/Tone";
import { FileField } from "./Files";
import FormNote from "./FormNote";
import { AskChange, useAsking } from "./Points";
import { isShown } from "./FormRenderer";
import { SCORE_COLUMNS } from "./score";
import { ScoreResult } from "./ScoreInput";
import { GroupRow } from "./TableInput";
import { groupsOf } from "./rows";
import { Fragment, useRef, useState } from "react";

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
        const has = p.fields.filter((f) => f.type === "note" || filled(data[f.key]));
        const none = p.fields.filter((f) => !has.includes(f));
        return (
          <section key={p.key} data-part={p.key} className="ro-part">
            <h3>{p.title}</h3>
            <dl>
              {has.map((f) => {
                if (f.type === "note") return <div key={f.key} className="wide"><FormNote f={f} /></div>;
                const v = data[f.key];
                const wide = f.type === "table" || f.type === "score" || f.type === "file" || f.type === "textarea" || (typeof v === "string" && v.length > 80);
                return (
                  <div key={f.key} data-field={f.key} className={wide ? "wide" : ""}>
                    <dt>{f.label}<AskChange field={f.key} label={f.label} /></dt>
                    <dd>{f.type === "score" && Array.isArray(v) ? <><RoTable f={{ rowNo: true, columns: SCORE_COLUMNS.map((c) => ({ ...c, label: t(c.label) })) }} rows={v} /><ScoreResult f={f} v={v} /></> : f.type === "table" && Array.isArray(v) ? <RoTable f={f} rows={v} ask={f.key} /> : f.type === "file" ? <FileField value={v} onChange={() => {}} readOnly /> : shown(v, f as any)}</dd>
                  </div>
                );
              })}
            </dl>
            {none.length > 0 && <details className="ro-none"><summary>{t("Left empty")} ({none.length})</summary><p>{none.map((f, i) => <Fragment key={f.key}>{i > 0 && ", "}{f.label}<AskChange field={f.key} label={f.label} /></Fragment>)}</p></details>}
          </section>
        );
      })}
    </div>
  );
}

/** A field, or a table with a column, that holds a person. */
export const isPerson = (f: { type: string; columns?: { type: string }[] }): boolean => f.type === "user" || !!f.columns?.some(isPerson);

export function RoTable({ f, rows, flat, ask }: { f: { columns?: F[]; groupBy?: string; rowNo?: boolean }; rows: Record<string, any>[]; /** every group open, nothing to press: on paper */ flat?: boolean; /** the table as a question, when its rows can be marked for a change */ ask?: string }) {
  const [shut, setShut] = useState<string[]>([]);
  const mark = useAsking(ask);
  const groups = groupsOf(f, rows), lead = f.rowNo ? 1 : 0;
  // columns nobody filled only take room; what the rows are grouped by stands above them
  const all = (f.columns ?? []).filter((c) => rows.some((r) => filled(r[c.key])) && !(groups && c.key === f.groupBy));
  const cols = all.filter((c) => c.type !== "table"), inner = all.filter((c) => c.type === "table");
  const num = isNumber;
  const sum = (c: F) => rows.reduce((n, r) => n + (Number(r[c.key]) || 0), 0);
  let no = 0;
  const line = (r: Record<string, any>, i: number, n: number) => <Fragment key={i}>
    <tr className={inner.length ? "tin-p" : undefined}>{lead > 0 && <td className="tin-n">{n}</td>}{cols.map((c) => <td key={c.key} className={num(c) ? "num" : ""}>{!filled(r[c.key]) ? "" : c.type === "file" && !flat ? <FileField value={r[c.key]} onChange={() => {}} readOnly /> : shown(r[c.key], { ...c, unit: undefined })}</td>)}{mark && <td><AskChange field={ask!} row={i} label={`${t("row")} ${n}`} /></td>}</tr>
    {inner.filter((c) => filled(r[c.key])).map((c) => <tr key={c.key} className="tin-sub"><td colSpan={cols.length + lead + (mark ? 1 : 0)}><div className="tin-l">{c.label}</div><RoTable f={c} rows={r[c.key]} flat={flat} /></td></tr>)}
  </Fragment>;
  return (
    <div className="ro-scroll">
      <table className="tbl ro-tbl">
        <thead><tr>{lead > 0 && <th scope="col" className="tin-n">{t("No.")}</th>}{cols.map((c) => <th key={c.key} scope="col" className={num(c) ? "num" : ""}>{headOf(c)}</th>)}{mark && <th><span className="sr">{t("Ask for a change")}</span></th>}</tr></thead>
        <tbody>{!groups ? rows.map((r, i) => line(r, i, i + 1)) : groups.map((g) => {
          const open = !!flat || !shut.includes(g.key);
          return <Fragment key={`g:${g.key}`}>
            <GroupRow f={f} cols={cols} g={g} rows={rows} lead={lead} open={open} onFold={flat ? undefined : () => setShut(open ? [...shut, g.key] : shut.filter((k) => k !== g.key))} />
            {g.at.map((i) => { no++; return open ? line(rows[i], i, no) : null; })}
          </Fragment>;
        })}</tbody>
        {cols.some((c) => c.total) && <tfoot><tr>{lead > 0 && <td />}{cols.map((c, i) => <td key={c.key} className={num(c) ? "num" : ""}>{c.total ? totalText(c, sum(c)) : i === 0 ? t("Total") : ""}</td>)}{mark && <td />}</tr></tfoot>}
      </table>
    </div>
  );
}
