"use client";
// One record of a system outside: to read, to fill in, to change and to
// remove. What was typed stays until it is certain that it was saved.
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useDialog } from "@lowcode/ui/useDialog";
import { useUnsaved } from "@lowcode/ui/useUnsaved";
import { t } from "@lowcode/core/i18n";
import { tx } from "@lowcode/core/text";
import FormRenderer, { validate } from "@lowcode/forms/FormRenderer";
import { Grey, Quiet, ReadTrouble, WriteSaid } from "./BlockState";
import Changed, { Beside } from "./Changed";
import { notNow } from "./RecordTable";
import type { Op, OpenWrite, Row, Table } from "./types";
import Unknown, { OpenWrites } from "./Unknown";
import { useRow } from "./useRow";
import { useRun } from "./useRun";
import { changedIn, formOf, layOut, type Cells, type Data } from "./values";
import { faultText, fill, outcomeText } from "./words";
import type { Writing } from "./writing";

type P = {
  table: Table; /** the names of the columns, in their order */ columns?: string[]; open?: Op; add?: Op; save?: Op; remove?: Op; /** on the button that saves */ label?: string;
  /** the record: its sealed name; without one a new one is written */ at?: string; as?: string; preview?: boolean; still?: boolean; waiting?: OpenWrite[];
  /** the page shows another record now, or none */ onRow: (ref?: string) => void;
  /** where the page goes when something was saved; false: it stays */ after: (does: Op["does"]) => boolean;
  /** the list the records stand in, and the way back there */ back: () => void; onClosed?: () => void;
};

