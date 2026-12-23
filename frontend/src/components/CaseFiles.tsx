"use client";
// The Files tab of a case.
import { Fragment, useEffect, useRef, useState } from "react";
import { api, FileLimits, FileMeta } from "@/lib/api";
import { dt } from "@lowcode/core/format";
import { fileSize, openFile, upload, useFileLimits } from "@lowcode/forms/Files";
import { t } from "@/lib/i18n";
import { useDialog } from "@lowcode/ui/useDialog";
import DropZone from "@lowcode/ui/DropZone";
import Dropdown from "@lowcode/ui/Dropdown";
import { Err } from "./ui";

const accept = (l?: FileLimits) => l?.types.map((x) => "." + x).join(",");
type FileMay = { version?: boolean; delete?: boolean; class?: boolean };
const CLASSES: [string, string][] = [["", "Internal"], ["public", "Public"], ["confidential", "Confidential"]];

/** The case Files tab: upload, versions, who a file is for, delete with a reason. */
export function CaseFiles({ caseId, canUpload, mayDelete = true, onCount }: { caseId: string; canUpload: boolean; mayDelete?: boolean; onCount?: (n: number) => void }) {
  const lim = useFileLimits();
  const dlg = useDialog();
  const [files, setFiles] = useState<FileMeta[]>([]);
  const [may, setMay] = useState<Record<string, FileMay>>({}); // what the server lets this person do, by file
  const [people, setPeople] = useState<Record<string, string>>({});
  const [e, setE] = useState<string>();
  const [open, setOpen] = useState<string>();
  const pick = useRef<HTMLInputElement>(null);
  const forDoc = useRef("");
  const load = () => api.get<{ files: FileMeta[] | null; people: Record<string, string> | null; may: Record<string, FileMay> | null }>(`/api/cases/${caseId}/files`)
    .then((d) => { setFiles(d.files ?? []); setMay(d.may ?? {}); setPeople(d.people ?? {}); onCount?.(new Set((d.files ?? []).map((f) => f.doc || f.id)).size); }).catch((x) => setE(x.message));
  useEffect(() => { load(); }, [caseId]); // eslint-disable-line react-hooks/exhaustive-deps
  const who = (u: string) => people[u] ?? u;
  const fail = (x: Error) => setE(x.message);
  // the newest version stands for its document
  const docs = new Map<string, FileMeta[]>();
  for (const f of files) docs.set(f.doc || f.id, [...(docs.get(f.doc || f.id) ?? []), f]);
  const list = [...docs.values()].map((v) => v.sort((a, b) => (b.no ?? 1) - (a.no ?? 1)));
  const replace = (f?: File) => f && api.upload(`/api/files/${forDoc.current}/version?name=${encodeURIComponent(f.name)}`, f).then(() => { setE(undefined); load(); }).catch(fail);
  const state = (f: FileMeta) => (f.scan === "pending" ? <span className="small muted"> {t("waits for the virus check")}</span> : f.scan === "infected" ? <span className="small late-t"> {t("removed: held a virus")}</span> : null);
  const name = (f: FileMeta) => <>{f.scan === "pending" || f.scan === "infected" ? <span>{f.name}</span> : <button className="link" onClick={() => openFile(f, caseId).catch(fail)}>{f.name}</button>}{state(f)}</>;
  return (
    <section className="card">
      {dlg.node}
      <Err e={e} />
      <input ref={pick} type="file" hidden accept={accept(lim)} onChange={(x) => { replace(x.target.files?.[0]); x.target.value = ""; }} />
      {list.length ? (
        <div className="tbl-fit"><table className="tbl st">
          <thead><tr><th>{t("Name")}</th><th>{t("Version")}</th><th>{t("Class of data")}</th><th>{t("Uploaded")}</th><th className="r">{t("Size")}</th><th /></tr></thead>
          <tbody>
            {list.map(([f, ...old]) => { const doc = f.doc || f.id; return <Fragment key={doc}>
              <tr>
                <td>{name(f)}</td>
                <td className="nw">{old.length ? <button className="link" aria-expanded={open === doc} onClick={() => setOpen(open === doc ? undefined : doc)}>{f.no ?? 1} ({t("earlier")} {old.length})</button> : f.no ?? 1}</td>
                <td className="fl-c">{canUpload && may[f.id]?.class ? <Dropdown options={CLASSES.map(([value, l]) => ({ value, label: t(l) }))} value={f.class ?? ""} placeholder={t("Internal")} onChange={(v) => api.put(`/api/files/${f.id}/class`, { class: v ?? "" }).then(load).catch(fail)} /> : t(CLASSES.find(([k]) => k === (f.class ?? ""))?.[1] ?? "")}</td>
                <td title={`SHA-256 ${f.sha256}`}>{who(f.uploadedBy)}<br /><span className="small muted">{dt(f.uploadedAt)}</span></td>
                <td className="r nw">{fileSize(f.size)}</td>
                <td className="r nw">
                  <button className="link" onClick={() => openFile(f, caseId, false).catch(fail)}>{t("Download")}</button>
                  {canUpload && may[f.id]?.version && <button className="link" onClick={() => { forDoc.current = f.id; pick.current?.click(); }}>{t("New version")}</button>}
                  {canUpload && mayDelete && may[f.id]?.delete && <button className="link danger" onClick={async () => {
                    const why = await dlg.prompt(t("Delete file"), t("Reason"), "", { ok: t("Delete"), danger: true });
                    if (why) api.post(`/api/files/${f.id}/delete`, { reason: why }).then(load).catch(fail);
                  }}>{t("Delete")}</button>}
                </td>
              </tr>
              {open === doc && old.map((o) => <tr key={o.id} className="fl-old"><td>{name(o)}</td><td>{t("Version")} {o.no ?? 1}</td><td /><td>{who(o.uploadedBy)}<br /><span className="small muted">{dt(o.uploadedAt)}</span></td><td className="r nw">{fileSize(o.size)}</td><td className="r"><button className="link" onClick={() => openFile(o, caseId, false).catch(fail)}>{t("Download")}</button></td></tr>)}
            </Fragment>; })}
          </tbody>
        </table></div>
      ) : <div className="muted small">{t("No files")}</div>}
      {canUpload && (
        <>
          <DropZone multiple accept={accept(lim)} onFiles={(fs) => upload(fs, caseId).then(() => { setE(undefined); load(); }).catch((x) => { setE(x.message); load(); })} />
          {lim && <div className="muted small">{t("Up to")} {fileSize(lim.maxBytes)}</div>}
        </>
      )}
    </section>
  );
}
