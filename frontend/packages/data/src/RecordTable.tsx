"use client";
// Records of a system outside as a list: search, filters, order, pages, and
// buttons in each row. On a phone each row is a card.
import { useEffect, useState } from "react";
import DateInput from "@lowcode/ui/DateInput";
import Dropdown from "@lowcode/ui/Dropdown";
import { useDialog } from "@lowcode/ui/useDialog";
import { t } from "@lowcode/core/i18n";
import Link from "@lowcode/core/nav";
import { tx, type Text } from "@lowcode/core/text";
import { Quiet, ReadTrouble, WriteSaid } from "./BlockState";
import type { Column, Op, OpenWrite, ReadAnswer, Table } from "./types";
import Unknown, { OpenWrites } from "./Unknown";
import { useRows } from "./useRows";
import { useRun } from "./useRun";
import { cellText, fromForm, headingOf } from "./values";
import { narrowed, setTest, turned, type Test, type View } from "./view";
import { fill, outcomeText } from "./words";

export type RowAct = { op: Op; label: string; tone?: string; /** asked first */ ask?: Text };
type P = {
  table: Table; op: Op; /** the names of the columns, in their order; none: all of them */ columns?: string[]; size?: number; filters?: string[];
  view: View; onView: (v: View) => void; /** the address of a row */ hrefOf?: (ref: string) => string; acts?: RowAct[];
  /** the button above the list */ add?: { op: Op; label: string; href: string };
  /** said when there is nothing */ empty?: string; name: string; as?: string; preview?: boolean; still?: boolean; open?: OpenWrite[];
  /** this person may not: the page leaves the block out */ onClosed?: () => void;
};
const NUMBER = new Set(["number", "money"]);
const PLACES = 5; // grey rows while the first ones come

/** What an operation says while nobody can use it. */
export const notNow = (op: Op) => (op.state === "ready" ? undefined : outcomeText({ outcome: op.state }, ""));

