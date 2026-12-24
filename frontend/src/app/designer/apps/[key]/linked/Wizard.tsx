"use client";
// Linking a table: the system and the table, its columns, who may do what,
// which rows, and at the end its pages.
import { useMemo, useState } from "react";
import Dropdown from "@lowcode/ui/Dropdown";
import { Err, Field } from "@/components/ui";
import { api, type Screen } from "@/lib/api";
import { t } from "@/lib/i18n";
import { asks, lastOf, newOp, shortKey, usualCall, type Example, type Linked, type LinkedOp, type Need, type RestCall, type Shape, type Told } from "@/lib/linked";
import { tx } from "@lowcode/core/text";
import { Names } from "@/app/admin/sources/parts";
import type { Shared } from "../page";
import { DOES } from "./Actions";
import Columns from "./Columns";
import { makePages } from "./makePages";
import { ColumnsPick, ObjectPick, RolePick } from "./parts";
import { METHODS } from "./RestForm";
import RowRules from "./RowRules";

type Does = LinkedOp["does"];
type Param = { name: string; value: string };
const STEPS = ["System and table", "Columns", "Who may do it", "Which rows", "Pages"];
const ORDER: Does[] = ["list", "open", "add", "change", "remove"];

export default function Wizard({ s, told, close, done }: { s: Shared; told: Told; close: () => void; /** the need it stands on, when that has to be told which system it is */ done: (table: Linked, need: Need, source: string, made: Screen[]) => void }) {
  const { c, d, edit } = s, app = d.key, systems = told.systems, [step, setStep] = useState(0), [source, setSource] = useState(systems.length === 1 ? systems[0].id : ""), system = systems.find((x) => x.id === source), rest = system?.kind === "rest";
  const [shape, setShape] = useState<Shape>(), [example, setExample] = useState<Example>(), [table, setTable] = useState<Linked>(), [who, setWho] = useState<Partial<Record<Does, string[]>>>({}), [path, setPath] = useState(""), [params, setParams] = useState<Param[]>([]), [e, setE] = useState<string>(), [busy, setBusy] = useState(false);
  // the same system under the name the app has for it already
  const need = useMemo<Need | undefined>(() => {
    if (!system) return undefined;
    const has = c.needs?.find((n) => n.kind === system.kind && told.needs.some((x) => x.key === n.key && x.source === system.id));
    return has ?? { key: shortKey(tx(system.name), "system", (c.needs ?? []).map((n) => n.key)), kind: system.kind, name: system.name };
  }, [system, c.needs, told.needs]);
  const calls = useMemo(() => new Map((table?.ops ?? []).map((o) => [o.does, o.rest])), [table]);

  const begin = (x: Shape, object: string, list?: Partial<RestCall>) => {
    const key = shortKey(lastOf(object), "table", (c.linked ?? []).map((y) => y.key)), word = lastOf(object).replace(/[_-]+/g, " "), cols = x.columns, name = word.charAt(0).toUpperCase() + word.slice(1);
    const base: Linked = { key, name, need: need!.key, object, columns: cols, id: x.id ?? undefined, title: x.title || cols.find((y) => y.type === "text" && !y.personal)?.key, rows: [], ops: [] };
    const may = (does: Does) => rest || !x.may || x.may.includes(does), ops: LinkedOp[] = [];
    // removing stands apart: it is there when somebody gets it
    for (const does of ORDER) if (may(does) && (does === "list" || base.id?.length) && !(rest && does !== "list")) ops.push(newOp({ ...base, ops }, does, [], !!rest));
    const first = ops[0]?.does === "list" ? { ...ops[0], ...(ops[0].rest ? { rest: { ...ops[0].rest, ...list } } : {}) } : undefined;
    setShape(x); setTable({ ...base, ops: first ? [first, ...ops.slice(1)] : ops }); setWho({}); setE(undefined);
  };
  const reset = () => { setShape(undefined); setTable(undefined); setExample(undefined); setE(undefined); };
  const choose = (object: string) => {
    setPath(object); reset(); if (!object) return;
    setBusy(true); api.post<Shape>(`/api/apps/${app}/linked/shape`, { source, object }).then((x) => begin(x, object)).catch((x) => setE(x.message)).finally(() => setBusy(false));
  };
  const call = (at?: string[]) => {
    const sent = params.filter((x) => x.name.trim()).map((x) => ({ name: x.name.trim(), value: x.value }));
    setBusy(true); setE(undefined);
    api.post<Example>(`/api/apps/${app}/linked/example`, { source, object: path.trim(), path: path.trim(), params: sent, ...(at ? { at } : {}) }).then((x) => {
      setExample(x);
      const way = at ?? longest(x);
      if (x.columns?.length) begin({ columns: x.columns, rows: x.rows }, path.trim(), { ...(way.length ? { rows: way } : {}), ...(sent.length ? { params: sent.map((y) => ({ name: y.name, take: "fixed" as const, value: y.value })) } : {}) });
    }).catch((x) => { setExample(undefined); setE(x.message); }).finally(() => setBusy(false));
  };
  const change = (f: (x: Linked) => Linked) => setTable((x) => x && f(x));
  /** The ways to the other actions of an API: one that has none is not offered. */
  const setCall = (does: Does, r?: RestCall) => change((x) => {
    const old = x.ops.find((o) => o.does === does);
    if (!r) return { ...x, ops: x.ops.filter((o) => o.does !== does) };
    return { ...x, ops: old ? x.ops.map((o) => (o === old ? { ...o, rest: r } : o)) : [...x.ops, { ...newOp(x, does, [], true), rest: r }].sort((a, b) => ORDER.indexOf(a.does) - ORDER.indexOf(b.does)) };
  });
  const setId = (id: string[]) => change((x) => { const n = { ...x, id }; return { ...n, ops: n.ops.map((o) => (o.rest && o.does !== "list" && o.does !== "add" ? { ...o, rest: { ...o.rest, path: usualCall(o.does, x.object, id).path }, ...(o.inputs ? { inputs: o.inputs.filter((i) => !id.includes(i.column)) } : {}) } : o)) }; });

  /** As it goes into the app: only the actions somebody may do, with the columns that were left. */
  const finished = (): Linked => {
    const x = table!, ops = x.ops.filter((o) => who[o.does]?.length && (!o.rest || o.rest.path)).map((o) => ({ ...o, roles: who[o.does]! }));
    return { ...x, ops: ops.map((o) => { if (o.does !== "list") return o; const can = asks(x, o); return { ...o, find: o.find?.filter((k) => can.find.includes(k)), filter: o.filter?.filter((k) => can.filter.includes(k)), sort: o.sort?.filter((k) => can.sort.includes(k)) }; }) };
  };
  const finish = async (pages: boolean) => {
    const x = finished();
    setBusy(true); setE(undefined);
    try {
      const made = pages ? await makePages(app, x) : undefined;
      edit((y) => { const n = { ...y, needs: y.needs?.some((z) => z.key === need!.key) ? y.needs : [...(y.needs ?? []), need!], linked: [...(y.linked ?? []), x] }; return made ? made.into(n) : n; });
      done(x, need!, source, made?.made ?? []);
    } catch (y) { setE((y as Error).message); setBusy(false); }
  };

  const p = table && { app, c, table, set: change, off: false, rest: !!rest }, ready = [!!table?.columns.length, !!table?.columns.length && !!table.ops.find((o) => o.does === "list")?.columns?.length, !!who.list?.length || !!who.add?.length, !!table?.rows.length, true][step];
  return <>
    <div className="ds-h"><button type="button" className="link" onClick={close}>← {t("Outside data")}</button></div>
    <h2>{t("Link a table")}</h2>
    <p className="small muted" aria-live="polite">{`${t("Step")} ${step + 1}/${STEPS.length}: ${t(STEPS[step])}`}</p>
    <Err e={e} />
    {step === 0 && <section className="card"><h3>{t("System and table")}</h3>
      {systems.length > 1 && <Field label={t("System")}><Dropdown required placeholder="Choose" options={systems.map((x) => ({ value: x.id, label: tx(x.name) }))} value={source} onChange={(v: string) => { setSource(v); setPath(""); setParams([]); reset(); }} /></Field>}
      {systems.length === 1 && <p><b>{tx(systems[0].name)}</b></p>}
      {system && !rest && <Field label={t("Table")}><ObjectPick key={source} app={app} source={source} value={path} onChange={choose} /></Field>}
      {system && rest && <>
        <Field label={t("Path of the list")}><input className="mono" spellCheck={false} autoComplete="off" value={path} placeholder={system.objects[0]?.replace(/\/\*$/, "") || "/"} onChange={(x) => { setPath(x.target.value); reset(); }} /></Field>
        {params.map((x, i) => <div key={i} className="ox-line"><input className="mono" aria-label={t("Parameter")} placeholder={t("Parameter")} value={x.name} onChange={(y) => setParams(params.map((z, j) => (j === i ? { ...z, name: y.target.value } : z)))} /><input className="mono" aria-label={`${t("Value")}: ${x.name}`} placeholder={t("Value")} value={x.value} onChange={(y) => setParams(params.map((z, j) => (j === i ? { ...z, value: y.target.value } : z)))} />
          <button type="button" className="fb-x" aria-label={`${t("Remove")}: ${x.name || t("Parameter")}`} onClick={() => setParams(params.filter((_, j) => j !== i))}>×</button></div>)}
        <div className="ox-acts"><button type="button" className="btn-o" disabled={busy || !path.trim().startsWith("/")} onClick={() => call()}>{t("Call it")}</button><button type="button" className="link small" onClick={() => setParams([...params, { name: "", value: "" }])}>+ {t("Parameter")}</button></div>
        {example && <p className="small" role="status">{`HTTP ${example.status}, ${example.ms.toLocaleString()} ms`}</p>}
        {!!example?.lists?.length && <div className="ox-acts" role="group" aria-label={t("Lists in the answer")}>{example.lists.map((l) => { const way = l.at ?? [], on = JSON.stringify(table?.ops[0]?.rest?.rows ?? []) === JSON.stringify(way); return <button key={way.join(".")} type="button" aria-pressed={on} className={"ox-pick" + (on ? " on" : "")} disabled={busy} onClick={() => call(way)}>{way.join(".") || t("The answer itself")} ({l.count.toLocaleString()} {t("rows")})</button>; })}</div>}
        {table && <><Field label={t("Tells one record from all others")}><ColumnsPick label={t("Tells one record from all others")} cols={table.columns} value={table.id} onChange={setId} /></Field>
          {ORDER.slice(1).map((does) => <CallLine key={does} does={does} r={calls.get(does)} usual={usualCall(does, table.object, table.id ?? [])} off={does !== "add" && !table.id?.length} set={(r) => setCall(does, r)} />)}</>}
      </>}
      {busy && <p className="small muted" role="status">{t("Reading…")}</p>}
      {table && <Names label={t("Name")} value={table.name} set={(name) => change((x) => ({ ...x, name }))} />}
    </section>}
    {step === 1 && p && <Columns {...p} shape={shape} />}
    {step === 2 && table && <section className="card"><h3>{t("Who may do it")}</h3>
      <dl className="ox-says">{ORDER.filter((x) => table.ops.some((o) => o.does === x)).map((does) => <Who key={does} does={does} c={c} value={who[does] ?? []} set={(v) => setWho((x) => ({ ...x, [does]: v }))} apart={does === "remove"} along={shape?.along ?? undefined} />)}</dl></section>}
    {step === 3 && p && <RowRules {...p} />}
    {step === 4 && table && <section className="card"><h3>{t("Pages")}</h3><p>{tx(table.name)}{table.ops.some((o) => o.does !== "list" && who[o.does]?.length) && `, ${tx(table.name)}: ${t("one record")}`}</p>
      <div className="ox-acts"><button type="button" className="btn" disabled={busy} onClick={() => void finish(true)}>{t("Make the pages")}</button><button type="button" className="btn-o" disabled={busy} onClick={() => void finish(false)}>{t("Only link the table")}</button></div></section>}
    <div className="bar">{step > 0 && <button type="button" className="btn-o" disabled={busy} onClick={() => setStep(step - 1)}>{t("Back")}</button>}{step < STEPS.length - 1 && <button type="button" className="btn" disabled={!ready || busy} onClick={() => setStep(step + 1)}>{t("Next")}</button>}</div>
  </>;
}
/** The list the server took when nothing was chosen. */
const longest = (x: Example) => [...(x.lists ?? [])].sort((a, b) => b.count - a.count)[0]?.at ?? [];

