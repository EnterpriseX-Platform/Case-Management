"use client";
// What an assessor asks for: what the system sees, what the organisation
// says, and the list of the standard it is assessed against.
import { useMemo, useRef, useState } from "react";
import { api } from "@/lib/api";
import { date } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import Link from "@/components/TLink";
import DateInput from "@lowcode/ui/DateInput";
import Dropdown from "@lowcode/ui/Dropdown";
import Modal from "@lowcode/ui/Modal";
import { Err, Field, Page } from "@/components/ui";
import { Text, tx } from "@lowcode/core/text";

type Answer = { key: string; state: string; note?: string; where?: string; check?: string; again?: string; by?: string; at?: string };
type Line = { key: string; topic?: Text; name: Text; found?: "ok" | "look" | "off"; facts?: Text; link?: string; standard?: string; no?: string; answer?: Answer };
type Set_ = { at: string; found: Line[]; said: Line[]; own: Line[]; people: Record<string, string>; edit: boolean };

const FOUND = { ok: "Ready", look: "Needs a look", off: "Not in use" };
const STATE: Record<string, string> = { done: "Done", partly: "Partly", no: "Not yet", na: "Does not apply" };
const TABS = [["found", "Seen by the system"], ["said", "Confirmed by people"], ["own", "Our own list"]] as const;

export default function EvidencePage() {
  const { data: d, error, reload } = useLoad(() => api.get<Set_>("/api/evidence"));
  const [tab, setTab] = useState<"found" | "said" | "own">("found");
  const [ed, setEd] = useState<{ line: Line; a: Answer }>();
  const [open, setOpen] = useState(false); // only what is left to do
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const [busy, setBusy] = useState(false);
  const file = useRef<HTMLInputElement>(null);
  const today = new Date().toLocaleDateString("sv-SE");
  const left = (l: Line) => l.found ? l.found === "look" : !l.answer?.state || l.answer.state === "partly" || l.answer.state === "no" || (!!l.answer.again && l.answer.again <= today);
  const lines = useMemo(() => (d ? d[tab].filter((l) => !open || left(l)) : []), [d, tab, open]); // eslint-disable-line react-hooks/exhaustive-deps
  if (!d) return <Err e={error} />;
  const run = async (f: () => Promise<void>) => { setBusy(true); setE(undefined); setMsg(undefined); try { await f(); } catch (x: any) { setE(x.message); } finally { setBusy(false); } };
  const read = (f?: File) => f && run(async () => {
    const r = await api.upload<{ rows: number }>(`/api/evidence/list?name=${encodeURIComponent(f.name)}`, f);
    setMsg(`${t("Lines read")}: ${r.rows}`); await reload();
  });
  const said = (a?: Answer) => a?.state ? <><b>{t(STATE[a.state])}</b>{a.again && <span className={"small " + (a.again <= today ? "late-t" : "muted")}>, {t("look again")} {date(a.again)}</span>}
    {a.note && <div className="small">{a.note}</div>}{a.where && <div className="small muted">{t("Kept at")} {a.where}</div>}
    <div className="small muted">{d.people[a.by!] ?? a.by}, {date(a.at)}</div></> : <span className="muted">{t("Not answered")}</span>;
  const seen = (l: Line) => l.found && <><span className={"ev-s s-" + l.found}>{t(FOUND[l.found])}</span> <span className="small">{tx(l.facts)}</span>{l.link && <> <Link className="small" href={l.link}>{t("Open")}</Link></>}</>;
  const edit = (line: Line) => setEd({ line, a: { ...line.answer, key: line.key, state: line.answer?.state ?? "" } });
  const groups = [...new Set(lines.map((l) => (tab === "own" ? l.standard! : tx(l.topic))))];
  return (
    <Page title={t("Evidence for assessments")} actions={<>{msg && <span className="small th-ok" role="status">{msg}</span>}
      <button className="btn" disabled={busy} onClick={() => run(() => api.download("/api/evidence/export"))}>{t("Export to Excel")}</button></>}>
      <Err e={e ?? error} />
      <p className="muted">{t("The system says what it finds. Whether a standard is met is for the assessor to say.")}</p>
      <div className="tabs">{TABS.map(([k, l]) => <button key={k} className={tab === k ? "on" : ""} onClick={() => setTab(k)}>{t(l)} <span className="muted">{d[k].filter(left).length || ""}</span></button>)}</div>
      <div className="ev-bar"><label className="chk"><input type="checkbox" checked={open} onChange={(x) => setOpen(x.target.checked)} /> {t("Only what is left to do")}</label>
        {tab === "own" && d.edit && <><input ref={file} type="file" hidden accept=".csv,.xlsx" onChange={(x) => { read(x.target.files?.[0]); x.target.value = ""; }} />
          <button className="btn-s" disabled={busy} onClick={() => file.current?.click()}>{t(d.own.length ? "Read the list in again" : "Read a list in")}</button></>}</div>
      {tab === "own" && !d.own.length && <p className="muted">{t("Read in the checklist of your standard as Excel or CSV: standard, number and question in each row. Each line can then be answered here, or by what the system finds.")}</p>}
      {groups.map((g) => <section key={g} className="ev-g"><h3>{g}</h3>
        {lines.filter((l) => (tab === "own" ? l.standard : tx(l.topic)) === g).map((l) => (
          <div key={l.key} className="ev-l">
            <div>{l.no && <span className="mono">{l.no}</span>} {tx(l.name)}</div>
            <div>{seen(l)}{tab !== "found" && <div>{said(l.answer)}</div>}</div>
            {tab !== "found" && d.edit && <button className="btn-s" aria-label={`${t("Answer")}: ${tx(l.name)}`} onClick={() => edit(l)}>{t("Answer")}</button>}
          </div>))}
      </section>)}
      {!lines.length && (open || tab !== "own") && <p className="muted">{t("Nothing left to do.")}</p>}
      {ed && <Modal sheet title={tx(ed.line.name)} onClose={() => setEd(undefined)} footer={<>
        <button className="btn-o" onClick={() => setEd(undefined)}>{t("Cancel")}</button>
        <button className="btn" disabled={busy} onClick={() => run(async () => { await api.put("/api/evidence", ed.a); setEd(undefined); await reload(); })}>{t("Save")}</button></>}>
        <Err e={e} />
        <div className="seg">{Object.entries(STATE).map(([k, l]) => <button key={k} aria-pressed={ed.a.state === k} className={ed.a.state === k ? "on" : ""} onClick={() => setEd({ ...ed, a: { ...ed.a, state: k } })}>{t(l)}</button>)}</div>
        <Field label={t("How it is done")}><textarea rows={3} value={ed.a.note ?? ""} onChange={(x) => setEd({ ...ed, a: { ...ed.a, note: x.target.value } })} /></Field>
        <Field label={t("Where the paper is kept")}><input value={ed.a.where ?? ""} onChange={(x) => setEd({ ...ed, a: { ...ed.a, where: x.target.value } })} /></Field>
        {tab === "own" && <Field label={t("Answered by what the system finds")}><Dropdown options={d.found.map((f) => ({ value: f.key, label: tx(f.name) }))} value={ed.a.check} placeholder={t("Nothing")} onChange={(check) => setEd({ ...ed, a: { ...ed.a, check } })} /></Field>}
        <Field label={t("Look again on")}><DateInput value={ed.a.again ?? ""} onChange={(again) => setEd({ ...ed, a: { ...ed.a, again: again ?? "" } })} /></Field>
      </Modal>}
    </Page>
  );
}
