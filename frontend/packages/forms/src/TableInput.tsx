"use client";
// A table to fill in: rows to add, copy, move and take out, cells pasted from
// Excel, rows in groups with a subtotal each. Rows the form starts with may
// have to stay, and some of their cells may not change; the server checks both.
import { Fragment, useState } from "react";
import type { Field as F } from "@lowcode/core/types";
import { fieldValue } from "@lowcode/core/format";
import { t } from "@lowcode/core/i18n";
import { dayError } from "@lowcode/core/dates";
import { headOf, isNumber, totalText } from "@lowcode/core/numbers";
import { loadOrgs, orgNames } from "@lowcode/core/orgs";
import { peopleOptions, usePeople } from "@lowcode/core/people";
import { cellsOf, copyRow, emptyRow, Group, groupsOf, isCells, moveRow, paste, Pasted, Row, shutCell, startOf } from "./rows";
import { follow } from "@lowcode/core/choice";
import { pastedNames, useNamedColumns } from "@lowcode/core/lists";
import { useOutside } from "@lowcode/core/outside";
import { Input, cellError } from "./FormRenderer";

type Aria = { "aria-label"?: string; "aria-labelledby"?: string; "aria-describedby"?: string; "aria-invalid"?: boolean };
const PATH = { up: "M4 10l4-4 4 4", down: "M4 6l4 4 4-4", copy: "M6 6h7v7H6zM10 6V3H3v7h3", out: "M4 4l8 8M12 4l-8 8", add: "M8 3v10M3 8h10" };
/** A small button of a row. */
export function RowBtn({ d, label, ...p }: { d: keyof typeof PATH; label: string } & React.ButtonHTMLAttributes<HTMLButtonElement>) {
  return <button type="button" className="rb" aria-label={label} title={label} {...p}><svg viewBox="0 0 16 16" width="16" height="16" fill="none" stroke="currentColor" strokeWidth="1.500" aria-hidden><path d={PATH[d]} /></svg></button>;
}

/** The heading of a group: its name folds it, and the columns with a total show their subtotal. */
export function GroupRow({ f, cols, g, rows, open, onFold, lead, end }: { f: { columns?: F[]; groupBy?: string }; cols: F[]; g: Group; rows: Row[]; open: boolean; onFold?: () => void; /** cells before the first column */ lead: number; end?: React.ReactNode }) {
  const c = f.columns!.find((x) => x.key === f.groupBy)!, first = cols.findIndex((x) => x.total && isNumber(x));
  const name = g.value === undefined ? t("Not chosen yet") : fieldValue(g.value, c);
  const sum = (x: F) => totalText(x, g.at.reduce((n, i) => n + (Number(rows[i][x.key]) || 0), 0));
  const beside = first === 0 && !lead; // no room before the first subtotal: it stands beside the name
  const span = first < 0 || beside ? cols.length + lead : first + lead;
  const words = <><b>{name}</b> <span className="tg-n">({g.at.length})</span>{beside && cols.filter((x) => x.total && isNumber(x)).map((x) => <span key={x.key} className="tg-s">{x.label} {sum(x)}</span>)}</>;
  return <tr className="tg"><th colSpan={span} scope="rowgroup">{onFold ? <button type="button" aria-expanded={open} onClick={onFold}><svg viewBox="0 0 16 16" width="16" height="16" fill="none" stroke="currentColor" strokeWidth="1.500" aria-hidden><path d={open ? PATH.down : "M6 4l4 4-4 4"} /></svg>{words}</button> : words}</th>
    {first >= 0 && !beside && cols.slice(first).map((x) => <td key={x.key} data-label={x.total ? headOf(x) : ""} className={isNumber(x) ? "num" : ""}>{x.total && isNumber(x) ? sum(x) : ""}</td>)}{end}</tr>;
}

