"use client";
// Messages between the office and who sent a request in from the web.
import { useState } from "react";
import { fileSize } from "@lowcode/forms/Files";
import DropZone from "@lowcode/ui/DropZone";
import { Err } from "@/components/ui";
import type { FileMeta, FileRef } from "@/lib/api";
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { PublicCase } from "@/lib/public";

export default function PublicTalk({ c, upload, onSay, onFile }: { c: PublicCase; upload: (f: File) => Promise<FileMeta>; onSay: (text: string, files: FileRef[]) => Promise<unknown>; onFile: (id: string) => void }) {
  const [text, setText] = useState("");
  const [files, setFiles] = useState<FileRef[]>([]);
  const [busy, setBusy] = useState(false);
  const [e, setE] = useState<string>();
  const wait = (p: Promise<unknown>) => { setBusy(true); p.then(() => setE(undefined)).catch((x) => setE(x.message)).finally(() => setBusy(false)); };
  return (
    <section className="card fl-talk"><h2>{t("Messages")}</h2>
      {c.talk!.length ? <ol className="fl-chat">{c.talk!.map((x) => (
        <li key={x.id} className={x.mine ? "me" : ""}><article className="fl-say open"><header><b>{t(x.mine ? "You" : "The office")}</b><time className="small muted">{dt(x.at)}</time></header>
          {x.gone ? <p className="muted">{t("This message was deleted.")}</p> : x.text && <p>{x.text}</p>}
          {!!x.files?.length && <ul className="file-refs">{x.files.map((f) => <li key={f.id}><button type="button" className="link" onClick={() => onFile(f.id)}>{f.name}</button><span className="small muted"> {fileSize(f.size)}</span></li>)}</ul>}</article></li>))}</ol>
        : <p className="muted">{t("Nothing yet. You can ask the office something here.")}</p>}
      <form className="fl-write" onSubmit={(x) => { x.preventDefault(); wait(onSay(text, files).then(() => { setText(""); setFiles([]); })); }}>
        <Err e={e} />
        <textarea rows={3} maxLength={5000} aria-label={t("Write to the office")} placeholder={t("Write to the office")} value={text} onChange={(x) => setText(x.target.value)} />
        {files.length > 0 && <ul className="file-refs">{files.map((f) => <li key={f.id}>{f.name} <button type="button" className="link danger" onClick={() => setFiles(files.filter((x) => x.id !== f.id))}>{t("Remove")}</button></li>)}</ul>}
        <DropZone multiple accept={c.limits.types.map((x) => "." + x).join(",")} label={busy ? t("Uploading") : undefined} onFiles={(fs) => wait((async () => { const up: FileRef[] = []; for (const f of fs) { const m = await upload(f); up.push({ id: m.id, name: m.name, size: m.size }); } setFiles((x) => [...x, ...up]); })())} />
        <div className="bar"><button className="btn" disabled={busy || (!text.trim() && !files.length)}>{t("Send")}</button></div>
      </form>
    </section>
  );
}