export default function RecordForm(p: P) {
  const { table, at, preview } = p, system = tx(table.system), box = useRef<HTMLFormElement>(null), dlg = useDialog();
  const [base, setBase] = useState<Row>(), [gone, setGone] = useState<string>(); // as it was opened; the one that was just removed
  const got = useRow(table, p.open, at === gone ? undefined : at, { as: p.as, still: p.still }), fresh = got.good?.row;
  const write = at ? p.save : p.add, shown = useMemo(() => (p.columns?.length ? p.columns : at ? p.open?.columns ?? [] : []), [p.columns, p.open, at]);
  const { fields, inputs, fixed } = useMemo(() => layOut(table, at ? shown : inOrder(shown, write), write, at ? base : undefined, preview), [table, shown, write, at, base, preview]);
  const [data, setData] = useState<Data>({}), [errs, setErrs] = useState<Record<string, string>>({});
  const opened = at ? base?.cells : undefined, sent = useMemo(() => changedIn(inputs, opened, data), [inputs, opened, data]), dirty = Object.keys(sent).length > 0;

  /** The record as it stands there now is what the form begins with. */
  const take = useCallback((r?: Row) => { setBase(r); setErrs({}); setData(r ? formOf(table.columns, r.cells) : {}); }, [table]);
  const kept = useRef<string>(undefined); // the page already shows this one: only its address is new
  const ended = (w: Writing) => {
    const does = table.ops.find((o) => o.op === w.op)?.does, row = w.answer?.row;
    if (w.phase !== "done" || !does) return;
    if (does === "remove") { setGone(w.sent?.ref); take(); if (!p.after("remove")) { kept.current = ""; p.onRow(); } return; }
    if (row) take(row);
    // it does not say what stands there now: what was sent, until the record was read again
    else if (does === "change") take(base && { ...base, seen: undefined, cells: { ...base.cells, ...w.sent?.values } });
    else take();
    if (!p.after(does) && does === "add" && row?.ref) { kept.current = row.ref; p.onRow(row.ref); }
  };
  const run = useRun(table.key, ended), w = run.now, busy = w.phase === "sending", locked = busy || w.phase === "unknown" || w.phase === "gone" || (!!base && !base.seen && !!got.loading); // or it is read again after a save
  const leave = useUnsaved(dirty && !p.still && w.phase !== "done");

  const first = useRef(at);
  useEffect(() => { // another record, by the menu or the way back of the browser
    if (first.current === at) return;
    first.current = at;
    if (kept.current === (at ?? "")) { kept.current = undefined; return; }
    kept.current = undefined; setGone(undefined); take(); run.reset();
  }, [at, take, run]);
  // what arrives while somebody types does not take away what they typed
  const typing = useRef(false);
  typing.current = dirty && w.phase !== "done";
  useEffect(() => { if (fresh && (!typing.current || !base)) take(fresh); }, [fresh]); // eslint-disable-line react-hooks/exhaustive-deps

  const show = useCallback((key: string) => {
    const el = box.current?.querySelector<HTMLElement>(`[data-field="${CSS.escape(key)}"]`);
    el?.scrollIntoView({ block: "center" }); el?.querySelector<HTMLElement>("input, textarea, button")?.focus({ preventScroll: true });
  }, []);
  const faults = w.phase === "fields" ? w.answer?.fields : undefined;
  useEffect(() => { if (!faults?.length) return; setErrs(Object.fromEntries(faults.map((f) => [f.column, faultText(f, system)]))); const f = faults.find((x) => fields.some((y) => y.key === x.column)); if (f) show(f.column); }, [faults]); // eslint-disable-line react-hooks/exhaustive-deps

  const send = (op: Op, values: Cells, more: { ref?: string; seen?: string; another?: boolean } = {}) => void run.send(op.op, { ...(at && base ? { ref: base.ref, seen: base.seen } : {}), values, ...more }, p.as, p.still);
  const submit = () => {
    if (!write || locked || write.state !== "ready" || w.phase === "changed") return;
    const e = validate(fields, data), bad = fields.find((f) => e[f.key]);
    setErrs(e);
    if (bad) { run.dismiss(); show(bad.key); return; }
    send(write, sent);
  };
  const remove = async () => {
    if (!p.remove || !base) return;
    const label = tx(p.remove.name) || t("Remove");
    if (await dlg.confirm(`${label}: ${base.title}`, { ok: label, danger: true, body: <p>{fill(t("It is removed from {system}, for every program that uses it. This cannot be undone."), { system })}</p> })) void run.send(p.remove.op, { ref: base.ref, seen: base.seen, sure: true }, p.as, p.still);
  };

  const closed = got.closed || (!!at && at !== gone && !p.open), { onClosed } = p;
  useEffect(() => { if (closed) onClosed?.(); }, [closed, onClosed]);
  // nobody could say whether a change was saved: how it stands there now goes beside it
  const looked = w.phase === "unknown" && !!w.looked && !!at, again = got.again;
  useEffect(() => { if (looked) again(); }, [looked, again]);

  if (closed) return null;
  const open = <OpenWrites list={p.waiting ?? []} table={table} ops={[p.add?.op, p.save?.op, p.remove?.op]} not={w.request} />, back = <button type="button" className="btn-o" onClick={p.back}>{t("Back")}</button>;
  const said = <WriteSaid w={w} system={system} removing={table.ops.find((o) => o.op === w.op)?.does === "remove"} again={w.op && w.sent ? () => void run.send(w.op!, w.sent!, p.as, p.still) : undefined} />;
  if (at && at === gone) return <>{open}{said}</>; // on its way to where the page goes next
  if (!at && !p.add) return <>{open}{said}{w.phase !== "done" && <Quiet>{t("Choose a record from the list first")}</Quiet>}</>;
  if (at && !base) return <>{open}{p.open && notNow(p.open) ? <Quiet>{notNow(p.open)}</Quiet> : got.bad ? <><ReadTrouble bad={got.bad} system={system} again={got.bad.outcome === "gone" ? undefined : got.again} />{got.bad.outcome === "gone" && <div className="ox-acts">{back}</div>}</> : <Grey rows={Math.max(3, Math.ceil(shown.length / 2))} />}</>;

  const now = w.answer?.now, lines = table.columns, wrong = fields.filter((f) => errs[f.key]), others = (faults ?? []).filter((f) => !fields.some((y) => y.key === f.column));
  const stops = write && notNow(write);
  return <form ref={box} className="ox-form" noValidate onSubmit={(x) => { x.preventDefault(); submit(); }}>
    {dlg.node}{leave}{open}
    {at && got.bad && w.phase !== "gone" && <ReadTrouble bad={got.bad} system={system} at={got.good?.at} again={got.again} />}
    {(wrong.length > 0 || others.length > 0) && !busy && <div className="err ox-sum" role="alert"><p>{w.phase === "fields" && w.answer ? outcomeText(w.answer, system, true) : outcomeText({ outcome: "check" }, system, true)}</p>
      <ul>{wrong.map((f) => <li key={f.key}><button type="button" className="link" onClick={() => show(f.key)}>{f.label}</button> {errs[f.key]}</li>)}
        {others.map((f) => <li key={f.column}>{tx(table.columns.find((c) => c.key === f.column)?.label) || f.column}: {faultText(f, system)}</li>)}</ul></div>}
    {w.phase === "changed" && now ? <>
      <p className="warn" role="alert">{outcomeText(w.answer!, system, true)}</p>
      <Changed key={now.seen ?? w.request} columns={lines} opened={base?.cells ?? {}} now={now.cells} sent={w.sent?.values ?? {}} onSave={(v) => { const op = w.op!; send(table.ops.find((o) => o.op === op)!, v, { ref: now.ref, seen: now.seen }); }} onTake={() => { take(now); run.dismiss(); }} onWrite={() => run.dismiss()} />
    </> : <>
      <FormRenderer fields={fields} data={{ ...data, ...fixed }} errors={errs} readOnly={locked || !write || !!stops || (w.phase === "changed" && !now)} onChange={(d) => { setErrs((e) => Object.fromEntries(Object.entries(e).filter(([k]) => d[k] === data[k]))); setData(d); if (w.phase === "done") run.dismiss(); }} />
      {w.phase === "unknown" && <Unknown run={run} system={system}>{looked && fresh && !got.loading ? <Beside columns={lines} opened={base?.cells ?? {}} now={fresh.cells} sent={w.sent?.values ?? {}} /> : w.looked && !at ? <p><button type="button" className="link" onClick={p.back}>{t("Open the list")}</button></p> : null}</Unknown>}
      {w.phase === "changed" && <p className="warn" role="alert">{outcomeText(w.answer!, system, true)}</p>}
      {w.phase === "twice" && <div className="warn ox-open" role="alert"><p>{outcomeText(w.answer!, system, true)}</p><div className="ox-acts"><button type="button" className="btn" onClick={() => void run.send(w.op!, { ...w.sent, another: true }, p.as, p.still)}>{t("Send another one")}</button><button type="button" className="btn-o" onClick={() => run.dismiss()}>{t("Leave it")}</button></div></div>}
      {!(w.phase === "fields" && faults?.length) && said}
      {["gone", "changed"].includes(w.phase) ? <div className="ox-acts">{back}</div> : (write || (at && p.remove)) && <div className="ox-acts">
        {write && <button className="btn" disabled={locked || !!stops || w.phase === "twice"}>{busy ? t("Saving…") : p.label || tx(write.name) || t("Save")}</button>}
        {at && base && p.remove && <button type="button" className="btn-o danger" disabled={locked || p.remove.state !== "ready"} onClick={() => void remove()}>{tx(p.remove.name) || t("Remove")}</button>}
        {(stops || (at && p.remove && notNow(p.remove))) && <span className="small muted">{stops || notNow(p.remove!)}</span>}
      </div>}
    </>}
  </form>;
}

/** Of a new record every question is asked, in the order the block has its columns. */
function inOrder(shown: string[], add?: Op): string[] {
  const asks = (add?.inputs ?? []).map((i) => i.column);
  return [...shown.filter((k) => asks.includes(k)), ...asks.filter((k) => !shown.includes(k))];
}
