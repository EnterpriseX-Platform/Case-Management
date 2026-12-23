"use client";
// One request as the person who sent it sees it: what they must do now,
// where it stands in plain words, what they got, what was said. The same page
// serves who has the code and who has an account; the "door" tells the calls apart.
import { useMemo, useState } from "react";
import Link from "@/components/TLink";
import LetterSheet from "@/components/Letter";
import PublicTalk from "@/components/PublicTalk";
import TaskForm from "@/components/TaskForm";
import { Err, Field } from "@/components/ui";
import { api, FileMeta, Form, Work } from "@/lib/api";
import { t } from "@/lib/i18n";
import { say } from "@/lib/say";
import { ASKS, kindText } from "@/lib/privacy";
import { keep, kept, PublicCase, PublicStep, sendFile, stepDraft } from "@/lib/public";
import { mySite, standing } from "@/lib/site";
import { date, dt } from "@lowcode/core/format";
import { Outside } from "@lowcode/core/outside";
import { tx } from "@lowcode/core/text";
import { stageLabel } from "@lowcode/core/tones";
import { repeats } from "@lowcode/forms/differences";
import { fileSize } from "@lowcode/forms/Files";
import Dropdown from "@lowcode/ui/Dropdown";
import Icon from "@lowcode/ui/Icon";
import { Toggle } from "@lowcode/ui/Toggle";
import { useDialog } from "@lowcode/ui/useDialog";
import { useTitle } from "./parts";

export type Door = {
  act: (what: "send" | "ask" | "consent" | "talk", body: object) => Promise<PublicCase>;
  tick: (work: string, point: string, done: boolean) => Promise<unknown>;
  upload: (f: File) => Promise<FileMeta>; file: (id: string) => Promise<unknown>;
};
/** By the code of the receipt: it goes in the body or a header, never in an address. */
export const codeDoor = (code: string): Door => ({
  act: (what, body) => api.post<PublicCase>(`/api/public/track/${what}`, { code, ...body }),
  tick: (work, point, done) => api.post("/api/public/track/point", { code, work, point, done }),
  upload: (f) => sendFile("/api/public/track/files", f, { "X-Code": code }), file: (id) => api.download("/api/public/track/file", { code, file: id }),
});
/** By the account of who is signed in. */
export const myDoor = (id: string): Door => ({
  act: (what, body) => mySite.act(id, what, body), tick: (work, point, done) => mySite.tick(id, work, point, done),
  upload: (f) => sendFile(mySite.files(id), f, {}), file: (file) => mySite.file(id, file),
});
/** What went wrong, for who opens a request. */
export const whyNot = (x: { status?: number; message: string }) => (x.status === 404 ? t("No request has this code. Check it and try again.") : x.status === 429 ? t("Too many tries. Wait a few minutes.") : say(x.message));

const FOR = ASKS.filter(([k]) => k !== "copy");

export default function RequestView({ c, set, door, back, actions, above }: { c: PublicCase; set: (c: PublicCase) => void; door: Door; back: { href: string; label: string; onClick?: () => void }; actions?: React.ReactNode; above?: React.ReactNode }) {
  const [e, setE] = useState<string>(), [msg, setMsg] = useState<string>(), [sheet, setSheet] = useState<string>();
  const letter = c.letters?.find((x) => x.id === sheet), now = standing(c);
  useTitle(`${tx(c.title)} ${c.number}`);
  const fail = (x: Error) => setE(whyNot(x));
  const act: Door["act"] = (what, body) => door.act(what, body).then((d) => { set(d); setE(undefined); return d; });
  if (letter) return <div className="st-wrap st-page"><div className="st-acts st-noprint"><button type="button" className="btn-o" onClick={() => setSheet(undefined)}>{t("Back")}</button><button type="button" className="btn" onClick={() => window.print()}>{t("Print or save as PDF")}</button></div><LetterSheet x={letter} /></div>;
  const docs = (c.letters?.length ?? 0) + c.files.length;
  return <div className="st-wrap st-page">
    <nav className="st-back" aria-label={t("Back")}><Link href={back.href} onClick={back.onClick}>{back.label}</Link></nav>
    <header className="st-ph"><div><h1>{tx(c.title)}</h1><p className="st-no">{t("Case no.")} {c.number}</p></div>{actions && <div className="st-acts">{actions}</div>}</header>
    {above}
    <div className={"st-now " + now.tone} role="status"><Icon name={now.tone === "todo" ? "bell" : now.tone === "over" ? "check" : now.tone === "stop" ? "close" : "clock"} size={26} /><div><b>{now.head}</b>{now.more && <span>{now.more}</span>}</div></div>
    <Err e={e} />{msg && <div className="ok" role="status">{msg}</div>}
    {c.steps.map((s) => <Step key={s.id} s={s} c={c} door={door} onSent={(d) => { set(d); setMsg(t("Sent. Thank you.")); window.scrollTo(0, 0); }} />)}
    <div className="st-two"><div>
      {!!c.stages?.length && <section><h2>{t("Stages")}</h2><ol className="st-way">{c.stages.filter((s) => s.state === "done" || s.state === "current" || (s.state === "upcoming" && s.kind === "primary")).map((s) => <li key={s.key} className={s.state} aria-current={s.state === "current" ? "step" : undefined}>
        <i aria-hidden /><div><b>{stageLabel(s)}</b><span>{s.state === "done" ? date(s.left ?? s.entered) : s.state === "current" ? <>{t("Here now")}{s.entered && <>, {t("since")} {date(s.entered)}</>}</> : t("Still to come")}</span></div></li>)}</ol></section>}
      <section><h2>{t("Documents for you")}</h2>
        {docs ? <ul className="st-docs">{c.letters?.map((x) => <li key={x.id}><Icon name="page" /><div><button type="button" className="link" onClick={() => { setSheet(x.id); window.scrollTo(0, 0); }}>{x.name}</button><span>{x.no}, {date(x.at)}</span></div></li>)}
          {c.files.map((f) => <li key={f.id}><Icon name="page" /><div><button type="button" className="link" onClick={() => door.file(f.id).catch(fail)}>{f.name}</button><span>{fileSize(f.size)}, {date(f.at)}</span></div></li>)}</ul>
          : <p className="st-quiet">{t("Letters and files the office gives you stand here.")}</p>}</section>
      {c.talk && <PublicTalk c={c} upload={door.upload} onFile={(id) => door.file(id).catch(fail)} onSay={(text, files) => act("talk", { text, files })} />}
    </div>
    <aside className="st-side">
      <section><h2>{t("Facts")}</h2><dl className="st-dl"><dt>{t("Received")}</dt><dd>{dt(c.at)}</dd>{c.from !== c.at && <><dt>{t("Counts from")}</dt><dd>{dt(c.from)}</dd></>}
        {c.closed ? <><dt>{t("Closed")}</dt><dd>{dt(c.closed)}</dd></> : c.due && <><dt>{t("Answer by")}</dt><dd>{date(c.due)}</dd></>}</dl></section>
      <Personal c={c} act={act} onFail={fail} onDone={setMsg} />
    </aside></div>
  </div>;
}

