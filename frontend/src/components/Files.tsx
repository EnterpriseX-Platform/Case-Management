"use client";
// Attachments: the form "file" field and the case Files tab. Files are
// fetched with the caller's identity, so links open through fetchBlob.
import { Fragment, useEffect, useRef, useState } from "react";
import { api, fetchBlob, FileLimits, FileMeta, FileRef } from "@/lib/api";
import { dt } from "@/lib/format";
import { t } from "@/lib/i18n";
import { useOutside } from "@/lib/outside";
import { useDialog } from "./useDialog";
import DropZone from "./DropZone";
import Dropdown from "./Dropdown";
import { Err } from "./ui";

export function fileSize(n: number) {
  if (n < 1024) return `${n} B`;
  if (n < 1 << 20) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / (1 << 20)).toFixed(1)} MB`;
}

const inline = (ct?: string) => ct === "application/pdf" || (!!ct && ct.startsWith("image/") && ct !== "image/svg+xml");

/** Opens a file: PDF and images in a new tab, anything else is saved. */
export async function openFile(f: { id: string; name: string; contentType?: string }, caseId?: string, preview = true) {
  const show = preview && inline(f.contentType);
  const win = show ? window.open("", "_blank") : null;
  const q = new URLSearchParams();
  if (show) q.set("preview", "1");
  if (caseId) q.set("case", caseId);
  try {
    const b = await fetchBlob(`/api/files/${f.id}?${q}`);
    const url = URL.createObjectURL(b);
    if (win) win.location.href = url;
    else {
      const a = document.createElement("a");
      a.href = url; a.download = f.name; a.click();
    }
    setTimeout(() => URL.revokeObjectURL(url), 60_000);
  } catch (x) {
    win?.close();
    throw x;
  }
}

let limitsCache: Promise<FileLimits> | null = null;
export function useFileLimits() {
  const out = useOutside();
  const [l, setL] = useState<FileLimits>();
  useEffect(() => {
    if (out) return;
    limitsCache ??= api.get<FileLimits>("/api/files/limits");
    limitsCache.then(setL).catch(() => { limitsCache = null; });
  }, []); // eslint-disable-line react-hooks/exhaustive-deps
  return out?.limits ?? l;
}

async function upload(files: File[], caseId?: string): Promise<FileMeta[]> {
  const out: FileMeta[] = [];
  for (const f of files) {
    const fd = new FormData();
    if (caseId) fd.append("caseId", caseId);
    fd.append("file", f, f.name);
    out.push(...(await api.upload<FileMeta[]>("/api/files", fd)));
  }
  return out;
}

const accept = (l?: FileLimits) => l?.types.map((x) => "." + x).join(",");

/** Value of a form file field: [{id, name, size}]; older values may be names only. */
export function FileField({ value, onChange, readOnly, multiple = true, caseId }: {
  value: unknown; onChange: (v: FileRef[]) => void; readOnly?: boolean; multiple?: boolean; caseId?: string;
}) {
  const lim = useFileLimits();
  const out = useOutside();
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  const list: (FileRef | string)[] = Array.isArray(value) ? value : value ? [value as FileRef] : [];
  const refs = list.filter((x): x is FileRef => typeof x === "object" && !!x && "id" in x);
  const names = (
    <ul className="file-refs">
      {list.map((x, i) => typeof x === "string" ? <li key={i}>{x}</li> : (
        <li key={x.id}>
          {out ? <span>{x.name}</span> : <button type="button" className="link" onClick={() => openFile(x, caseId).catch((er) => setE(er.message))}>{x.name}</button>}
          <span className="muted small"> {fileSize(x.size)}</span>
          {!readOnly && <button type="button" className="link danger" onClick={() => onChange(refs.filter((r) => r.id !== x.id))}>{t("Remove")}</button>}
        </li>
      ))}
    </ul>
  );
  if (readOnly) return list.length ? names : <div className="display">-</div>;
  return (
    <div>
      {list.length > 0 && names}
      <DropZone multiple={multiple} accept={accept(lim)} label={busy ? t("Uploading") : undefined} onFiles={async (fs) => {
        setBusy(true);
        try {
          const up: FileMeta[] = [];
          if (out) for (const f of fs) up.push(await out.upload(f));
          else up.push(...(await upload(fs, caseId)));
          const add = up.map((m) => ({ id: m.id, name: m.name, size: m.size }));
          onChange(multiple ? [...refs, ...add] : add.slice(0, 1));
          setE(undefined);
        } catch (x: any) { setE(x.message); } finally { setBusy(false); }
      }} />
      {lim && <div className="muted small">{t("Up to")} {fileSize(lim.maxBytes)}</div>}
      <Err e={e} />
    </div>
  );
}

const CLASSES: [string, string][] = [["", "Internal"], ["public", "Public"], ["confidential", "Confidential"]];

/** The case Files tab: upload, versions, who a file is for, delete with a reason. */
export function CaseFiles({ caseId, canUpload, onCount }: { caseId: string; canUpload: boolean; onCount?: (n: number) => void }) {
  const lim = useFileLimits();
  const dlg = useDialog();
  const [files, setFiles] = useState<FileMeta[]>([]);
  const [people, setPeople] = useState<Record<string, string>>({});
  const [e, setE] = useState<string>();
  const [open, setOpen] = useState<string>();
  const pick = useRef<HTMLInputElement>(null);
  const forDoc = useRef("");
  const load = () => api.get<{ files: FileMeta[] | null; people: Record<string, string> | null }>(`/api/cases/${caseId}/files`)
    .then((d) => { setFiles(d.files ?? []); setPeople(d.people ?? {}); onCount?.(new Set((d.files ?? []).map((f) => f.doc || f.id)).size); }).catch((x) => setE(x.message));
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
                <td className="fl-c">{canUpload ? <Dropdown options={CLASSES.map(([value, l]) => ({ value, label: t(l) }))} value={f.class ?? ""} placeholder={t("Internal")} onChange={(v) => api.put(`/api/files/${f.id}/class`, { class: v ?? "" }).then(load).catch(fail)} /> : t(CLASSES.find(([k]) => k === (f.class ?? ""))?.[1] ?? "")}</td>
                <td title={`SHA-256 ${f.sha256}`}>{who(f.uploadedBy)}<br /><span className="small muted">{dt(f.uploadedAt)}</span></td>
                <td className="r nw">{fileSize(f.size)}</td>
                <td className="r nw">
                  <button className="link" onClick={() => openFile(f, caseId, false).catch(fail)}>{t("Download")}</button>
                  {canUpload && <button className="link" onClick={() => { forDoc.current = f.id; pick.current?.click(); }}>{t("New version")}</button>}
                  {canUpload && <button className="link danger" onClick={async () => {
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
