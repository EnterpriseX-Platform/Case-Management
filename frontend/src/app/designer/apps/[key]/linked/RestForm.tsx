"use client";
// How an action calls an API: its path, what goes along, and where the answer
// holds what is wanted.
import { useEffect, useState } from "react";
import Dropdown from "@lowcode/ui/Dropdown";
import { Toggle } from "@lowcode/ui/Toggle";
import { Field } from "@/components/ui";
import { t } from "@/lib/i18n";
import { isWrite, type Linked, type LinkedOp, type RestCall, type RestParam } from "@/lib/linked";
import { ColumnPick, useHeld, Way } from "./parts";

export const METHODS: Record<LinkedOp["does"], RestCall["method"][]> = { list: ["GET"], open: ["GET"], add: ["POST", "PUT"], change: ["PATCH", "PUT", "POST"], remove: ["DELETE", "POST"] };
const TAKES: { value: RestParam["take"]; label: string }[] = [
  { value: "page", label: "Number of the page" }, { value: "size", label: "Rows on a page" }, { value: "offset", label: "Rows left out before" }, { value: "q", label: "What is searched" }, { value: "sort", label: "Column of the order" }, { value: "direction", label: "Up or down" },
  { value: "is", label: "Filter: is" }, { value: "from", label: "Filter: from" }, { value: "to", label: "Filter: up to" }, { value: "fixed", label: "Always the same" },
];
const COLUMN = new Set(["is", "from", "to"]);

