"use client";
// What can be done with the rows, each in sentences: who, what they may fill
// in, what is always set, and when it is possible at all.
import { useState } from "react";
import DateInput from "@lowcode/ui/DateInput";
import Dropdown from "@lowcode/ui/Dropdown";
import { RuleList, type Rule } from "@lowcode/ui/RuleList";
import { t } from "@/lib/i18n";
import { asks, fromRules, isButton, isWrite, newOp, opName, ruleFields, shortKey, toRules, type LinkedInput, type LinkedOp, type LinkedSet, type Told } from "@/lib/linked";
import { part, tx, withPart } from "@lowcode/core/text";
import { Names } from "@/app/admin/sources/parts";
import { ColumnPick, columnOptions, ColumnsPick, RolePick, rolesText, useHeld, type TableProps } from "./parts";
import RestForm from "./RestForm";

/** What an action does, said plainly. */
export const DOES: Record<LinkedOp["does"], string> = { list: "Shows a list", open: "Opens one record", add: "Adds a record", change: "Changes a record", remove: "Removes a record" };
const SETS: { value: string; label: string }[] = [
  { value: "", label: "A value" }, { value: "person.id", label: "The person" }, { value: "person.name", label: "The person's name" }, { value: "org.code", label: "Unit of the person" }, { value: "today", label: "Today" }, { value: "now", label: "This moment" }, { value: "empty", label: "Left empty" },
];
export const setText = (s: LinkedSet) => (s.from ? t(SETS.find((x) => x.value === s.from)?.label ?? s.from) : s.value ?? "");

export default function Actions(p: TableProps & { told?: Told }) {
  const { c, table, set, off, rest, told } = p, [at, setAt] = useState<string>(), has = (d: LinkedOp["does"]) => table.ops.some((o) => o.does === d);
  const put = (key: string, o: LinkedOp) => set((x) => ({ ...x, ops: x.ops.map((y) => (y.key === key ? o : y)) }));
  const add = (kind: string) => {
    if (kind !== "act") { const o = newOp(table, kind as LinkedOp["does"], [], rest, table.ops.find((x) => x.does === "list")?.columns); set((x) => ({ ...x, ops: [...x.ops, o] })); return setAt(o.key); }
    // like "Close": it asks for nothing and sets one column
    const col = table.columns.find((x) => x.type === "choice" && x.options?.[0]?.value && !x.found.filled && !table.id?.includes(x.key));
    const o: LinkedOp = { ...newOp(table, "change", [], rest), key: shortKey("action", "action", table.ops.map((x) => x.key)), name: { th: "ดำเนินการ", en: "New action" }, inputs: undefined, set: col ? [{ column: col.key, value: col.options![0].value }] : undefined };
    set((x) => ({ ...x, ops: [...x.ops, o] })); setAt(o.key);
  };
  const kinds = [...(["list", "open", "add", "change", "remove"] as const).filter((d) => !has(d)).map((d) => ({ value: d as string, label: t(DOES[d]) })), { value: "act", label: t("Sets a value at the press of a button") }];
  return <section className="card"><h3>{t("Actions")}</h3>
    <div className="ox-ops">{table.ops.map((o) => { const told1 = told?.ops.find((x) => x.op === opName(table, o)); return <details key={o.key} open={at === o.key || undefined}>
      <summary><b>{tx(o.name) || o.key}</b><span className="small muted">{t(DOES[o.does])}</span><span className="small muted">{o.roles.length ? rolesText(c, o.roles) : t("Nobody")}</span>{told1 && <span className="small">{t(told1.state === "approved" ? "Approved" : "Waits for a second person")}</span>}</summary>
      <div><One {...p} o={o} put={(x) => put(o.key, x)} drop={() => set((x) => ({ ...x, ops: x.ops.filter((y) => y.key !== o.key) }))} /></div></details>; })}</div>
    {!off && <div className="ox-line ox-after"><Dropdown placeholder="New action" a={{ "aria-label": t("New action") }} options={kinds} value="" onChange={(v: string) => { if (v) add(v); }} /></div>}
  </section>;
}

