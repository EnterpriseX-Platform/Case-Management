"use client";
// Entries from a spreadsheet: get the template, choose the file, see what it
// would do, then take it over. Rows that are refused come back as a file.
import { useState } from "react";
import { api } from "@/lib/api";
import { currentLang, t } from "@/lib/i18n";
import { listError } from "@lowcode/core/listerrors";
import type { ListDef, ListImport } from "@/lib/listedit";
import DropZone from "@lowcode/ui/DropZone";
import { Err } from "./ui";

export default function ListImportBox({ l, close, done, template }: { l: ListDef; close: () => void; done: (l: ListDef) => void; template: (format: "xlsx" | "csv") => void }) {
  const at = `/api/lists/${encodeURIComponent(l.key)}`;
  const [file, setFile] = useState<File>(), [r, setR] = useState<ListImport>(), [order, setOrder] = useState(false), [busy, setBusy] = useState(false), [e, setE] = useState<string>();
  const send = (f: File, dry: boolean) => {
    setBusy(true); setE(undefined);
    api.upload<ListImport>(`${at}/import?${new URLSearchParams({ name: f.name, ...(dry ? { dry: "1" } : {}), ...(order ? { order: "1" } : {}) })}`, f)
      .then((x) => { setR(x); if (x.list) done({ ...l, ...x.list }); }).catch((x) => { setE(listError(x.message)); setR(undefined); }).finally(() => setBusy(false));
  };
  const n = r ? r.created + r.updated : 0;
  const num = (label: string, x: number, bad?: boolean) => <div className={bad && x ? "lm-n bad" : "lm-n"}><b>{x.toLocaleString()}</b><span>{t(label)}</span></div>;
  return <section className="card lm-imp" aria-label={t("Import from a file")}>
    <div className="lm-imp-h"><h3>{t("Import from a file")}</h3><button className="link" onClick={close}>{t("Close")}</button></div>
    <Err e={e} />
    {(!r || r.dry) && <>
      <p>{t("Fill in the template, then choose the file. A row whose code is already in the list changes that entry; any other row adds one. Entries that are not in the file stay as they are.")}</p>
      <div className="pk-add"><button className="link" onClick={() => template("xlsx")}>{t("Get the template (Excel)")}</button><button className="link" onClick={() => template("csv")}>{t("Get the template (CSV)")}</button></div>
      <DropZone accept=".xlsx,.csv" onFiles={(fs) => { setFile(fs[0]); send(fs[0], true); }} /></>}
    {r && <div className="lm-res" role="status">
      <h4>{t(r.dry ? "What the file would do" : "Done")}</h4>
      <div className="lm-ns">{num("new", r.created)}{num("updated", r.updated)}{num("same as now", r.same)}{num("not accepted", r.refused.length, true)}</div>
      {!!r.unknown?.length && <p className="small">{t("These columns are not in the list and are left out")}: {r.unknown.join(", ")}</p>}
      {r.refused.length > 0 && <>
        <div className="tbl-fit"><table className="tbl"><thead><tr><th scope="col">{t("Row in the file")}</th><th scope="col">{t("Code")}</th><th scope="col">{t("Why it is not accepted")}</th></tr></thead>
          <tbody>{r.refused.slice(0, 20).map((p) => <tr key={p.row}><td>{p.row}</td><td className="mono">{p.code}</td><td>{currentLang() === "th" ? p.why.Th : p.why.En}</td></tr>)}</tbody></table></div>
        {r.refused.length > 20 && <p className="small muted">{t("The first 20 are shown. The file has all of them.")}</p>}
        {file && r.dry && <button className="link" onClick={() => api.download(`${at}/refused?name=${encodeURIComponent(file.name)}`, file).catch((x) => setE(listError(x.message)))}>{t("Get these rows as a file to correct")}</button>}</>}
      {r.dry && <>
        <label className="lm-ord"><input type="checkbox" checked={order} onChange={(x) => setOrder(x.target.checked)} /> {t("Also put the entries in the order of the file")}</label>
        <div className="bar"><button className="btn" disabled={busy || (!n && !order)} onClick={() => file && send(file, false)}>{t(r.refused.length ? "Import the accepted rows" : "Import")}</button></div></>}
      {!r.dry && <div className="bar"><button className="btn-o" onClick={() => { setR(undefined); setFile(undefined); }}>{t("Import another file")}</button></div>}
    </div>}
  </section>;
}