export default function RestForm({ table, o, off, set }: { table: Linked; o: LinkedOp; off: boolean; set: (r: RestCall) => void }) {
  const r = o.rest!, put = (p: Partial<RestCall>) => set({ ...r, ...p }), list = o.does === "list", write = isWrite(o);
  const [params, setParams, open] = useHeld(r.params ?? [], (xs) => xs.every((x) => x.name), (xs) => put({ params: xs.length ? xs : undefined }));
  const [yes, setYes] = useHeld(r.yes, (x) => !x || x.is.length > 0, (x) => put({ yes: x }));
  const par = (i: number, p: Partial<RestParam>) => setParams(params.map((x, j) => (j === i ? { ...x, ...p } : x))), takes = list ? TAKES : TAKES.filter((x) => x.value === "fixed");
  return <div className="ox-rest">
    <PathLine o={o} off={off} set={set} />
    {params.map((x, i) => <div key={i} className="ox-line"><input className="mono" spellCheck={false} disabled={off} aria-label={t("Parameter")} placeholder={t("Parameter")} value={x.name} onChange={(y) => par(i, { name: y.target.value.trim() })} />
      <Dropdown required disabled={off} a={{ "aria-label": `${t("Takes")}: ${x.name}` }} options={takes.map((y) => ({ value: y.value, label: t(y.label) }))} value={x.take} onChange={(take: RestParam["take"]) => setParams(params.map((y, j) => (j === i ? { name: y.name, take, ...(COLUMN.has(take) ? { column: y.column ?? table.columns[0]?.key } : {}), ...(take === "fixed" ? { value: y.value ?? "" } : {}) } : y)))} />
      {COLUMN.has(x.take) && <ColumnPick off={off} label={`${t("Column")}: ${x.name}`} cols={table.columns} value={x.column} onChange={(column) => { if (column) par(i, { column }); }} />}
      {x.take === "is" && <label className="chk"><input type="checkbox" disabled={off} checked={!!x.many} onChange={(y) => par(i, { many: y.target.checked || undefined })} /> {t("several, with commas")}</label>}
      {x.take === "fixed" && <input className="mono" spellCheck={false} disabled={off} aria-label={`${t("Value")}: ${x.name}`} placeholder={t("Value")} value={x.value ?? ""} onChange={(y) => par(i, { value: y.target.value })} />}
      {!off && <button type="button" className="fb-x" aria-label={`${t("Remove")}: ${x.name || t("Parameter")}`} onClick={() => setParams(params.filter((_, j) => j !== i))}>×</button>}</div>)}
    {!off && <button type="button" className="link small" onClick={() => setParams([...params, { name: "", take: list ? "is" : "fixed", ...(list ? { column: table.columns[0]?.key } : { value: "" }) }])}>+ {t("Parameter")}</button>}{open && <span className="small" role="status">{t("Not stored yet")}</span>}
    <details className="more"><summary>{t("The answer, and what goes along")}</summary><div className="more-b"><div className="row2">
      {list ? <>
        <Field label={t("Rows stand under")}><Way off={off} label={t("Rows stand under")} hint="data.items" value={r.rows} onChange={(rows) => put({ rows })} /></Field>
        <Field label={t("Number of all rows")}><Way off={off} label={t("Number of all rows")} hint="data.total" value={r.total} onChange={(total) => put({ total })} /></Field>
        <Field label={t("Pages")}><Dropdown required disabled={off} options={[{ value: "all", label: t("The answer holds everything") }, { value: "page", label: t("By the number of the page") }, { value: "offset", label: t("By the rows left out before") }]} value={r.paging || "all"} onChange={(v: string) => put({ paging: v === "all" ? undefined : v as RestCall["paging"] })} /></Field>
        {r.paging === "page" && <Field label={t("Number of the first page")}><Dropdown required disabled={off} options={["0", "1"].map((v) => ({ value: v, label: v }))} value={String(r.firstPage ?? 0)} onChange={(v: string) => put({ firstPage: Number(v) || undefined })} /></Field>}
      </> : o.does !== "remove" && <Field label={t("The record stands under")}><Way off={off} label={t("The record stands under")} hint="data" value={r.one} onChange={(one) => put({ one })} /></Field>}
      {(o.does === "add" || o.does === "change") && <Field label={t("Values go under")}><Way off={off} label={t("Values go under")} hint="data" value={r.into} onChange={(into) => put({ into })} /></Field>}
      {write && <Field label={t("Header with the name of the request")}><input className="mono" spellCheck={false} disabled={off} placeholder="Idempotency-Key" value={r.once ?? ""} onChange={(x) => put({ once: x.target.value.trim() || undefined })} /></Field>}
      {write && <Field label={t("Answers that mean yes")}><Way off={off} label={t("Answers that mean yes")} by="," hint="200, 201, 204" value={r.good?.map(String)} onChange={(v) => { const n = (v ?? []).map(Number).filter((x) => x >= 200 && x < 300); put({ good: n.length ? n : undefined }); }} /></Field>}
      {write && <Field label={t("A yes stands under")}><Way off={off} label={t("A yes stands under")} hint="status" value={yes?.at} onChange={(at) => setYes(at ? { at, is: yes?.is ?? [] } : undefined)} /></Field>}
      {write && yes && <Field label={t("and is one of")}><Way off={off} label={t("and is one of")} by="," hint="ok, done" value={yes.is} onChange={(is) => setYes({ at: yes.at, is: is ?? [] })} /></Field>}
      {write && <Field label={t("Wrong fields stand under")}><Way off={off} label={t("Wrong fields stand under")} hint="errors" value={r.why?.list} onChange={(l) => put({ why: l ? { ...r.why, list: l } : undefined })} /></Field>}
      {write && r.why && <Field label={t("with their name under")}><Way off={off} label={t("with their name under")} hint="field" value={r.why.name} onChange={(name) => put({ why: { list: r.why!.list, ...(name ? { name } : {}) } })} /></Field>}</div>
      {o.does === "change" && <Toggle label={t("The whole record is sent")} disabled={off} on={!!r.whole} set={(v) => put({ whole: v || undefined })} />}
      {(o.does === "open" || o.does === "change" || o.does === "remove") && <Toggle label={t(o.does === "open" ? "Answers with an ETag" : "Keeps to If-Match")} disabled={off} on={!!r.etag} set={(v) => put({ etag: v || undefined })} />}
    </div></details>
  </div>;
}

/** Method and path. */
export function PathLine({ o, off, set }: { o: LinkedOp; off: boolean; set: (r: RestCall) => void }) {
  const r = o.rest!, ms = METHODS[o.does], [path, setPath] = useState(r.path);
  useEffect(() => setPath(r.path), [r.path]);
  return <div className="ox-line">{ms.length > 1 ? <div className="fb-seg" role="group" aria-label={t("Method")}>{ms.map((m) => <button key={m} type="button" disabled={off} aria-pressed={r.method === m} className={r.method === m ? "on" : ""} onClick={() => set({ ...r, method: m })}>{m}</button>)}</div> : <span className="mono small">{r.method}</span>}
    <input className="mono" spellCheck={false} autoComplete="off" disabled={off} aria-label={t("Path")} value={path} onChange={(x) => setPath(x.target.value)} onBlur={() => { if (path.trim() !== r.path) set({ ...r, path: path.trim() }); }} /></div>;
}