function One({ c, table, off, rest, o, put, drop }: TableProps & { o: LinkedOp; put: (o: LinkedOp) => void; drop: () => void }) {
  const set = (p: Partial<LinkedOp>) => put({ ...o, ...p }), cols = table.columns, reads = !isWrite(o), can = asks(table, o);
  const free = cols.filter((x) => !x.found.filled && !(o.does === "change" && table.id?.includes(x.key))), pick = (keys: string[]) => cols.filter((x) => keys.includes(x.key));
  return <>
    <dl className="ox-says">
      <dt>{t("Name")}</dt><dd><Names label={t("Name")} disabled={off} value={o.name} set={(name) => set({ name })} /></dd>
      <dt>{t("Who")}</dt><dd><RolePick c={c} off={off} label={t("Who")} value={o.roles} onChange={(roles) => set({ roles })} /></dd>
      {reads && <><dt>{t("Shows")}</dt><dd><ColumnsPick off={off} label={t("Shows")} cols={cols} value={o.columns} onChange={(columns) => set({ columns: cols.map((x) => x.key).filter((k) => columns.includes(k)) })} /></dd></>}
      {o.does === "list" && <>
        <dt>{t("Search looks in")}</dt><dd><ColumnsPick off={off} label={t("Search looks in")} cols={pick(can.find)} value={o.find} onChange={(find) => set({ find })} /></dd>
        <dt>{t("Can be filtered by")}</dt><dd><ColumnsPick off={off} label={t("Can be filtered by")} cols={pick(can.filter)} value={o.filter} onChange={(filter) => set({ filter })} /></dd>
        <dt>{t("Can be sorted by")}</dt><dd><ColumnsPick off={off} label={t("Can be sorted by")} cols={pick(can.sort)} value={o.sort} onChange={(sort) => set({ sort })} /></dd>
        <dt>{t("Order at first")}</dt><dd><div className="ox-line"><ColumnPick off={off} none="None" label={t("Order at first")} cols={pick(can.sort)} value={o.first?.column} onChange={(column) => set({ first: column ? { column, desc: o.first?.desc } : undefined })} />
          {o.first && <div className="fb-seg" role="group" aria-label={t("Order")}>{[false, true].map((d) => <button key={String(d)} type="button" disabled={off} aria-pressed={!!o.first?.desc === d} className={!!o.first?.desc === d ? "on" : ""} onClick={() => set({ first: { column: o.first!.column, desc: d || undefined } })}>{t(d ? "Largest first" : "Smallest first")}</button>)}</div>}</div></dd></>}
      {(o.does === "add" || o.does === "change") && <>
        <dt>{t("May fill in")}</dt><dd><Inputs {...{ table, off }} free={free.filter((x) => !o.set?.some((y) => y.column === x.key))} value={o.inputs ?? []} onChange={(inputs) => set({ inputs: inputs.length ? inputs : undefined })} /></dd>
        <dt>{t("Always set")}</dt><dd><Sets {...{ table, off }} free={free.filter((x) => !o.inputs?.some((y) => y.column === x.key))} value={o.set ?? []} onChange={(x) => set({ set: x.length ? x : undefined })} /></dd></>}
      <dt>{t("Only when")}</dt><dd><fieldset disabled={off} className="ox-bare"><RuleList rules={toRules(o.where)} fields={ruleFields(cols, tx, false)} onChange={(x?: Rule[]) => set({ where: x?.length ? fromRules(x, cols) : undefined })} /></fieldset></dd>
      {rest && o.rest && <><dt>{t("How it is called")}</dt><dd><RestForm table={table} o={o} off={off} set={(r) => set({ rest: r })} /></dd></>}
    </dl>
    {o.does === "change" && isButton(o) && !o.set?.length && <p className="warn">{t("This action does nothing yet: say what it sets.")}</p>}
    {!off && <button type="button" className="link danger" onClick={drop}>{t("Remove this action")}</button>}
  </>;
}