export default function RecordTable(p: P) {
  const { table, op, view, onView, preview } = p, system = tx(table.system), size = p.size ?? 20;
  const got = useRows(table, op, view, size, { as: p.as, still: p.still }), a = got.good;
  const run = useRun(table.key), dlg = useDialog(), closed = got.closed, { onClosed } = p;
  useEffect(() => { if (closed) onClosed?.(); }, [closed, onClosed]);
  const col = (k: string) => table.columns.find((c) => c.key === k), given = a?.columns ?? op.columns ?? [];
  const cols = (p.columns?.length ? p.columns : op.columns ?? []).filter((k) => given.includes(k) || (preview && col(k)?.personal)).flatMap((k) => col(k) ?? []);
  const lead = Math.max(0, cols.findIndex((c) => c.key === table.title)), by = view.sort ? view : { sort: op.first?.column, desc: op.first?.desc };
  const stops = notNow(op), busy = run.now.phase === "sending" || run.now.phase === "unknown";
  const act = async (x: RowAct, ref: string, title: string) => {
    const removes = x.op.does === "remove", asked = tx(x.ask);
    if ((removes || asked) && !await dlg.confirm(removes ? `${x.label}: ${title}` : asked, { ok: x.label, danger: removes || x.tone === "red", body: removes ? <>{asked && <p>{asked}</p>}<p>{fill(t("It is removed from {system}, for every program that uses it. This cannot be undone."), { system })}</p></> : <p>{title}</p> })) return;
    void run.send(x.op.op, { ref, ...(removes ? { sure: true } : { values: {} }) }, p.as, p.still);
  };
  const retry = run.now.op && run.now.sent ? () => void run.send(run.now.op!, run.now.sent!, p.as, p.still) : undefined;
  const acts = p.acts ?? [], label = (x: RowAct, title: string) => `${x.label}: ${title}`;
  const nothing = a && !a.rows?.length;

  if (closed) return null; // the page says it, or leaves the block out
  return <div className="ox-list">
    {dlg.node}
    {(op.find || !!p.filters?.length || p.add) && <div className="cx-tools">
      {op.find && <Search value={view.q ?? ""} onChange={(q) => onView({ ...view, page: undefined, q: q || undefined })} />}
      {(p.filters ?? []).filter((k) => op.filter?.includes(k)).flatMap((k) => col(k) ?? []).map((c) => <Filter key={c.key} c={c} view={view} onView={onView} />)}
      {narrowed(view) && <button type="button" className="link" onClick={() => onView({ sort: view.sort, desc: view.desc })}>{t("Clear")}</button>}
      {p.add && <span className="ox-add">{notNow(p.add.op) ? <><button type="button" className="btn" disabled>{p.add.label}</button> <span className="small muted">{notNow(p.add.op)}</span></> : <Link className="btn" href={p.add.href}>{p.add.label}</Link>}</span>}
    </div>}
    {!!p.open?.length && <OpenWrites list={p.open} table={table} ops={[p.add?.op.op, ...acts.map((x) => x.op.op)]} not={run.now.request} />}
    {run.now.phase === "unknown" ? <Unknown run={run} system={system} name={tx(table.ops.find((o) => o.op === run.now.op)?.name)} /> : <WriteSaid w={run.now} system={system} again={retry} removing={table.ops.find((o) => o.op === run.now.op)?.does === "remove"} />}
    {stops ? <Quiet>{stops}</Quiet> : got.bad && !a ? <ReadTrouble bad={got.bad} system={system} again={got.again} /> : <>
      {got.bad && a && <ReadTrouble bad={got.bad} system={system} at={a.at} again={got.again} />}
      {nothing ? <div className="wq-empty">{narrowed(view) ? t("Nothing fits these filters") : p.empty || t("There is nothing here now.")}</div> :
        <div className={"cx-wrap wq-scroll" + (a && got.loading ? " ox-old" : "")} aria-busy={got.loading || !a || undefined}><table className="tbl cx" aria-label={p.name}>
          <thead><tr>{cols.map((c) => { const on = by.sort === c.key, head = headingOf(c) + (c.unit && NUMBER.has(c.type) ? ` (${c.unit})` : ""); return <th key={c.key} scope="col" className={NUMBER.has(c.type) ? "num" : undefined} aria-sort={on ? (by.desc ? "descending" : "ascending") : undefined}>
            {op.sort?.includes(c.key) ? <button type="button" className="wq-th" onClick={() => onView(turned(view, by, c.key))}>{head}<span aria-hidden>{on ? (by.desc ? " ↓" : " ↑") : ""}</span></button> : head}</th>; })}
            {acts.length > 0 && <th><span className="sr-only">{t("Actions")}</span></th>}</tr></thead>
          <tbody>{!a ? Array.from({ length: Math.min(size, PLACES) }, (_, i) => <tr key={i}>{cols.map((c) => <td key={c.key}><i className="ox-g" /></td>)}{acts.length > 0 && <td />}</tr>)
            : a.rows!.map((r) => <tr key={r.ref}>{cols.map((c, i) => {
              const hidden = preview && c.personal, v = r.cells[a.columns!.indexOf(c.key)], text = hidden ? t("not shown in a preview") : cellText({ ...c, unit: undefined }, v);
              return <td key={c.key} data-l={headingOf(c)} className={((i === lead ? "cx-main" : "") + (NUMBER.has(c.type) ? " num" : "") + (["date", "time"].includes(c.type) ? " nw" : "") + (!text && i !== lead ? " e" : "")).trim() || undefined}>
                {i === lead ? p.hrefOf ? <Link href={p.hrefOf(r.ref)}>{text || r.title || "-"}</Link> : <b>{text || r.title || "-"}</b> : hidden ? <span className="muted">{text}</span> : text}</td>;
            })}{acts.length > 0 && <td className="nw cl-acts">{acts.map((x) => <button key={x.op.op} type="button" className={"btn-s cl-act" + (x.op.does === "remove" || x.tone === "red" ? " danger" : "")} disabled={busy || x.op.state !== "ready"} title={notNow(x.op)} aria-label={label(x, r.title)} onClick={() => void act(x, r.ref, r.title)}>{x.label}</button>)}</td>}</tr>)}</tbody>
        </table></div>}
      {a && (!nothing || (a.page ?? 1) > 1) && <Pages a={a} onPage={(page) => onView({ ...view, page })} />}
    </>}
    {acts.some((x) => x.op.state !== "ready") && <p className="small muted">{acts.filter((x) => x.op.state !== "ready").map((x) => `${x.label}: ${notNow(x.op)}`).join(" ")}</p>}
  </div>;
}

