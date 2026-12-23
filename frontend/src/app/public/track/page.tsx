"use client";
// What became of a request: open with the code only.
import { useEffect, useMemo, useState } from "react";
import Dropdown from "@lowcode/ui/Dropdown";
import { fileSize } from "@lowcode/forms/Files";
import { Toggle } from "@lowcode/ui/Toggle";
import LetterSheet from "@/components/Letter";
import PublicTalk from "@/components/PublicTalk";
import StageBar from "@/components/StageBar";
import TaskForm from "@/components/TaskForm";
import { Err, Field, Page, Status } from "@/components/ui";
import { useDialog } from "@lowcode/ui/useDialog";
import { api, Form, Work } from "@/lib/api";
import { repeats } from "@lowcode/forms/differences";
import { date, dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { Outside } from "@lowcode/core/outside";
import { ASKS, kindText } from "@/lib/privacy";
import { keep, kept, myCode, onSite, PublicCase, PublicStep, sendFile, setMyCode, stepDraft, usePublicLook } from "@/lib/public";
import { tx } from "@lowcode/core/text";

const FOR = ASKS.filter(([k]) => k !== "copy");

export default function Track() {
  const [code, setCode] = useState("");
  const [c, setC] = useState<PublicCase>();
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [ask, setAsk] = useState<{ kind: string; text: string }>();
  const [sheet, setSheet] = useState<string>();
  const dlg = useDialog();
  usePublicLook(c?.look);
  const say = (x: any) => setE(x.status === 404 ? t("No request has this code. Check it and try again.") : x.status === 429 ? t("Too many tries. Wait a few minutes.") : x.message);
  const open = (x: string) => { setBusy(true); setE(undefined); api.post<PublicCase>("/api/public/track", { code: x }).then(async (d) => { if (await onSite(d.app, x)) return; setMyCode(x); setC(d); }).catch((x) => { setMyCode(""); say(x); }).finally(() => setBusy(false)); };
  useEffect(() => { const x = myCode(); if (x) { setCode(x); open(x); } }, []); // eslint-disable-line react-hooks/exhaustive-deps
  if (!c) return (
    <Page title={t("Follow my request")} crumb={{ href: "/public", label: t("Online services") }}>
      <section className="card narrow pu-t"><Err e={e} /><form onSubmit={(x) => { x.preventDefault(); open(code.trim()); }}>
        <Field label={t("Code you got when you sent it")}><input className="mono" autoFocus autoComplete="off" spellCheck={false} placeholder="XXXX-XXXX-XXXX" value={code} onChange={(x) => setCode(x.target.value.toUpperCase())} /></Field>
        <button className="btn" disabled={busy || !code.trim()}>{t("Open")}</button></form></section>
    </Page>
  );
  const letter = c.letters?.find((x) => x.id === sheet);
  if (letter) return <Page title={`${letter.name} ${letter.no}`} actions={<><button className="btn-o" onClick={() => setSheet(undefined)}>{t("Back")}</button><button className="btn" onClick={() => window.print()}>{t("Print or save as PDF")}</button></>}><LetterSheet x={letter} /></Page>;
  const act = (path: string, body: object, ok: string) => api.post<PublicCase>(`/api/public/track/${path}`, { code, ...body }).then((d) => { setC(d); setE(undefined); setMsg(t(ok)); }).catch(say);
  const change = async (x: PublicCase["consents"][number]) => {
    if (x.given && !(await dlg.confirm(t("Take your consent back?"), { ok: t("Take it back"), danger: x.then === "erase" }))) return;
    act("consent", { purpose: x.purpose, given: !x.given }, "Saved");
  };
  return (
    <Page title={c.number} crumb={{ href: "/public", label: t("Online services") }} actions={<><Status s={c.status} /><button className="btn-o" onClick={() => { c.steps.forEach((s) => keep(stepDraft(s.id), "", null, 0)); setMyCode(""); setCode(""); setC(undefined); setMsg(undefined); }}>{t("Leave this request")}</button></>}>
      {dlg.node}<Err e={e} />{msg && <div className="ok">{msg}</div>}
      {c.steps.map((s) => <Step key={s.id} s={s} c={c} code={code} onSent={(d) => { setC(d); setMsg(t("Sent. Thank you.")); window.scrollTo(0, 0); }} />)}
      <StageBar stages={c.stages} />
      <div className="pu-2">
        <div>
          <section className="card"><h2>{tx(c.title)}</h2>
            <dl className="kv"><dt>{t("Received")}</dt><dd>{dt(c.at)}</dd>{c.from !== c.at && <><dt>{t("Counts from")}</dt><dd>{dt(c.from)}</dd></>}
              {c.closed ? <><dt>{t("Closed")}</dt><dd>{dt(c.closed)}</dd></> : c.due && <><dt>{t("Answer by")}</dt><dd>{date(c.due)}</dd></>}</dl></section>
          <section className="card"><h2>{t("Documents for you")}</h2>
            {!!c.letters?.length && <ul className="file-refs">{c.letters.map((x) => <li key={x.id}><button className="link" onClick={() => { setSheet(x.id); window.scrollTo(0, 0); }}>{x.name}</button><span className="small muted"> {x.no}, {date(x.at)}</span></li>)}</ul>}
            {c.files.length || c.letters?.length ? <ul className="file-refs">{c.files.map((f) => <li key={f.id}><button className="link" onClick={() => api.download("/api/public/track/file", { code, file: f.id }).catch(say)}>{f.name}</button><span className="small muted"> {fileSize(f.size)}, {date(f.at)}</span></li>)}</ul> : <p className="muted">{t("Nothing yet.")}</p>}</section>
          {c.talk && <PublicTalk c={c} upload={(f) => sendFile("/api/public/track/files", f, { "X-Code": code })} onFile={(file) => api.download("/api/public/track/file", { code, file }).catch(say)} onSay={(text, files) => api.post<PublicCase>("/api/public/track/talk", { code, text, files }).then(setC)} />}
        </div>
        <section className="card"><h2>{t("My personal data")}</h2>
          {c.consents.length > 0 && <ul className="pv-l">{c.consents.map((x) => <li key={x.purpose}><div><b>{tx(x.name) || x.purpose}</b><p>{x.text}</p></div><Toggle label={x.given ? t("Agreed") : t("Not agreed")} on={x.given} set={() => change(x)} /></li>)}</ul>}
          {c.matters.length > 0 && <ul className="pv-l">{c.matters.map((m) => <li key={m.id}><div><b>{t(kindText(m.kind))}</b><p>{m.text}</p>{(m.steps ?? []).map((x, i) => <p key={i} className="pv-a">{x.text}<span className="small muted"> {date(x.at)}</span></p>)}
            <span className="small muted">{m.state === "open" ? `${t("Answer by")} ${date(m.dueAt)}` : t(m.state === "done" ? "Done" : "Refused")}</span></div></li>)}</ul>}
          {ask ? <><Field label={t("What do you ask for?")}><Dropdown options={FOR.map(([value, l]) => ({ value, label: t(l) }))} value={ask.kind} onChange={(v) => setAsk({ ...ask, kind: v })} /></Field>
            <Field label={t("In a few words")}><textarea rows={3} value={ask.text} onChange={(x) => setAsk({ ...ask, text: x.target.value })} /></Field>
            <div className="bar"><button className="btn" disabled={!ask.text.trim()} onClick={() => act("ask", ask, "Sent. You get an answer within 30 days.").then(() => setAsk(undefined))}>{t("Send")}</button><button className="btn-o" onClick={() => setAsk(undefined)}>{t("Cancel")}</button></div></>
            : <button className="btn-o" onClick={() => setAsk({ kind: "access", text: "" })}>{t("Use my rights over my data")}</button>}
        </section>
      </div>
    </Page>
  );
}

/** A step that waits for the person, with what the office asked for. */
function Step({ s, c, code, onSent }: { s: PublicStep; c: PublicCase; code: string; onSent: (d: PublicCase) => void }) {
  const [old] = useState(() => kept(stepDraft(s.id))); // typed before a letter was opened or the page was loaded again
  const ctx = useMemo(() => ({
    purposes: s.purposes, limits: c.limits, upload: (f: File) => sendFile("/api/public/track/files", f, { "X-Code": code }), draft: (data: Record<string, unknown>) => keep(stepDraft(s.id), "", data, Date.now()),
    tick: (point: string, done: boolean) => api.post("/api/public/track/point", { code, work: s.id, point, done }),
    send: (data: Record<string, unknown>) => api.post<PublicCase>("/api/public/track/send", { code, work: s.id, data }).then((d) => { keep(stepDraft(s.id), "", null, 0); onSent(d); }),
  }), [s.id]); // eslint-disable-line react-hooks/exhaustive-deps
  const form = { key: "public", name: s.name, schema: s.schema } as Form;
  return <section className="card task"><h2>{s.name}</h2>{s.note && !repeats(s.note, s.points ?? []) && <div className="warn"><b>{t("What must be changed")}</b>: {s.note}</div>}
    <Outside.Provider value={ctx}><TaskForm work={{ id: s.id, name: s.name, assignee: "", status: "open", draft: old?.data, draftAt: old ? new Date(old.at).toISOString() : undefined } as unknown as Work} form={form} vars={s.data} points={s.points} me="" onDone={() => {}} /></Outside.Provider></section>;
}
