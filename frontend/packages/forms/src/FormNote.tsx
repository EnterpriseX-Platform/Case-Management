"use client";
// A text between the questions of a form: formatted text, a picture, files
// to download. Shown to who fills the form in, and set up in the form builder.
import { useState } from "react";
import type { Field as F, FileMeta, FileRef } from "@lowcode/core/types";
import { host } from "@lowcode/core/host";
import { t } from "@lowcode/core/i18n";
import { useOutside } from "@lowcode/core/outside";
import DropZone from "@lowcode/ui/DropZone";
import { fileSize, openFile, upload } from "./Files";
import Picture from "@lowcode/ui/Picture";
import RichText, { RichEdit } from "@lowcode/ui/RichText";
import { Err } from "@lowcode/ui/basic";

/** Links to files a form offers, such as an example or a template. */
export function FormFiles({ files, label }: { files: FileRef[]; label?: string }) {
  const out = useOutside();
  const [e, setE] = useState<string>();
  return <><ul className="file-refs">{files.map((x) => <li key={x.id}>{label && <span className="small">{label}:</span>}
    <button type="button" className="link" onClick={() => openFile(x, undefined, true, !!out).then(() => setE(undefined)).catch((er) => setE(er.message))}>{x.name}</button>
    {x.size ? <span className="muted small">{fileSize(x.size)}</span> : null}</li>)}</ul><Err e={e} /></>;
}

export default function FormNote({ f }: { f: F }) {
  return <div className="fnote">
    {f.text && <RichText text={f.text} />}
    <Picture file={f.image} alt={f.alt} />
    {!!f.files?.length && <FormFiles files={f.files} />}
  </div>;
}

/** Uploads files that will belong to the form once it is saved. */
export async function formUpload(fs: File[]): Promise<FileRef[]> {
  return (await upload(fs)).map((m) => ({ id: m.id, name: m.name, size: m.size }));
}

/** One file of the form: uploaded, shown, taken out again. */
export function FormFilePick({ label, file, accept, onChange }: { label: string; file?: FileRef; accept?: string; onChange: (f?: FileRef) => void }) {
  const [e, setE] = useState<string>();
  return <div className="fb-prop"><span>{label}</span>
    {file ? <div className="fnote-f"><button type="button" className="link" onClick={() => openFile(file).catch((x) => setE(x.message))}>{file.name}</button><button type="button" className="link danger" onClick={() => onChange(undefined)}>{t("Remove")}</button></div>
      : <DropZone accept={accept} onFiles={(fs) => formUpload(fs).then((x) => { setE(undefined); onChange(x[0]); }).catch((x) => setE(x.message))} />}
    <Err e={e} /></div>;
}

/** What the builder sets about a text. */
export function NoteProps({ f, upd }: { f: F; upd: (p: Partial<F>) => void }) {
  const [e, setE] = useState<string>();
  return <>
    <div className="fb-prop"><span>{t("Text")}</span><RichEdit key={f.key} rows={8} label={t("Text")} value={f.text ?? ""} onChange={(v) => upd({ text: v || undefined })} /></div>
    <FormFilePick label={t("Picture")} file={f.image} accept=".png,.jpg,.jpeg,.gif,.webp" onChange={(x) => upd({ image: x, ...(x ? {} : { alt: undefined }) })} />
    {f.image && <label className="fb-prop"><span>{t("What the picture shows (read aloud to people who cannot see it)")}</span><input value={f.alt ?? ""} onChange={(x) => upd({ alt: x.target.value || undefined })} /></label>}
    <div className="fb-prop"><span>{t("Files to download")}</span>
      {(f.files ?? []).map((x) => <div key={x.id} className="fnote-f"><span>{x.name}</span><button type="button" className="link danger" onClick={() => upd({ files: f.files!.length > 1 ? f.files!.filter((y) => y.id !== x.id) : undefined })}>{t("Remove")}</button></div>)}
      <DropZone key={f.files?.length ?? 0} multiple onFiles={(fs) => formUpload(fs).then((x) => { setE(undefined); upd({ files: [...(f.files ?? []), ...x] }); }).catch((x) => setE(x.message))} /><Err e={e} /></div>
  </>;
}
