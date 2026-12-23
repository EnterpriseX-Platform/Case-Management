"use client";
// The discussion on a case: messages with their answers. What the office
// says among itself is marked as internal; an open message is read by the
// requester too.
import { useState } from "react";
import { api, FileRef, UserProfile } from "@/lib/api";
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import { FileField } from "@lowcode/forms/Files";
import { useDialog } from "@lowcode/ui/useDialog";
import { Err } from "./ui";
import { personLabel } from "@lowcode/core/people";

type Said = { id: string; at: string; by: string; name: string; reply?: string; text?: string; open?: boolean; toNames?: string[]; files?: FileRef[]; removed?: string; mine?: boolean; asked?: boolean };
type Page = { list: Said[]; write: boolean; share: boolean; requester: boolean };

export default function Talk({ caseId }: { caseId: string }) {
  const { data, error, reload } = useLoad(() => api.get<Page>(`/api/cases/${caseId}/talk`), [caseId]);
  const [reply, setReply] = useState<string>();
  const [e, setE] = useState<string>();
  const dlg = useDialog();
  if (!data) return <Err e={error} />;
  const url = `/api/cases/${caseId}/talk`;
  const unsay = async (x: Said) => {
    if (await dlg.confirm(t("Delete this message? Its text and files are deleted."), { ok: t("Delete the message"), danger: true })) api.del(`${url}/${x.id}`).then(() => { setE(undefined); reload(); }).catch((y) => setE(y.message));
  };
  const one = (x: Said) => <article className={"fl-say" + (x.open ? " open" : "")}>
    <header><b>{x.name || t("Who sent it in from the web")}</b><time className="small muted">{dt(x.at)}</time>{!data.requester && <span className="fl-tag">{t(x.open ? "The requester reads this" : "Internal")}</span>}</header>
    {x.removed ? <p className="muted">{t("This message was deleted.")}</p> : <>
      {!!x.toNames?.length && <div className="small muted">{t("To")}: {x.toNames.join(", ")}</div>}
      {x.text && <p>{x.text}</p>}
      {!!x.files?.length && <FileField readOnly value={x.files} caseId={caseId} onChange={() => {}} />}
      {x.mine && <button type="button" className="link small" onClick={() => unsay(x)}>{t("Delete the message")}</button>}</>}
  </article>;
  const roots = data.list.filter((x) => !x.reply || !data.list.some((y) => y.id === x.reply));
  return (
    <div className="fl-talk">{dlg.node}<Err e={error ?? e} />
      {data.write && <Write share={data.share} requester={data.requester} onSay={(x) => api.post(url, x).then(reload)} />}
      {roots.length ? <ol>{roots.slice().reverse().map((x) => <li key={x.id}>{one(x)}
        <ol>{data.list.filter((y) => y.reply === x.id).map((y) => <li key={y.id}>{one(y)}</li>)}</ol>
        {data.write && (reply === x.id ? <Write answer open={x.open} share={data.share && !!x.open} requester={data.requester} onCancel={() => setReply(undefined)} onSay={(y) => api.post(url, { ...y, reply: x.id }).then(() => { setReply(undefined); reload(); })} />
          : <button type="button" className="link small" onClick={() => setReply(x.id)}>{t("Reply")}</button>)}</li>)}</ol>
        : <p className="muted">{t("Nobody has written anything yet.")}</p>}
    </div>
  );
}

function Write({ answer, open: was, share, requester, onSay, onCancel }: { answer?: boolean; open?: boolean; share: boolean; requester: boolean; onSay: (x: object) => Promise<unknown>; onCancel?: () => void }) {
  const [text, setText] = useState("");
  const [open, setOpen] = useState(!!was);
  const [to, setTo] = useState<string[]>([]);
  const [files, setFiles] = useState<FileRef[]>([]);
  const [more, setMore] = useState(false);
  const [busy, setBusy] = useState(false);
  const [e, setE] = useState<string>();
  const { data: users } = useLoad(() => (more ? api.get<UserProfile[]>("/api/users").catch(() => [] as UserProfile[]) : Promise.resolve([] as UserProfile[])), [more]);
  const send = () => {
    setBusy(true);
    onSay({ text, open: open && share, to, files }).then(() => { setText(""); setTo([]); setFiles([]); setMore(false); setE(undefined); setOpen(!!was); }).catch((x) => setE(x.message)).finally(() => setBusy(false));
  };
  const label = t(answer ? "Reply" : "New message");
  return (
    <form className="fl-write" onSubmit={(x) => { x.preventDefault(); send(); }}>
      <Err e={e} />
      <textarea rows={answer ? 2 : 3} autoFocus={answer} maxLength={5000} aria-label={label} placeholder={t(requester ? "Write to the office" : "Write to your colleagues")} value={text} onChange={(x) => setText(x.target.value)} />
      {more && <div className="fl-write-m">
        <div><div className="lbl">{t("Tell these people")}</div><Dropdown a={{ "aria-label": t("Tell these people") }} multiple options={(users ?? []).filter((u) => u.active !== false).map((u) => ({ value: u.id, label: personLabel(u) }))} value={to} onChange={setTo} placeholder={t("Nobody in particular")} /></div>
        <div><div className="lbl">{t("Files")}</div><FileField value={files} onChange={setFiles} /></div>
      </div>}
      {share && <label className="chk"><input type="checkbox" checked={open} onChange={(x) => setOpen(x.target.checked)} /><span>{t("The requester may read this")}</span></label>}
      <div className="bar"><button className="btn" disabled={busy || (!text.trim() && !files.length)}>{t("Send")}</button>
        {!more && <button type="button" className="btn-s" onClick={() => setMore(true)}>{t("Mention people or attach files")}</button>}
        {onCancel && <button type="button" className="link" onClick={onCancel}>{t("Cancel")}</button>}
        <span className="small muted">{t(requester || (open && share) ? "The office and the requester read this." : "Only people who work on the case read this, not the requester.")}</span></div>
    </form>
  );
}