function CallLine({ does, r, usual, off, set }: { does: Does; r?: RestCall; usual: RestCall; off: boolean; set: (r?: RestCall) => void }) {
  const ms = METHODS[does], label = t(DOES[does]);
  return <div className="ox-line"><label className="chk ox-name"><input type="checkbox" disabled={off} checked={!!r} onChange={(x) => set(x.target.checked ? usual : undefined)} /> {label}</label>
    {r && <>{ms.length > 1 && <div className="fb-seg" role="group" aria-label={`${t("Method")}: ${label}`}>{ms.map((m) => <button key={m} type="button" aria-pressed={r.method === m} className={r.method === m ? "on" : ""} onClick={() => set({ ...r, method: m })}>{m}</button>)}</div>}<input className="mono" spellCheck={false} aria-label={`${t("Path")}: ${label}`} value={r.path} onChange={(x) => set({ ...r, path: x.target.value.trim() })} /></>}</div>;
}
function Who({ does, c, value, set, apart, along }: { does: Does; c: Shared["c"]; value: string[]; set: (v: string[]) => void; apart: boolean; along?: string[] }) {
  return <><dt className={apart ? "ox-apart" : undefined}>{t(DOES[does])}</dt><dd className={apart ? "ox-apart" : undefined}><RolePick c={c} label={t(DOES[does])} value={value} onChange={set} />{apart && !!along?.length && <span className="small">{t("When a record is removed, these go along")}: <span className="mono">{along.join(", ")}</span></span>}</dd></>;
}