type Lines<T> = { table: TableProps["table"]; off: boolean; /** the columns that can still be taken */ free: TableProps["table"]["columns"]; value: T[]; onChange: (v: T[]) => void };
const edge = (k: "min" | "max", v: string): Partial<LinkedInput> => (k === "min" ? { min: v || undefined } : { max: v || undefined });
function Inputs({ table, off, free, value, onChange }: Lines<LinkedInput>) {
  const put = (i: number, p: Partial<LinkedInput>) => onChange(value.map((x, j) => (j === i ? { ...x, ...p } : x))), left = free.filter((x) => !value.some((y) => y.column === x.key));
  return <>
    {value.map((x, i) => { const c = table.columns.find((y) => y.key === x.column), name = tx(c?.label) || x.column, num = c?.type === "number" || c?.type === "money"; return <details key={x.column} className="ox-in"><summary><span>{name}</span>{x.needed && <span className="small muted">{t("must be filled in")}</span>}</summary><div>
      <label className="chk"><input type="checkbox" disabled={off || c?.found.needed} checked={!!x.needed} onChange={(y) => put(i, { needed: y.target.checked || undefined })} /> {t("Must be filled in")}</label>
      {(["th", "en"] as const).map((l) => <input key={l} disabled={off} lang={l} aria-label={`${t("Hint")} (${l === "th" ? "ไทย" : "English"}): ${name}`} placeholder={`${t("Hint")} (${l === "th" ? "ไทย" : "English"})`} value={part(x.help, l)} onChange={(y) => put(i, { help: withPart(x.help, l, y.target.value) })} />)}
      {num && <div className="ox-line">{(["min", "max"] as const).map((k) => <input key={k} inputMode="decimal" disabled={off} aria-label={`${t(k === "min" ? "At least" : "At most")}: ${name}`} placeholder={t(k === "min" ? "At least" : "At most")} value={x[k] ?? ""} onChange={(y) => put(i, edge(k, y.target.value.replace(/[^\d.-]/g, "")))} />)}</div>}
      {c?.type === "date" && <div className="ox-line">{(["min", "max"] as const).map((k) => <DateInput key={k} disabled={off} label={`${t(k === "min" ? "Not before" : "Not after")}: ${name}`} value={x[k]} onChange={(v) => put(i, edge(k, v))} />)}</div>}
      {!off && <button type="button" className="link danger small" onClick={() => onChange(value.filter((_, j) => j !== i))}>{t("Not asked")}</button>}</div></details>; })}
    {!off && left.length > 0 && <Dropdown placeholder="Another column" a={{ "aria-label": `${t("May fill in")}: ${t("Another column")}` }} options={columnOptions(left)} value="" onChange={(k: string) => { if (k) onChange([...value, { column: k, help: "", ...(table.columns.find((y) => y.key === k)?.found.needed ? { needed: true } : {}) }]); }} />}
    {!value.length && off && <span className="muted">{t("None")}</span>}
  </>;
}

function Sets({ table, off, free, value, onChange }: Lines<LinkedSet>) {
  const [sets, change, open] = useHeld(value, (xs) => xs.every((x) => x.column && (x.from || (x.value ?? "") !== "")), onChange), left = free.filter((x) => !sets.some((y) => y.column === x.key));
  const put = (i: number, p: LinkedSet) => change(sets.map((x, j) => (j === i ? p : x)));
  return <>
    {sets.map((x, i) => { const c = table.columns.find((y) => y.key === x.column), name = tx(c?.label) || x.column, opts = c?.type === "yesno" ? [{ value: "true", label: t("Yes") }, { value: "false", label: t("No") }] : c?.type === "choice" ? (c.options ?? []).map((o) => ({ value: o.value, label: tx(o.label) || o.value })) : undefined;
      return <div key={x.column} className="ox-line"><span className="ox-name">{name}</span>
        <Dropdown required disabled={off} a={{ "aria-label": `${t("Always set")}: ${name}` }} options={SETS.filter((y) => y.value === x.from || (y.value === "today" ? c?.type === "date" || c?.type === "time" : y.value !== "now" || c?.type === "time")).map((y) => ({ value: y.value || "value", label: t(y.label) }))} value={x.from || "value"} onChange={(v: string) => put(i, v === "value" ? { column: x.column, value: "" } : { column: x.column, from: v })} />
        {!x.from && (opts ? <Dropdown required allowCustom={c?.type === "choice"} disabled={off} placeholder="Value" a={{ "aria-label": `${t("Value")}: ${name}` }} options={opts} value={x.value ?? ""} onChange={(v: string) => put(i, { column: x.column, value: v })} />
          : c?.type === "date" ? <DateInput disabled={off} label={`${t("Value")}: ${name}`} value={x.value} onChange={(v) => put(i, { column: x.column, value: v })} />
          : <input disabled={off} aria-label={`${t("Value")}: ${name}`} placeholder={t("Value")} value={x.value ?? ""} onChange={(y) => put(i, { column: x.column, value: y.target.value })} />)}
        {!off && <button type="button" className="fb-x" aria-label={`${t("Remove")}: ${name}`} onClick={() => change(sets.filter((_, j) => j !== i))}>×</button>}</div>; })}
    {open && <span className="small" role="status">{t("Not stored yet")}</span>}
    {!off && left.length > 0 && <Dropdown placeholder="Another column" a={{ "aria-label": `${t("Always set")}: ${t("Another column")}` }} options={columnOptions(left)} value="" onChange={(k: string) => { if (k) change([...sets, { column: k, value: "" }]); }} />}
    {!sets.length && off && <span className="muted">{t("None")}</span>}
  </>;
}