/** "26–50 of 312", as far as it is known, and the way to the pages beside. */
export function countOf(a: ReadAnswer): string {
  const page = a.page ?? 1, size = a.size ?? 20, from = (page - 1) * size + 1, here = `${from.toLocaleString()}–${(from + (a.rows?.length ?? 1) - 1).toLocaleString()}`;
  if (!a.rows?.length || !a.total || a.total.how === "unknown") return "";
  return `${here} ${t(a.total.how === "over" ? "of more than" : "of")} ${a.total.n.toLocaleString()}`;
}
function Pages({ a, onPage }: { a: ReadAnswer; onPage: (n: number) => void }) {
  const page = a.page ?? 1;
  return <nav className="cx-pages" aria-label={t("Pages")}><span aria-live="polite">{countOf(a)}</span>
    {(page > 1 || a.more) && <div><button type="button" className="cx-pg" disabled={page <= 1} onClick={() => onPage(page - 1)}>{t("Previous page")}</button><button type="button" className="cx-pg" disabled={!a.more} onClick={() => onPage(page + 1)}>{t("Next page")}</button></div>}</nav>;
}

/** Text that counts when it is finished: with Enter, on leaving, or after a moment. */
function Written({ value, label, onChange, number, wait }: { value: string; label: string; onChange: (v: string) => void; number?: boolean; wait?: boolean }) {
  const [v, setV] = useState(value);
  useEffect(() => setV(value), [value]);
  const send = (x = v) => { if (x.trim() !== value) onChange(x.trim()); };
  useEffect(() => { if (!wait || v.trim() === value || [...v.trim()].length === 1) return; const id = setTimeout(() => send(), 500); return () => clearTimeout(id); }, [v]); // eslint-disable-line react-hooks/exhaustive-deps
  return <input type={wait ? "search" : "text"} inputMode={number ? "decimal" : undefined} className={wait ? "wq-search" : "ox-f"} value={v} placeholder={label} aria-label={label} onChange={(x) => setV(x.target.value)} onBlur={() => send()} onKeyDown={(x) => { if (x.key === "Enter") { x.preventDefault(); send(); } }} />;
}
const Search = ({ value, onChange }: { value: string; onChange: (v: string) => void }) => <Written wait value={value} label={t("Search")} onChange={onChange} />;

function Filter({ c, view, onView }: { c: Column; view: View; onView: (v: View) => void }) {
  const head = headingOf(c), at = (op: Test["op"]) => view.where?.find((x) => x.column === c.key && x.op === op)?.values ?? [], put = (op: Test["op"], values: string[]) => onView(setTest(view, c.key, op, values));
  if (c.type === "choice") return <Dropdown multiple placeholder={head} a={{ "aria-label": head }} options={(c.options ?? []).map((o) => ({ value: o.value, label: tx(o.label) || o.value }))} value={at("in")} onChange={(v: string[]) => put("in", v)} />;
  if (c.type === "yesno") return <Dropdown placeholder={head} prefix={head} a={{ "aria-label": head }} options={[{ value: "true", label: t("Yes") }, { value: "false", label: t("No") }]} value={at("eq")[0] ?? ""} onChange={(v: string) => put("eq", v ? [v] : [])} />;
  if (c.type === "date" || c.type === "time") {
    // a column with a time takes the whole of the last day
    const day = (v?: string) => v?.slice(0, 10) ?? "", full = (v: string, end: boolean) => { if (!v || c.type === "date") return v; const x = `${v}T${end ? "23:59:59" : "00:00:00"}`; return c.zone ? new Date(x).toISOString() : x; };
    const local = (v?: string) => { if (!v || !c.zone) return day(v); const d = new Date(v); return isNaN(d.getTime()) ? "" : new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 10); };
    return <span className="ox-range" role="group" aria-label={head}><span className="small">{head}</span><DateInput label={`${head}: ${t("from")}`} value={local(at("gte")[0])} onChange={(v) => put("gte", [full(v, false)])} /><span aria-hidden>–</span><DateInput label={`${head}: ${t("up to")}`} value={local(at("lte")[0])} onChange={(v) => put("lte", [full(v, true)])} /></span>;
  }
  const number = (v: string) => String(fromForm(c, v) ?? "");
  if (NUMBER.has(c.type)) return <span className="ox-range" role="group" aria-label={head}><span className="small">{head}</span><Written number label="≥" value={at("gte")[0] ?? ""} onChange={(v) => put("gte", [number(v)])} /><Written number label="≤" value={at("lte")[0] ?? ""} onChange={(v) => put("lte", [number(v)])} /></span>;
  return <Written label={head} value={at("eq")[0] ?? ""} onChange={(v) => put("eq", [v])} />;
}
