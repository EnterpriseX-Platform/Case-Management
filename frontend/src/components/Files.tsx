"use client";
// Attachments: the form "file" field and the case Files tab. Files are
// fetched with the caller's identity, so links open through fetchBlob.
import { useEffect, useState } from "react";
import { api, fetchBlob, FileLimits, FileMeta, FileRef } from "@/lib/api";
import { dt } from "@/lib/format";
import { t } from "@/lib/i18n";
import { useDialog } from "./useDialog";
import DropZone from "./DropZone";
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
  const [l, setL] = useState<FileLimits>();
  useEffect(() => {
    limitsCache ??= api.get<FileLimits>("/api/files/limits");
    limitsCache.then(setL).catch(() => { limitsCache = null; });
  }, []);
  return l;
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
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  const list: (FileRef | string)[] = Array.isArray(value) ? value : value ? [value as FileRef] : [];
  const refs = list.filter((x): x is FileRef => typeof x === "object" && !!x && "id" in x);
  const names = (
    <ul className="file-refs">
      {list.map((x, i) => typeof x === "string" ? <li key={i}>{x}</li> : (
        <li key={x.id}>
          <button type="button" className="link" onClick={() => openFile(x, caseId).catch((er) => setE(er.message))}>{x.name}</button>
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
          const up = await upload(fs, caseId);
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

/** The case Files tab: upload, list, open, delete with a reason. */
export function CaseFiles({ caseId, canUpload, onCount }: { caseId: string; canUpload: boolean; onCount?: (n: number) => void }) {
  const lim = useFileLimits();
  const dlg = useDialog();
  const [files, setFiles] = useState<FileMeta[]>([]);
  const [people, setPeople] = useState<Record<string, string>>({});
  const [e, setE] = useState<string>();
  const load = () => api.get<{ files: FileMeta[] | null; people: Record<string, string> | null }>(`/api/cases/${caseId}/files`)
    .then((d) => { setFiles(d.files ?? []); setPeople(d.people ?? {}); onCount?.((d.files ?? []).length); }).catch((x) => setE(x.message));
  useEffect(() => { load(); }, [caseId]); // eslint-disable-line react-hooks/exhaustive-deps
  const who = (u: string) => people[u] ?? u;
  return (
    <section className="card">
      {dlg.node}
      <Err e={e} />
      {files.length ? (
        <table className="tbl">
          <thead><tr><th>{t("Name")}</th><th className="r">{t("Size")}</th><th>{t("Uploaded by")}</th><th>{t("Uploaded")}</th><th>{t("SHA-256")}</th><th /></tr></thead>
          <tbody>
            {files.map((f) => (
              <tr key={f.id}>
                <td><button className="link" onClick={() => openFile(f, caseId).catch((x) => setE(x.message))}>{f.name}</button></td>
                <td className="r nw">{fileSize(f.size)}</td>
                <td>{who(f.uploadedBy)}</td>
                <td className="nw">{dt(f.uploadedAt)}</td>
                <td className="mono small" title={f.sha256}>{f.sha256.slice(0, 12)}</td>
                <td className="r nw">
                  <button className="link" onClick={() => openFile(f, caseId, false).catch((x) => setE(x.message))}>{t("Download")}</button>
                  {canUpload && <button className="link danger" onClick={async () => {
                    const why = await dlg.prompt(t("Delete file"), t("Reason"), "", { ok: t("Delete"), danger: true });
                    if (why) api.post(`/api/files/${f.id}/delete`, { reason: why }).then(load).catch((x) => setE(x.message));
                  }}>{t("Delete")}</button>}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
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
