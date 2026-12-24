"use client";
// The columns of a linked table: what they are called here, who sees them and
// which say something about a person. Beside them stand real rows.
import { useMemo } from "react";
import Dropdown from "@lowcode/ui/Dropdown";
import { Err, Field } from "@/components/ui";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import { answered, shortKey, withId, withoutColumn, withSee, type Example, type Linked, type LinkedColumn, type LinkedType, type Shape } from "@/lib/linked";
import { part, tx, withPart } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";
import { ColumnPick, ColumnsPick, RolePick, Rows, type TableProps } from "./parts";

const TYPES: { value: LinkedType; label: string }[] = [
  { value: "text", label: "Text" }, { value: "number", label: "Number" }, { value: "money", label: "Money" }, { value: "date", label: "Date" }, { value: "time", label: "Date and time" }, { value: "yesno", label: "Yes or no" }, { value: "choice", label: "Choice" },
];
/** What a column can be read as: the other side says what it is, a text can be a choice and a number an amount. */
const fits = (c: LinkedColumn) => { const is = c.found.type.toLowerCase(), num = c.type === "number" || c.type === "money" || /^(number|numeric|int|bigint|smallint|real|double)/.test(is); return TYPES.filter((x) => x.value === c.type || (num ? ["number", "money"] : c.type === "text" || c.type === "choice" ? ["text", "choice", ...(is === "string" ? ["date", "time", "number", "money"] : [])] : []).includes(x.value)); };

/** The table as it stands there now, with a few rows. */
export function useShape(app: string, table: Pick<Linked, "object" | "ops">, source: string | undefined, rest: boolean, /** what people call the system */ name: string) {
  const list = table.ops.find((o) => o.does === "list")?.rest, path = list?.path ?? table.object, params = JSON.stringify((list?.params ?? []).filter((p) => p.take === "fixed").map((p) => ({ name: p.name, value: p.value ?? "" }))), at = JSON.stringify(list?.rows ?? null);
  return useLoad<Shape | undefined>(async () => {
    if (!source || !table.object) return undefined;
    if (!rest) return api.post<Shape>(`/api/apps/${app}/linked/shape`, { source, object: table.object }).then(answered(name));
    const way = JSON.parse(at) as string[] | null, x = await api.post<Example>(`/api/apps/${app}/linked/example`, { source, object: table.object, path, params: JSON.parse(params) as object[], ...(way ? { at: way } : {}) }).then(answered(name));
    return { columns: x.columns ?? [], rows: x.rows };
  }, [app, source, table.object, rest, path, params, at, name]);
}