const NONE: F[] = [];
export default function TableInput({ f, v, set, ro, a = {}, around }: { f: F; v: unknown; set: (v: Row[]) => void; ro?: boolean; a?: Aria; /** what was filled in beside the table: choices of a column can depend on it */ around?: Record<string, any> }) {
  const rows: Row[] = Array.isArray(v) ? v : [], outside = !!useOutside();
  const all = useNamedColumns(f.columns ?? NONE, rows);
  // a table inside a row has the whole width under that row
  const cols = all.filter((c) => c.type !== "table"), inner = all.filter((c) => c.type === "table");
  const [shut, setShut] = useState<string[]>([]);
  const [box, setBox] = useState<string>();
  const [did, setDid] = useState<{ x: Pasted; before: Row[] }>();
  usePeople(cols.some((c) => c.type === "user"));
  const more = !ro && !f.fixedRows, lead = f.rowNo ? 1 : 0, wide = cols.length + lead + (more ? 1 : 0);
  const groups = groupsOf({ columns: all, groupBy: f.groupBy }, rows);
  const put = (n: Row[]) => { setDid(undefined); set(n); };
  const cell = (i: number, p: Row, k: string) => put(rows.map((r, j) => (j === i ? follow(all, { ...r, ...p }, k, r) : r)));
  const must = (c: F) => !ro && !!c.required && !c.readOnly && !c.calc;
  const sums = cols.map((c) => (c.total && isNumber(c) ? rows.reduce((n, r) => n + (Number(r[c.key]) || 0), 0) : undefined));

  // pasted cells go on from the row and column they were pasted into, in the order people see
  const take = async (text: string, row: number, col: number) => {
    if (cols.some((c) => c.type === "org")) await loadOrgs();
    const seen = groups ? groups.flatMap((g) => g.at) : rows.map((_, i) => i);
    const listed = await pastedNames(cols, cellsOf(text).flat(), outside);
    const names = (c: F) => (c.from?.list ? listed.get(c.key) : c.options?.length ? c.options : c.type === "user" ? peopleOptions() : c.type === "org" ? Object.entries(orgNames).map(([value, label]) => ({ value, label })) : undefined);
    const fresh = !f.fixedRows && row < 0 && rows.every(emptyRow);
    const x = paste(f, fresh ? [] : seen.map((i) => rows[i]), text, row >= 0 ? seen.indexOf(row) : f.fixedRows || fresh ? 0 : rows.length, col, names);
    const n = fresh ? [] : rows.slice();
    x.rows.forEach((r, j) => { if (!fresh && j < seen.length) n[seen[j]] = r; else n.push(r); });
    set(n); setDid({ x, before: rows }); setBox(undefined);
  };
  const onPaste = (e: React.ClipboardEvent) => {
    const at = (e.target as HTMLElement).closest?.<HTMLElement>("td[data-c]"), text = e.clipboardData.getData("text/plain");
    if (ro || !at || !isCells(text, (e.target as HTMLElement).tagName === "TEXTAREA")) return;
    e.preventDefault(); e.stopPropagation();
    void take(text, Number(at.dataset.r), Number(at.dataset.c));
  };

  const line = (r: Row, i: number, no: number, g?: Group) => {
    const place = g?.at ?? rows.map((_, j) => j), at = place.indexOf(i), row = `${t("row")} ${no}`;
    return <Fragment key={i}>
      <tr className={inner.length ? "tin-p" : undefined}>
        {lead > 0 && <td className="tin-n" data-label={t("No.")}>{no}</td>}
        {cols.map((c, j) => { const bad = (!!a["aria-invalid"] && !!cellError(c, r[c.key], { ...around, ...r }, cols)) || (!ro && c.type === "date" && !!dayError(c, r[c.key], { ...around, ...r }, cols)); return (
          <td key={c.key} data-r={i} data-c={j} data-label={headOf(c)} className={(isNumber(c) ? "num" : "") + (bad ? " bad" : "")}>
            <Input f={c.unit ? { ...c, unit: undefined } : c} v={r[c.key]} ro={ro || shutCell(f, c, r)} around={{ ...around, ...r }} fields={cols} a={{ "aria-label": `${c.label} ${row}`, "aria-invalid": bad || undefined, "aria-required": must(c) || undefined }}
              set={(x, extra) => { cell(i, { ...extra, [c.key]: x }, c.key); if (c.key === f.groupBy) setShut(shut.filter((k) => k !== String(x ?? ""))); }} />
          </td>
        ); })}
        {more && <td className="tin-x"><div className="rbs">
          <RowBtn d="up" label={`${t("Move up")}: ${row}`} disabled={at === 0} onClick={() => put(moveRow(rows, i, -1, g))} />
          <RowBtn d="down" label={`${t("Move down")}: ${row}`} disabled={at === place.length - 1} onClick={() => put(moveRow(rows, i, 1, g))} />
          <RowBtn d="copy" label={`${t("Duplicate")}: ${row}`} onClick={() => put([...rows.slice(0, i + 1), copyRow(all, r), ...rows.slice(i + 1)])} />
          {startOf(f, r)?.keep ? <span className="rb" /> : <RowBtn d="out" label={`${t("Remove")}: ${row}`} onClick={() => put(rows.filter((_, j) => j !== i))} />}
        </div></td>}
      </tr>
      {inner.map((c) => (
        <tr key={c.key} className="tin-sub"><td colSpan={wide}>
          <div className="tin-l">{c.label}{must(c) && <span className="req"> *</span>}</div>
          <Input f={c} v={r[c.key]} ro={ro || shutCell(f, c, r)} around={{ ...around, ...r }} a={{ "aria-label": `${c.label} ${row}` }} set={(x) => cell(i, { [c.key]: x }, c.key)} />
        </td></tr>
      ))}
    </Fragment>;
  };
  let no = 0;
  return (
    <div className="tin" onPaste={onPaste}>
      <table className="tbl tbl-in" aria-label={a["aria-label"]} aria-labelledby={a["aria-labelledby"]} aria-describedby={a["aria-describedby"]}>
        <thead><tr>{lead > 0 && <th scope="col" className="tin-n">{t("No.")}</th>}{cols.map((c) => <th key={c.key} scope="col" className={isNumber(c) ? "num" : ""}>{headOf(c)}{must(c) && <span className="req" title={t("Required")}> *</span>}</th>)}{more && <th><span className="sr">{t("Change the row")}</span></th>}</tr></thead>
        <tbody>
          {!groups ? rows.map((r, i) => line(r, i, i + 1)) : groups.map((g) => {
            const open = !shut.includes(g.key);
            return <Fragment key={`g:${g.key}`}>
              <GroupRow f={{ columns: all, groupBy: f.groupBy }} cols={cols} g={g} rows={rows} lead={lead} open={open} onFold={() => setShut(open ? [...shut, g.key] : shut.filter((k) => k !== g.key))}
                end={more && <td className="tin-x"><RowBtn d="add" label={t("Add a row to this group")} onClick={() => { setShut(shut.filter((k) => k !== g.key)); put([...rows, g.value === undefined ? {} : { [f.groupBy!]: g.value }]); }} /></td>} />
              {g.at.map((i) => { no++; return open ? line(rows[i], i, no, g) : null; })}
            </Fragment>;
          })}
        </tbody>
        {rows.length > 0 && sums.some((n) => n !== undefined) && (
          <tfoot><tr>{lead > 0 && <td />}{cols.map((c, i) => <td key={c.key} data-label={sums[i] === undefined ? "" : headOf(c)} className={isNumber(c) ? "num" : ""}>{sums[i] !== undefined ? totalText(c, sums[i]!) : i === 0 ? t("Total") : ""}</td>)}{more && <td />}</tr></tfoot>
        )}
      </table>
      {!ro && <div className="tin-b">
        {more && <button type="button" className="btn-s" onClick={() => put([...rows, {}])}>{t("Add row")}</button>}
        {(more || rows.length > 0) && <button type="button" className="btn-s" aria-expanded={box !== undefined} onClick={() => setBox(box === undefined ? "" : undefined)}>{t("Paste from Excel")}</button>}
      </div>}
      {box !== undefined && <div className="tin-paste">
        <label><span>{t("Copy the cells in Excel and paste them here. The columns must be in the same order as in this table.")}</span>
          <textarea autoFocus rows={4} value={box} onChange={(e) => setBox(e.target.value)} onPaste={(e) => { const x = e.clipboardData.getData("text/plain"); if (x.trim()) { e.preventDefault(); e.stopPropagation(); void take(x, -1, 0); } }} /></label>
        <div className="tin-b"><button type="button" className="btn-s" disabled={!box.trim()} onClick={() => take(box, -1, 0)}>{t("Put into the table")}</button><button type="button" className="link" onClick={() => setBox(undefined)}>{t("Cancel")}</button></div>
      </div>}
      <div role="status" className="tin-did">{did && <>
        {did.x.added > 0 && <span>{t("Rows added")}: {did.x.added}</span>}{did.x.changed > 0 && <span>{t("Rows changed")}: {did.x.changed}</span>}
        {did.x.bad > 0 && <b>{t("Cells left empty because the value does not fit the column")}: {did.x.bad}</b>}{did.x.left > 0 && <b>{t("Rows left out because the table takes no more")}: {did.x.left}</b>}
        <button type="button" className="link" onClick={() => put(did.before)}>{t("Undo")}</button></>}</div>
    </div>
  );
}