/** The consents of this request, and the rights over what it holds. */
function Personal({ c, act, onFail, onDone }: { c: PublicCase; act: Door["act"]; onFail: (x: Error) => void; onDone: (m: string) => void }) {
  const [ask, setAsk] = useState<{ kind: string; text: string }>(), dlg = useDialog();
  const change = async (x: PublicCase["consents"][number]) => {
    if (x.given && !(await dlg.confirm(t("Take your consent back?"), { ok: t("Take it back"), danger: x.then === "erase" }))) return;
    act("consent", { purpose: x.purpose, given: !x.given }).then(() => onDone(t("Saved"))).catch(onFail);
  };
  return <section>{dlg.node}<h2>{t("My personal data")}</h2>
    {c.consents.map((x) => <div key={x.purpose} className="st-cons"><Toggle label={tx(x.name) || x.purpose} on={x.given} set={() => change(x)} /><p>{x.text}</p></div>)}
    {c.matters.map((m) => <div key={m.id} className="st-cons"><b>{t(kindText(m.kind))}</b><p>{m.text}</p>{(m.steps ?? []).map((x, i) => <p key={i} className="pv-a">{x.text} <small>{date(x.at)}</small></p>)}<small>{m.state === "open" ? `${t("Answer by")} ${date(m.dueAt)}` : t(m.state === "done" ? "Done" : "Refused")}</small></div>)}
    {ask ? <form className="st-form" onSubmit={(x) => { x.preventDefault(); act("ask", ask).then(() => { setAsk(undefined); onDone(t("Sent. You get an answer within 30 days.")); }).catch(onFail); }}>
      <Field label={t("What do you ask for?")}><Dropdown options={FOR.map(([value, l]) => ({ value, label: t(l) }))} value={ask.kind} onChange={(v) => v && setAsk({ ...ask, kind: v })} /></Field>
      <Field label={t("In a few words")}><textarea rows={3} required value={ask.text} onChange={(x) => setAsk({ ...ask, text: x.target.value })} /></Field>
      <div className="st-acts"><button className="btn">{t("Send")}</button><button type="button" className="btn-o" onClick={() => setAsk(undefined)}>{t("Cancel")}</button></div></form>
      : <button type="button" className="link" onClick={() => setAsk({ kind: "access", text: "" })}>{t("Use my rights over my data")}</button>}
  </section>;
}

/** What the office waits for: its question, and the form to answer it. */
function Step({ s, c, door, onSent }: { s: PublicStep; c: PublicCase; door: Door; onSent: (d: PublicCase) => void }) {
  const [old] = useState(() => kept(stepDraft(s.id))); // typed before a letter was opened or the page was loaded again
  const ctx = useMemo(() => ({
    purposes: s.purposes, limits: c.limits, upload: door.upload, submit: "Send to the office",
    draft: (data: Record<string, unknown>) => keep(stepDraft(s.id), "", data, Date.now()), tick: (point: string, done: boolean) => door.tick(s.id, point, done),
    send: (data: Record<string, unknown>) => door.act("send", { work: s.id, data }).then((d) => { keep(stepDraft(s.id), "", null, 0); onSent(d); }),
  }), [s.id]); // eslint-disable-line react-hooks/exhaustive-deps
  return <section className="st-task"><h2>{s.name}</h2>{s.due && <p>{t("Please answer by")} <b>{date(s.due)}</b></p>}{s.note && !repeats(s.note, s.points ?? []) && <div className="warn"><b>{t("What must be changed")}</b>: {s.note}</div>}
    <Outside.Provider value={ctx}><TaskForm work={{ id: s.id, name: s.name, assignee: "", status: "open", draft: old?.data, draftAt: old ? new Date(old.at).toISOString() : undefined } as unknown as Work} form={{ key: "public", name: s.name, schema: s.schema } as Form} vars={s.data} points={s.points} me="" onDone={() => {}} /></Outside.Provider></section>;
}