export default function Columns({ c, table, set, off, rest, shape, error }: TableProps & { shape?: Shape; error?: string }) {
  const list = table.ops.find((o) => o.does === "list"), cols = table.columns, free = cols.filter((x) => !x.see?.length);
  const put = (key: string, p: Partial<LinkedColumn>) => set((x) => ({ ...x, columns: x.columns.map((y) => (y.key === key ? { ...y, ...p } : y)) }));
  const show = (key: string, on: boolean) => set((x) => ({ ...x, ops: x.ops.map((o) => (o.does !== "list" ? o : { ...o, columns: on ? x.columns.map((y) => y.key).filter((k) => k === key || o.columns?.includes(k)) : (o.columns ?? []).filter((k) => k !== key) })) }));
  const left = useMemo(() => (shape?.columns ?? []).filter((x) => !cols.some((y) => y.at.join(".") === x.at.join("."))), [shape, cols]);
  const add = (at: string) => {
    const n = left.find((x) => x.at.join(".") === at);
    if (n) set((x) => { const key = shortKey(n.key || n.at[n.at.length - 1], "column", x.columns.map((y) => y.key)); return { ...x, columns: [...x.columns, { ...n, key }], ops: x.ops.map((o) => (o.does === "list" || o.does === "open" ? { ...o, columns: [...(o.columns ?? []), key] } : o)) }; });
  };
  return <section className="card"><h3>{t("Columns")}</h3>
    <div className="row2"><Field label={t("Names a record")}><ColumnPick label={t("Names a record")} off={off} cols={free} value={table.title} onChange={(v) => set((x) => ({ ...x, title: v || undefined }))} /></Field>
      <Field label={t("Tells one record from all others")}><ColumnsPick label={t("Tells one record from all others")} off={off || !rest} cols={cols} value={table.id} onChange={(id) => set((x) => withId(x, id))} /></Field></div>
    <div className="cx-wrap"><table className="tbl cx"><thead><tr><th scope="col">{t("Heading")} (ไทย / English)</th><th scope="col">{t("Type")}</th><th scope="col">{t("In the list")}</th><th scope="col">{t("Seen by")}</th><th scope="col">{t("Personal")}</th><th /></tr></thead>
      <tbody>{cols.map((x) => { const name = tx(x.label) || x.key; return <tr key={x.key}>
        <td className="cx-main"><input aria-label={`${t("Heading")}: ${x.at.join(".")}`} disabled={off} value={part(x.label, "th")} onChange={(y) => put(x.key, { label: withPart(x.label, "th", y.target.value) })} /><input lang="en" placeholder="English" aria-label={`${t("English name")}: ${x.at.join(".")}`} disabled={off} value={part(x.label, "en")} onChange={(y) => put(x.key, { label: withPart(x.label, "en", y.target.value) })} /><span className="small muted mono">{x.at.join(".")}</span></td>
        <td data-l={t("Type")}><div className="ox-kind"><Dropdown required disabled={off} a={{ "aria-label": `${t("Type")}: ${name}` }} options={fits(x).map((y) => ({ value: y.value, label: t(y.label) }))} value={x.type} onChange={(type: LinkedType) => put(x.key, { type, options: type === "choice" ? x.options ?? [] : undefined })} />
          {(x.type === "number" || x.type === "money") && <input disabled={off} placeholder={t("Unit")} aria-label={`${t("Unit")}: ${name}`} value={x.unit ?? ""} onChange={(y) => put(x.key, { unit: y.target.value || undefined })} />}</div></td>
        <td data-l={t("In the list")}><input type="checkbox" className="ox-tick" disabled={off || !list} aria-label={`${t("In the list")}: ${name}`} checked={!!list?.columns?.includes(x.key)} onChange={(y) => show(x.key, y.target.checked)} /></td>
        <td data-l={t("Seen by")}><RolePick c={c} off={off} none="Everybody who sees the row" label={`${t("Seen by")}: ${name}`} value={x.see ?? []} onChange={(see) => set((y) => withSee(y, x.key, see.filter((r) => r !== "*")))} /></td>
        <td data-l={t("Personal")}><input type="checkbox" className="ox-tick" disabled={off} aria-label={`${t("Personal")}: ${name}`} checked={!!x.personal} onChange={(y) => put(x.key, { personal: y.target.checked || undefined })} /></td>
        <td className="nw">{!off && <button type="button" className="fb-x" aria-label={`${t("Remove")}: ${name}`} onClick={() => set((y) => withoutColumn(y, x.key))}>×</button>}</td></tr>; })}</tbody></table></div>
    {cols.filter((x) => x.type === "choice").map((x) => <Choices key={x.key} x={x} off={off} put={(p) => put(x.key, p)} />)}
    {!off && left.length > 0 && <div className="ox-line"><Dropdown placeholder="Add a column" a={{ "aria-label": t("Add a column") }} options={left.map((x) => ({ value: x.at.join("."), label: tx(x.label) || x.at.join("."), hint: x.at.join(".") }))} value="" onChange={add} /></div>}
    <Err e={error} />
    {!!shape?.rows && <details className="more"><summary>{t("Rows as they stand there now")}</summary><div className="more-b"><Rows columns={shape.columns} rows={shape.rows} shown={cols} /></div></details>}
  </section>;
}

/** The words for the values of a choice. */
function Choices({ x, off, put }: { x: LinkedColumn; off: boolean; put: (p: Partial<LinkedColumn>) => void }) {
  const all = x.options ?? [], set = (i: number, p: Partial<typeof all[number]>) => put({ options: all.map((o, j) => (j === i ? { ...o, ...p } : o)) });
  return <details className="more" open={!all.length || undefined}><summary>{t("Choices")}: {tx(x.label) || x.key}</summary><div className="more-b">
    {all.map((o, i) => <div key={i} className="ox-line"><input className="mono" disabled={off} aria-label={t("Value")} placeholder={t("Value")} value={o.value} onChange={(y) => set(i, { value: y.target.value })} />
      <input disabled={off} aria-label="ไทย" placeholder="ไทย" value={part(o.label, "th")} onChange={(y) => set(i, { label: withPart(o.label, "th", y.target.value) })} /><input disabled={off} lang="en" aria-label="English" placeholder="English" value={part(o.label, "en")} onChange={(y) => set(i, { label: withPart(o.label, "en", y.target.value) })} />
      {!off && <button type="button" className="fb-x" aria-label={`${t("Remove")}: ${tx(o.label) || o.value}`} onClick={() => put({ options: all.filter((_, j) => j !== i) })}>×</button>}</div>)}
    {!off && <button type="button" className="link" onClick={() => put({ options: [...all, { value: "", label: "" }] })}>+ {t("Choice")}</button>}</div></details>;
}
