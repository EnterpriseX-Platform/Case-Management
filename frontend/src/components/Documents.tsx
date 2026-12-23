"use client";
// The documents of all cases one may see: folders, a search, a download of
// many as one ZIP, and the cases that lack a document.
import { useEffect, useState } from "react";
import Link from "@/components/TLink";
import Dropdown from "@lowcode/ui/Dropdown";
import { fileSize, openFile } from "@lowcode/forms/Files";
import Icon from "@lowcode/ui/Icon";
import Nothing from "@/components/Nothing";
import { Err, Status } from "@/components/ui";
import { api } from "@/lib/api";
import { DocFile, DocList, DocType, DocView, folderFields, FOLDERS, Missing, USUAL, withFolder } from "@/lib/documents";
import { date } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";

/** The settings of the folders, for a page and for the builder of a page. */
export function FolderChoice({ types, view, set, wide }: { types: DocType[]; view: DocView; set: (v: DocView) => void; wide?: boolean }) {
  const by = view.by ?? [], fields = folderFields(types, view.types, t);
  return <div className={wide ? "dc-set" : ""}>
    <div className="fb-prop"><span>{t("About these case types")}</span><Dropdown multiple placeholder="All case types" options={types.map((x) => ({ value: x.key, label: x.name }))} value={view.types ?? []} onChange={(v: string[]) => set({ ...view, types: v.length ? v : undefined })} /></div>
    {Array.from({ length: Math.min(FOLDERS, by.length + 1) }, (_, i) => <div key={i} className="fb-prop"><span>{t(i ? "Inside it, folders by" : "Folders by")}</span>
      <Dropdown placeholder="No folders" options={fields.filter((f) => f.value === by[i] || !by.includes(f.value))} value={by[i] ?? ""} onChange={(v) => set({ ...view, by: withFolder(by, i, v) })} /></div>)}
  </div>;
}

export default function Documents({ view, onView }: { view?: DocView; /** the person may arrange them */ onView?: (v: DocView) => void }) {
  const [tab, setTab] = useState<"files" | "missing">("files");
  const { data: types, error } = useLoad(() => api.get<DocType[]>("/api/documents/types"));
  if (!types) return <Err e={error} />;
  const v = view ?? USUAL, asks = types.some((x) => x.files.length && (!v.types?.length || v.types.includes(x.key)));
  return <div className="dc">
    {asks && <div className="tabs" role="tablist">{([["files", "Documents of cases"], ["missing", "Cases without a document"]] as const).map(([k, l]) => <button key={k} role="tab" aria-selected={tab === k} className={tab === k ? "on" : ""} onClick={() => setTab(k)}>{t(l)}</button>)}</div>}
    {tab === "files" ? <Folders types={types} v={v} onView={onView} /> : <Lacking types={types.filter((x) => x.files.length && (!v.types?.length || v.types.includes(x.key)))} />}
  </div>;
}

