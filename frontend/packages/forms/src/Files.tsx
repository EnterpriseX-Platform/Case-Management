"use client";
// Attachments: the form "file" field and the case Files tab. Files are
// fetched with the caller's identity, so links open through fetchBlob.
import { Fragment, useEffect, useRef, useState } from "react";
import type { FileLimits, FileMeta, FileRef } from "@lowcode/core/types";
import { host, NotConnected } from "@lowcode/core/host";
import { dt } from "@lowcode/core/format";
import { FileRule, refused, typesOf } from "./filekinds";
import { t } from "@lowcode/core/i18n";
import { useOutside } from "@lowcode/core/outside";
import { useDialog } from "@lowcode/ui/useDialog";
import DropZone from "@lowcode/ui/DropZone";
import Dropdown from "@lowcode/ui/Dropdown";
import { Err } from "@lowcode/ui/basic";

export function fileSize(n: number) {
  if (n < 1024) return `${n} B`;
  if (n < 1 << 20) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / (1 << 20)).toFixed(1)} MB`;
}

const inline = (ct?: string) => ct === "application/pdf" || (!!ct && ct.startsWith("image/") && ct !== "image/svg+xml");

/** Opens a file: PDF and images in a new tab, anything else is saved. */
export async function openFile(f: { id: string; name: string; contentType?: string }, record?: string, preview = true, outside = false) {
  const show = preview && inline(f.contentType);
  const win = show ? window.open("", "_blank") : null;
  const read = host().files?.read;
  try {
    if (!read) throw new NotConnected("files");
    const b = await read(f.id, { preview: show, record, outside });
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
    limitsCache ??= Promise.resolve(host().files?.limits?.() ?? { maxBytes: Infinity, types: [], storage: "" });
    limitsCache.then(setL).catch(() => { limitsCache = null; });
  }, []); // eslint-disable-line react-hooks/exhaustive-deps
  return out?.limits ?? l;
}

export const upload = (files: File[], record?: string, field?: string): Promise<FileMeta[]> => host().files?.upload(files, record, field) ?? Promise.reject(new NotConnected("files"));

/** Value of a form file field: [{id, name, size}]; older values may be names only. */
export function FileField({ value, onChange, readOnly, multiple = true, caseId, rule, field }: {
  value: unknown; onChange: (v: FileRef[]) => void; readOnly?: boolean; multiple?: boolean; caseId?: string; /** what the question takes */ rule?: FileRule; /** its key: who may not see it cannot open the file */ field?: string;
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
  const types = typesOf(rule, lim?.types), most = Math.min(lim?.maxBytes ?? Infinity, rule?.maxMB ? rule.maxMB * (1 << 20) : Infinity);
  const full = multiple && !!rule?.max && refs.length >= rule.max;
  return (
    <div className="ff">
      {list.length > 0 && names}
      {full ? <div className="muted small">{t("All files are there. Remove one to send another.")}</div> : <DropZone multiple={multiple} accept={types?.map((x) => "." + x).join(",")} label={busy ? t("Uploading") : undefined} onFiles={async (fs) => {
        const why = fs.map((f, i) => [f.name, refused(rule, f, multiple ? refs.length + i : 0, lim?.types)] as const).find(([, x]) => x);
        if (why) { setE(`${why[0]}: ${why[1] === "kind" ? t("this kind of file is not accepted here") : why[1] === "size" ? `${t("the file is too large, the most is")} ${fileSize(most)}` : `${t("the most files here is")} ${rule!.max}`}`); return; }
        setBusy(true);
        try {
          const up: FileMeta[] = [];
          if (out) for (const f of fs) up.push(await out.upload(f));
          else up.push(...(await upload(fs, caseId, field)));
          const add = up.map((m) => ({ id: m.id, name: m.name, size: m.size }));
          onChange(multiple ? [...refs, ...add] : add.slice(0, 1));
          setE(undefined);
        } catch (x: any) { setE(x.message); } finally { setBusy(false); }
      }} />}
      {Number.isFinite(most) && <div className="muted small ff-l">{t("Up to")} {fileSize(most)}{multiple && rule?.max ? `, ${t("files at most")}: ${rule.max}` : ""}</div>}
      <Err e={e} />
    </div>
  );
}
