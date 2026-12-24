"use client";
// The work of whoever looks after personal data: what people ask and
// breaches first (they have a time limit), then the registers.
import { useEffect, useState } from "react";
import { api, ProcessDef, UserProfile } from "@/lib/api";
import { AppNotice, tx } from "@/lib/app";
import { date, dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { BASES, Destruction, kindText, Matter, Purpose, purposesChanged } from "@/lib/privacy";
import { identKey } from "@lowcode/core/keys";
import { useLoad } from "@lowcode/core/useLoad";
import { has, useSession } from "@/lib/useSession";
import Dropdown from "@lowcode/ui/Dropdown";
import { Toggle } from "@lowcode/ui/Toggle";
import Modal from "@lowcode/ui/Modal";
import { RichEdit } from "@lowcode/ui/RichText";
import { part, withPart } from "@/lib/app";
import { useDialog } from "@lowcode/ui/useDialog";
import Nothing from "@/components/Nothing";
import { Err, Field, Page } from "@/components/ui";
import Technical, { wrongKey } from "../../Technical";

const TABS = [["requests", "Requests and breaches"], ["purposes", "Purposes"], ["notice", "Privacy notice"], ["register", "Record of processing"], ["keep", "Keeping and destroying"]] as const;
type Tab = (typeof TABS)[number][0];

export default function Privacy() {
  const [tab, setTab] = useState<Tab>("requests");
  useEffect(() => { const x = new URLSearchParams(location.search).get("tab"); if (TABS.some(([k]) => k === x)) setTab(x as Tab); }, []);
  const go = (k: Tab) => { setTab(k); history.replaceState(null, "", `?tab=${k}`); };
  return <Page title={t("Personal data")}>
    <div className="tabs">{TABS.map(([k, l]) => <button key={k} className={tab === k ? "on" : ""} onClick={() => go(k)}>{t(l)}</button>)}</div>
    {tab === "requests" ? <Requests /> : tab === "purposes" ? <Purposes /> : tab === "notice" ? <Notice /> : tab === "register" ? <Register /> : <Keep />}
  </Page>;
}

const useNames = () => { const { data } = useLoad(() => api.get<UserProfile[]>("/api/users").catch(() => [])); return (u?: string) => data?.find((x) => x.id === u)?.name || u || ""; };

// ---- requests and breaches

function left(m: Matter) {
  const h = (Date.parse(m.dueAt) - Date.now()) / 36e5;
  return h < 0 ? t("Late") : h < 72 ? `${Math.ceil(h)} ${t("hours left")}` : `${Math.ceil(h / 24)} ${t("days left")}`;
}

function Requests() {
  const { data, error, reload } = useLoad(() => api.get<Matter[]>("/api/privacy/requests"));
  const [sel, setSel] = useState<string>();
  const [breach, setBreach] = useState<{ text: string; risk: string; people: string }>();
  const [e, setE] = useState<string>();
  const name = useNames();
  const m = data?.find((x) => x.id === sel) ?? data?.[0];
  const report = () => api.post<Matter>("/api/privacy/breaches", { ...breach, people: Number(breach?.people) || 0 }).then((x) => { setBreach(undefined); setSel(x.id); setE(undefined); reload(); }).catch((x) => setE(x.message));
  return <>
    <Err e={error ?? e} />
    <div className="bar pv-bar"><button className="btn-o" onClick={() => setBreach({ text: "", risk: "", people: "" })}>{t("Report a breach")}</button></div>
    {breach && <Modal title={t("Report a breach")} onClose={() => setBreach(undefined)} footer={<button className="btn" disabled={!breach.text.trim()} onClick={report}>{t("Report")}</button>}>
      <p className="small muted">{t("The PDPC has to know within 72 hours when people may be at risk.")}</p>
      <Field label={t("What happened")}><textarea rows={4} autoFocus value={breach.text} onChange={(x) => setBreach({ ...breach, text: x.target.value })} /></Field>
      <div className="row2"><Field label={t("Risk for the people concerned")}><Risk v={breach.risk} set={(risk) => setBreach({ ...breach, risk })} /></Field>
        <Field label={t("About how many people")}><input inputMode="numeric" value={breach.people} onChange={(x) => setBreach({ ...breach, people: x.target.value.replace(/\D/g, "") })} /></Field></div>
    </Modal>}
    {data && !data.length ? <Nothing title={t("No request and no breach")}>{t("When somebody asks to see, correct or delete their data, or a breach is told, it stands here with the days left to answer.")}</Nothing> : m && <div className="md2">
      <div className="md-list"><ul>{data!.map((x) => <li key={x.id} className={x.id === m.id ? "on" : ""}><button type="button" aria-current={x.id === m.id || undefined} onClick={() => setSel(x.id)}>
        <span className="md-n"><b>{t(kindText(x.kind))}</b><br /><span className="small">{x.text.slice(0, 80)}</span></span>
        <span className={"md-t" + (x.state === "open" && Date.parse(x.dueAt) - Date.now() < 864e5 * (x.kind === "breach" ? 1 : 5) ? " late-t" : "")}>{x.state === "open" ? left(x) : t(x.state === "done" ? "Done" : "Refused")}</span></button></li>)}</ul></div>
      <MatterView key={m.id} m={m} name={name} onDone={reload} />
    </div>}
  </>;
}

const RISKS: [string, string][] = [["none", "No risk"], ["some", "Some risk"], ["high", "High risk"]];
const Risk = ({ v, set }: { v: string; set: (v: string) => void }) => <Dropdown options={RISKS.map(([value, l]) => ({ value, label: t(l) }))} value={v} placeholder={t("Not known yet")} onChange={set} />;

function MatterView({ m, name, onDone }: { m: Matter; name: (u?: string) => string; onDone: () => void }) {
  const [text, setText] = useState("");
  const [tell, setTell] = useState(false);
  const [risk, setRisk] = useState(m.risk ?? "");
  const [did, setDid] = useState({ reported: false, told: false });
  const [e, setE] = useState<string>();
  const breach = m.kind === "breach";
  const send = (state = "") => api.post(`/api/privacy/requests/${m.id}`, { text, open: tell, state, risk, ...did }).then(() => { setText(""); setE(undefined); onDone(); }).catch((x) => setE(x.message));
  return <aside className="md-side pv-m">
    <h3>{t(kindText(m.kind))}</h3>
    <p className="small muted">{name(m.user)}, {dt(m.at)}, {t("due")} {dt(m.dueAt)}{m.app && <>, {tx(m.appName) || t("An app that is gone")}</>}</p>
    <p>{m.text}</p>
    {breach && <p className="small">{[m.risk && t(RISKS.find(([k]) => k === m.risk)?.[1] ?? ""), m.people ? `${m.people} ${t("people")}` : "", m.reported ? `${t("Reported to the PDPC")} ${dt(m.reported)}` : "", m.told ? `${t("People told")} ${dt(m.told)}` : ""].filter(Boolean).join(", ")}</p>}
    {(m.steps ?? []).map((x, i) => <div key={i} className="pv-a"><span>{x.text}</span><span className="small muted"> {name(x.by)}, {dt(x.at)}{!breach && !x.open && <>, {t("inner note")}</>}</span></div>)}
    {m.state === "open" && <>
      <Err e={e} />
      <Field label={t(breach ? "What was done" : "Answer or note")}><textarea rows={3} value={text} onChange={(x) => setText(x.target.value)} /></Field>
      {breach ? <><Field label={t("Risk for the people concerned")}><Risk v={risk} set={setRisk} /></Field>
        {!m.reported && <Toggle label={t("Reported to the PDPC")} on={did.reported} set={(v) => setDid({ ...did, reported: v })} />}
        {!m.told && <Toggle label={t("The people concerned were told")} on={did.told} set={(v) => setDid({ ...did, told: v })} />}</>
        : <Toggle label={t("The person may read this")} on={tell} set={setTell} />}
      <div className="bar"><button className="btn" disabled={!text.trim()} onClick={() => send()}>{t("Save")}</button>
        <button className="btn-o" disabled={!text.trim()} onClick={() => send("done")}>{t(breach ? "Close" : "Answer and close")}</button>
        {!breach && <button className="btn-o danger" disabled={!text.trim()} onClick={() => send("refused")}>{t("Refuse")}</button>}</div>
    </>}
  </aside>;
}

// ---- purposes

function Purposes() {
  const { data, error, reload } = useLoad(() => api.get<Purpose[]>("/api/purposes"));
  const [p, setP] = useState<Purpose & { fresh?: boolean }>();
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const cur = p ?? data?.[0], fresh = !!p?.fresh, [typed, setTyped] = useState<string>();
  const taken = (data ?? []).map((x) => x.key), key = !fresh ? cur?.key ?? "" : typed ?? identKey(part(cur!.name, "en") || part(cur!.name, "th"), "purpose", taken);
  const set = (x: Partial<Purpose>) => { setMsg(undefined); setP({ ...cur!, ...x }); };
  const save = () => api.put<Purpose>(`/api/purposes/${key}`, { ...cur, key, fresh: undefined }).then((x) => { setP(x); setE(undefined); setMsg(t("Saved")); purposesChanged(); reload(); }).catch((x) => setE(x.message));
  const add = () => { setMsg(undefined); setTyped(undefined); setP({ key: "", name: "", text: "", basis: "public", no: 0, at: "", fresh: true }); };
  const line = (k: "name", l: string) => <div className="row2"><Field label={`${t(l)} (ไทย)`}><input value={part(cur![k], "th")} onChange={(x) => set({ [k]: withPart(cur![k], "th", x.target.value) })} /></Field>
    <Field label={`${t(l)} (English)`}><input value={part(cur![k], "en")} onChange={(x) => set({ [k]: withPart(cur![k], "en", x.target.value) })} /></Field></div>;
  return <><Err e={error ?? e} />
    <div className="md2">
      <div className="md-list"><div className="md-bar"><span className="small muted">{t("Why personal data is used. Fields and questions for consent point here.")}</span><button className="btn-s" onClick={add}>+ {t("Add")}</button></div>
        <ul>{(data ?? []).map((x) => <li key={x.key} className={x.key === cur?.key ? "on" : ""}><button type="button" onClick={() => { setMsg(undefined); setP(x); }}><span className="md-n">{tx(x.name)}</span><span className="md-t">{t(BASES.find(([k]) => k === x.basis)?.[1] ?? x.basis)}</span></button></li>)}
          {p?.fresh && <li className="on"><button type="button"><span className="md-n">{tx(p.name) || <i>{t("New purpose")}</i>}</span></button></li>}</ul></div>
      {cur ? <aside className="md-side pv-m">
        {line("name", "Name")}
        <Field label={t("Legal basis")}><Dropdown options={BASES.map(([value, l]) => ({ value, label: t(l) }))} value={cur.basis} onChange={(basis) => set({ basis, onWithdraw: basis === "consent" ? cur.onWithdraw || "hide" : undefined })} /></Field>
        {cur.basis === "consent" ? <>
          <Field label={`${t("What the person agrees to")} (ไทย)`}><textarea rows={3} value={part(cur.text, "th")} onChange={(x) => set({ text: withPart(cur.text, "th", x.target.value) })} /></Field>
          <Field label={`${t("What the person agrees to")} (English)`}><textarea rows={2} value={part(cur.text, "en")} onChange={(x) => set({ text: withPart(cur.text, "en", x.target.value) })} /></Field>
          <Field label={t("When the consent is taken back")}><Dropdown options={[{ value: "hide", label: t("Put the values away until it is given again") }, { value: "erase", label: t("Erase the values") }, { value: "ask", label: t("The officer decides") }]} value={cur.onWithdraw} onChange={(v) => set({ onWithdraw: v })} /></Field></>
          : <Field label={t("Law or article")}><input value={cur.law ?? ""} onChange={(x) => set({ law: x.target.value })} /></Field>}
        <Field label={t("Who else receives it")}><input value={cur.recipients ?? ""} onChange={(x) => set({ recipients: x.target.value })} /></Field>
        <div className="row2"><Field label={t("Sent abroad")}><input value={cur.abroad ?? ""} placeholder={t("No")} onChange={(x) => set({ abroad: x.target.value })} /></Field>
          <Field label={t("Kept for")}><input value={cur.keep ?? ""} onChange={(x) => set({ keep: x.target.value })} /></Field></div>
        <Toggle label={t("Not used for new forms")} on={!!cur.off} set={(off) => set({ off })} />
        {fresh && <Technical value={key} taken={taken} onChange={setTyped} />}
        <div className="bar"><button className="btn" disabled={!key || (fresh && !!wrongKey(key, taken))} onClick={save}>{t("Save")}</button>{msg && <span className="ok-t small">{msg}</span>}{cur.no > 1 && <span className="small muted">{t("Wording")} {cur.no}</span>}</div>
      </aside> : data && <aside className="md-side"><p className="muted">{t("Add the first purpose.")}</p></aside>}
    </div></>;
}

// ---- notice of the organisation

function Notice() {
  const [n, setN] = useState<AppNotice>();
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  useEffect(() => { api.get<{ notice: AppNotice | null }>("/api/privacy/notice").then((x) => setN(x.notice ?? { title: "", body: "" })).catch((x) => setE(x.message)); }, []);
  if (!n) return <Err e={e} />;
  const set = (x: Partial<AppNotice>) => { setMsg(undefined); setN({ ...n, ...x }); };
  const save = () => api.put("/api/privacy/notice", n).then(() => { setE(undefined); setMsg(t("Saved. Everybody is asked to read it once.")); }).catch((x) => setE(x.message));
  return <><Err e={e} />{msg && <div className="ok">{msg}</div>}
    <p className="small muted">{t("Used outside apps. Each app has its own notice in its settings. After a change everybody reads it again.")}</p>
    <div className="pv2">{(["th", "en"] as const).map((l) => <section key={l} className="card"><Field label={`${t("Title")} (${l === "th" ? "ไทย" : "English"})`}><input value={part(n.title, l)} onChange={(x) => set({ title: withPart(n.title, l, x.target.value) })} /></Field>
      <RichEdit label={`${t("Text")} (${l === "th" ? "ไทย" : "English"})`} value={part(n.body, l)} onChange={(v) => set({ body: withPart(n.body, l, v) })} /></section>)}</div>
    <div className="bar mt"><button className="btn" onClick={save}>{t("Save")}</button></div></>;
}

// ---- record of processing

function Register() {
  const { data, error } = useLoad(() => api.get<{ columns: string[]; rows: unknown[][] }>("/api/privacy/register"));
  const [e, setE] = useState<string>();
  const show = [0, 1, 2, 3, 5, 6, 10];
  const word = (c: number, v: unknown) => (c === 3 ? t(BASES.find(([k]) => k === v)?.[1] ?? String(v ?? "")) : c === 10 ? String(v ?? "").replace(/^(\d+) years after closing$/, (_, n) => `${n} ${t("years after closing")}`) : String(v ?? ""));
  return <><Err e={error ?? e} />
    <div className="bar pv-bar"><span className="small muted">{t("Made from the fields marked as personal in the apps that run now.")}</span><button className="btn-o" onClick={() => api.download("/api/privacy/register?format=xlsx").catch((x) => setE(x.message))}>{t("Export Excel")}</button></div>
    {data && !data.rows.length ? <Nothing title={t("No field is marked as personal yet")}>{t("Mark them under Case data in the Studio.")}</Nothing> : data && <div className="tbl-fit"><table className="tbl st"><thead><tr>{show.map((i) => <th key={i}>{t(data.columns[i])}</th>)}</tr></thead>
      <tbody>{data.rows.map((r, i) => <tr key={i}>{show.map((c) => <td key={c}>{word(c, r[c]) || "-"}</td>)}</tr>)}</tbody></table></div>}</>;
}

// ---- keeping and destroying

type Kept = Record<string, { years: number; law?: string }>;
function Keep() {
  const s = useSession();
  const admin = has(s, "cm:admin");
  const { data: ps } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const { data: kept, error, reload } = useLoad(() => api.get<Kept>("/api/privacy/retention"));
  const { data: ds, reload: again } = useLoad(() => api.get<Destruction[]>("/api/privacy/destructions"));
  const [edit, setEdit] = useState<{ key: string; name: string; years: string; law: string }>();
  const [due, setDue] = useState<{ key: string; name: string; n: number }>();
  const [e, setE] = useState<string>();
  const [open, setOpen] = useState<string>();
  const dlg = useDialog();
  const name = useNames();
  const run = (p: Promise<unknown>) => p.then(() => { setE(undefined); reload(); again(); }).catch((x) => setE(x.message));
  const wait = (ds ?? []).filter((d) => d.status === "asked" || d.status === "running");
  const look = (p: ProcessDef) => api.get<unknown[]>(`/api/privacy/due/${p.key}`).then((x) => { setE(undefined); setDue({ key: p.key, name: p.name, n: (x ?? []).length }); }).catch((x) => setE(x.message));
  const decide = async (d: Destruction, approve: boolean) => {
    if (approve) { if (await dlg.confirm(t("Destroy the data of these cases?"), { danger: true, ok: t("Destroy"), body: <p>{(d.cases ?? []).length} {t("cases")}: {t("values, files and texts are gone for good. The number, the dates and this record stay.")}</p> })) run(api.post(`/api/privacy/destructions/${d.id}`, { approve })); return; }
    const why = await dlg.prompt(t("Refuse the list"), t("Reason"), "", { ok: t("Refuse") });
    if (why) run(api.post(`/api/privacy/destructions/${d.id}`, { approve, answer: why }));
  };
  const STATE: Record<string, string> = { done: "destroyed", held: "kept: legal hold", changed: "kept: worked on again", failed: "failed" };
  const states = (d: Destruction) => { const n: Record<string, number> = {}; for (const c of d.cases ?? []) n[c.state || "waiting"] = (n[c.state || "waiting"] ?? 0) + 1; return Object.entries(n).map(([k, v]) => `${v} ${t(STATE[k] ?? k)}`).join(", "); };
  return <>{dlg.node}<Err e={error ?? e} />
    {wait.map((d) => <section key={d.id} className="card pv-w"><div><b>{(d.cases ?? []).length} {t("cases")}, {ps?.find((p) => p.key === d.process)?.name ?? t("Single cases")}</b><p>{d.reason}</p><span className="small muted">{t("Asked by")} {name(d.askedBy)}, {dt(d.askedAt)}</span></div>
      <div className="bar">{d.askedBy === s?.id ? <span className="small muted">{t("Somebody else has to approve")}</span> : <button className="btn danger-fill" onClick={() => decide(d, true)}>{t("Approve and destroy")}</button>}<button className="btn-o" onClick={() => decide(d, false)}>{t(d.askedBy === s?.id ? "Take back" : "Refuse")}</button></div></section>)}
    <h3>{t("How long closed cases are kept")}</h3>
    <div className="tbl-fit"><table className="tbl st"><thead><tr><th>{t("Micro app")}</th><th>{t("Kept for")}</th><th>{t("Law or rule")}</th><th /></tr></thead>
      <tbody>{(ps ?? []).map((p) => { const k = kept?.[p.key]; return <tr key={p.key}><td>{p.name}</td><td>{k ? `${k.years} ${t("years")}` : <span className="muted">{t("No limit set")}</span>}</td><td>{k?.law}</td>
        <td className="r nw">{k && <button className="link" onClick={() => look(p)}>{t("What is due")}</button>}{admin && <button className="link" onClick={() => setEdit({ key: p.key, name: p.name, years: String(k?.years ?? ""), law: k?.law ?? "" })}>{t("Edit")}</button>}</td></tr>; })}</tbody></table></div>
    {edit && <Modal sheet title={edit.name} onClose={() => setEdit(undefined)} footer={<button className="btn" onClick={() => run(api.put(`/api/privacy/retention/${edit.key}`, { years: Number(edit.years) || 0, law: edit.law })).then(() => setEdit(undefined))}>{t("Save")}</button>}>
      <Field label={t("Years after the case was closed")} hint={t("Empty: kept until somebody decides otherwise")}><input inputMode="numeric" autoFocus value={edit.years} onChange={(x) => setEdit({ ...edit, years: x.target.value.replace(/\D/g, "") })} /></Field>
      <Field label={t("Law or rule")}><input value={edit.law} onChange={(x) => setEdit({ ...edit, law: x.target.value })} /></Field></Modal>}
    {due && <Modal title={due.name} onClose={() => setDue(undefined)} footer={due.n > 0 ? <button className="btn" onClick={async () => { const d = due; setDue(undefined); const why = await dlg.prompt(t("Ask to destroy"), t("Reason"), t("The time they have to be kept is over")); if (why) run(api.post("/api/privacy/destructions", { process: d.key, reason: why })); }}>{t("Ask to destroy")}</button> : undefined}>
      <p>{due.n ? `${due.n} ${t("cases are past their time. A second person has to approve before anything is destroyed.")}` : t("No case is past its time.")}</p></Modal>}
    <h3 className="mt">{t("Register of destruction")}</h3>
    {(ds ?? []).filter((d) => d.status === "done" || d.status === "refused").length ? <div className="tbl-fit"><table className="tbl st"><thead><tr><th>{t("Decided")}</th><th>{t("Reason")}</th><th>{t("Asked by")}</th><th>{t("Decided by")}</th><th>{t("Result")}</th></tr></thead>
      <tbody>{(ds ?? []).filter((d) => d.status === "done" || d.status === "refused").map((d) => <tr key={d.id}><td className="nw">{date(d.decidedAt)}</td><td>{d.reason}{open === d.id && <div className="small muted">{(d.cases ?? []).map((c) => c.number).join(", ")}</div>}</td><td>{name(d.askedBy)}</td><td>{name(d.decidedBy)}</td>
        <td>{d.status === "refused" ? `${t("Refused")}${d.answer ? `: ${d.answer}` : ""}` : states(d)} <button className="link" onClick={() => setOpen(open === d.id ? undefined : d.id)}>{t("Cases")}</button></td></tr>)}</tbody></table></div> : <p className="muted">{t("Nothing was destroyed yet.")}</p>}
  </>;
}