function Folders({ types, v, onView }: { types: DocType[]; v: DocView; onView?: (v: DocView) => void }) {
  const [path, setPath] = useState<string[]>([]);
  const [text, setText] = useState("");
  const [q, setQ] = useState("");
  const [sel, setSel] = useState<string[]>([]);
  const [l, setL] = useState<DocList>();
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [asks, setAsks] = useState(false);
  const what = JSON.stringify({ types: v.types, by: v.by ?? [], path, q });
  const [last, setLast] = useState(JSON.stringify(v));
  if (last !== JSON.stringify(v)) { setLast(JSON.stringify(v)); setPath([]); } // other folders: from the top again
  useEffect(() => { const id = setTimeout(() => setQ(text.trim()), 400); return () => clearTimeout(id); }, [text]);
  useEffect(() => {
    let dead = false; setSel([]);
    api.post<DocList>("/api/documents", JSON.parse(what)).then((x) => { if (!dead) { setL(x); setE(undefined); } }).catch((x) => !dead && setE(x.message));
    return () => { dead = true; };
  }, [what]);
  const zip = () => { setBusy(true); setE(undefined); api.download("/api/documents/zip", { ...JSON.parse(what), ids: sel }).catch((x) => setE(x.message)).finally(() => setBusy(false)); };
  const open = (f: DocFile) => openFile(f, f.caseId, false).catch((x) => setE(x.message));
  const flip = (id: string) => setSel(sel.includes(id) ? sel.filter((x) => x !== id) : [...sel, id]);
  const some = !!l && l.total > 0;
  return <>
    {(some || !!text || path.length > 0) && <div className="dc-bar">
      <input type="search" value={text} placeholder={t("File name, case number or title")} aria-label={t("Search documents")} onChange={(x) => setText(x.target.value)} />
      {onView && <button type="button" className="btn-s" aria-expanded={asks} onClick={() => setAsks(!asks)}>{t("Arrange folders")}</button>}
      <button type="button" className="btn-o" disabled={!some || busy} onClick={zip}>{busy ? t("Preparing…") : sel.length ? `${t("Download chosen")} (${sel.length})` : t("Download all as ZIP")}</button>
    </div>}
    {asks && onView && <FolderChoice wide types={types} view={v} set={onView} />}
    <Err e={e} />
    {path.length > 0 && <nav className="dc-path" aria-label={t("Folder")}><button type="button" className="link" onClick={() => setPath([])}>{t("Documents")}</button>
      {path.map((k, i) => <span key={i}> / {i < path.length - 1 ? <button type="button" className="link" onClick={() => setPath(path.slice(0, i + 1))}>{l?.names[i] ?? k}</button> : <b aria-current="page">{l?.names[i] ?? k}</b>}</span>)}</nav>}
    {!l ? null : !some ? q ? <Nothing title={t("No document fits these words")} actions={<button type="button" className="btn-o" onClick={() => setText("")}>{t("Show all")}</button>}>{t("Try a part of the file name, the number of the case or its title.")}</Nothing>
      : <Nothing title={t("No documents yet")}>{t("Files that people attach to cases gather here, in folders by year and kind of case.")}</Nothing> : <>
      {l.folders.length > 0 && <div className="tbl-wrap"><table className="tbl"><thead><tr><th>{l.level}</th><th className="num">{t("Files")}</th><th className="num">{t("Size")}</th><th>{t("Newest")}</th></tr></thead>
        <tbody>{l.folders.map((f) => <tr key={f.key}><td><button type="button" className="link dc-f" onClick={() => setPath([...path, f.key])}><Icon name="folder" />{f.name}</button></td><td className="num">{f.files}</td><td className="num nw">{fileSize(f.size)}</td><td className="nw">{date(f.last)}</td></tr>)}</tbody></table></div>}
      {l.files.length > 0 && <div className="tbl-wrap"><table className="tbl"><thead><tr><th><input type="checkbox" aria-label={t("Choose all")} checked={sel.length > 0 && l.files.every((f) => sel.includes(f.id))} onChange={(x) => setSel(x.target.checked ? l.files.map((f) => f.id) : [])} /></th><th>{t("File")}</th><th>{t("Case")}</th><th className="num">{t("Size")}</th><th>{t("Added")}</th></tr></thead>
        <tbody>{l.files.map((f) => <tr key={f.id}><td><input type="checkbox" aria-label={f.name} checked={sel.includes(f.id)} onChange={() => flip(f.id)} /></td>
          <td><button type="button" className="link dc-n" disabled={f.wait} onClick={() => void open(f)}>{f.name}</button>{(f.no ?? 0) > 1 && <span className="small muted"> {t("Version")} {f.no}</span>}
            {f.class === "confidential" && <> <span className="tag kp-t">{t("Confidential")}</span></>}{f.wait && <div className="small muted">{t("Waiting for the virus check")}</div>}</td>
          <td><Link href={`/cases/${f.caseId}`}>{f.number || f.title}</Link><div className="small muted">{f.title}</div></td><td className="num nw">{fileSize(f.size)}</td><td className="nw">{date(f.at)}<div className="small muted">{f.by}</div></td></tr>)}</tbody></table></div>}
      <p className="dc-sum"><b>{l.total} {t("files")}, {fileSize(l.size)}</b> {l.more && t("The first 500 are shown. Search or open a folder for the others.")} {l.oldest && <>{t("Cases opened before this day are not included:")} {date(l.oldest)} </>}
        {t("Confidential files are not in a ZIP: open them one by one. Every download is recorded.")}</p></>}
  </>;
}

function Lacking({ types }: { types: DocType[] }) {
  const [type, setType] = useState(types[0]?.key ?? "");
  const at = types.find((x) => x.key === type) ?? types[0];
  const [field, setField] = useState(at?.files[0]?.key ?? "");
  const [all, setAll] = useState(false);
  const { data, error } = useLoad(() => (field ? api.get<Missing>(`/api/documents/missing?${new URLSearchParams({ type: at.key, field, all: all ? "1" : "" })}`) : Promise.resolve(undefined)), [at?.key, field, all]);
  if (!at) return null;
  return <>
    <div className="dc-set">
      <div className="fb-prop"><span>{t("Case type")}</span><Dropdown options={types.map((x) => ({ value: x.key, label: x.name }))} value={at.key} onChange={(k) => { if (k) { setType(k); setField(types.find((x) => x.key === k)!.files[0].key); } }} /></div>
      <div className="fb-prop"><span>{t("Question for a file with no answer")}</span><Dropdown options={at.files.map((f) => ({ value: f.key, label: f.label || f.key }))} value={field} onChange={(k) => k && setField(k)} /></div>
      <label className="rx-chk"><input type="checkbox" checked={all} onChange={(x) => setAll(x.target.checked)} /> {t("Closed cases as well")}</label>
    </div>
    <Err e={error} />
    {data && <><p role="status"><b>{data.total}</b> {t("of")} {data.of} {t("cases have no file here")}</p>
      {data.rows.length > 0 && <div className="tbl-wrap"><table className="tbl"><thead><tr><th>{t("Case")}</th><th>{t("Stage")}</th><th>{t("Status")}</th><th>{t("Opened by")}</th><th>{t("Opened")}</th></tr></thead>
        <tbody>{data.rows.map((r) => <tr key={r.id}><td><Link href={`/cases/${r.id}`}>{r.number || r.title}</Link><div className="small muted">{r.title}</div></td><td>{r.stage}</td><td><Status s={r.status} /></td><td>{r.by}</td><td className="nw">{date(r.at)}</td></tr>)}</tbody></table></div>}
      {data.total > data.rows.length && <p className="small muted">{t("The first 500 are shown.")}</p>}</>}
  </>;
}
