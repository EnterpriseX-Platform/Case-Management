"use client";
// Messages of a case type: who is told what and when, and the reasons people
// choose from when they send work back. Kept in the version, like its data and letters.
import { useEffect, useState } from "react";
import NoticeEditor from "@/components/NoticeEditor";
import { useUnsaved } from "@lowcode/ui/useUnsaved";
import { Err, Page } from "@/components/ui";
import { api, CaseModel, Version } from "@/lib/api";
import { t } from "@/lib/i18n";
import { useParams } from "@/lib/nav";
import { useLoad } from "@lowcode/core/useLoad";

export default function Messages() {
  const { vid } = useParams<{ vid: string }>();
  const { data: v } = useLoad(() => api.get<Version>(`/api/versions/${vid}`), [vid]);
  const { data: loaded, error } = useLoad(() => api.get<CaseModel>(`/api/versions/${vid}/model`), [vid]);
  const [m, setM] = useState<CaseModel>();
  const [dirty, setDirty] = useState(false);
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  useEffect(() => { if (loaded) setM(loaded); }, [loaded]);
  const unsaved = useUnsaved(dirty);
  const draft = v?.status === "draft";
  const set = (p: Partial<CaseModel>) => { setM({ ...m!, ...p }); setDirty(true); setMsg(undefined); };
  const save = () => api.put<CaseModel>(`/api/versions/${vid}/model`, { ...m, reasons: (m!.reasons ?? []).map((x) => x.trim()).filter(Boolean) })
    .then((x) => { setM(x); setDirty(false); setMsg(t("Saved")); setE(undefined); }).catch((x) => { setE(x.message); setMsg(undefined); });
  if (!m) return <Page title={t("Messages")}><Err e={error} /></Page>;
  return (
    <Page title={t("Messages")} actions={<>{msg && <span className="ok-inline">{msg}</span>}{draft && <button className="btn" disabled={!dirty} onClick={save}>{t("Save")}</button>}</>}>
      {unsaved}<Err e={error ?? e} />
      {v && !draft && <div className="warn">{t("This version cannot be edited. Copy it to a new version.")}</div>}
      <NoticeEditor vid={vid} process={v?.processKey} model={m} disabled={!draft} onChange={set} />
      <section className="card">
        <h3>{t("Discussion")}</h3>
        <p className="small muted">{t("Whoever works on a case can discuss it there. Messages are internal unless the writer opens one to the requester.")}</p>
        <label className="chk"><input type="checkbox" checked={!!m.publicTalk} disabled={!draft} onChange={(x) => set({ publicTalk: x.target.checked || undefined })} /><span>{t("Who sent a case in from the web may read the open messages and answer")}</span></label>
      </section>
      <Reasons list={m.reasons ?? []} disabled={!draft} onChange={(reasons) => set({ reasons })} />
    </Page>
  );
}

function Reasons({ list, disabled, onChange }: { list: string[]; disabled: boolean; onChange: (x: string[]) => void }) {
  return (
    <section className="card">
      <h3>{t("Reasons for sending back")}</h3>
      <p className="small muted">{t("Whoever sends work back can press one of these instead of typing it.")}</p>
      <ol className="fl-reason-l">{list.map((r, i) => (
        <li key={i}><input aria-label={`${t("Reason")} ${i + 1}`} value={r} disabled={disabled} autoFocus={!r} onChange={(x) => onChange(list.map((y, j) => (j === i ? x.target.value : y)))} />
          {!disabled && <button type="button" className="link danger" onClick={() => onChange(list.filter((_, j) => j !== i))}>{t("Remove")}</button>}</li>
      ))}</ol>
      {!list.length && disabled && <p className="muted">{t("None")}</p>}
      {!disabled && <button type="button" className="btn-s" onClick={() => onChange([...list, ""])}>{t("Add a reason")}</button>}
    </section>
  );
}
