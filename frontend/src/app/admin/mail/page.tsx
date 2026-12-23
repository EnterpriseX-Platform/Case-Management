"use client";
// Who the organisation's e-mails come from, and what each kind says.
import { useEffect, useRef, useState } from "react";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import type { Text } from "@lowcode/core/text";
import { useTheme } from "@lowcode/look/theme";
import { MailLog, TestMode } from "@/components/MailLog";
import { Err, Field, Page } from "@/components/ui";

type Words = { off?: boolean; subject?: Text; body?: Text };
type Kind = { key: string; name: string; public?: boolean; always?: boolean; fields: string[]; subject: Text; body: Text };
type Settings = { fromName?: string; from?: string; replyTo?: string; testTo?: string; kinds?: Record<string, Words> };
type Mail = Settings & { list: Kind[]; ready: boolean; sender: string; domains?: string[]; org: string };

const FIELD: Record<string, string> = { title: "What it is about", link: "Link to open", name: "Name of the person", org: "Name of the organisation", number: "Case number", code: "Tracking code" };
const both = (x?: Text) => (typeof x === "string" || !x ? { th: x ?? "", en: "" } : { th: x.th ?? "", en: x.en ?? "" });

export default function MailPage() {
  const look = useTheme();
  const [d, setD] = useState<Mail>();
  const [at, setAt] = useState("assigned");
  const [lang, setLang] = useState<"th" | "en">("th");
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const [dirty, setDirty] = useState(false);
  const [tab, setTab] = useState<"set" | "log">("set");
  const last = useRef<{ el: HTMLInputElement | HTMLTextAreaElement; part: "subject" | "body" }>(undefined);
  useEffect(() => { api.get<Mail>("/api/mail").then(setD).catch((x) => setE(x.message)); }, []);
  if (!d) return <Err e={e} />;
  const change = (p: Settings) => { setD({ ...d, ...p }); setDirty(true); setMsg(undefined); };
  const k = d.list.find((x) => x.key === at)!;
  const own = d.kinds?.[at] ?? {};
  const l = k.public ? lang : "th";
  const raw = (part: "subject" | "body") => both(own[part])[l] || both(k[part])[l];
  // the places for data are shown by their names, not by their keys
  const text = (part: "subject" | "body") => raw(part).replace(/\{\{(\w+)\}\}/g, (m, f) => (FIELD[f] ? `{{${t(FIELD[f])}}}` : m));
  const keyed = (v: string) => v.replace(/\{\{([^{}]*)\}\}/g, (m, x) => { const f = k.fields.find((y) => t(FIELD[y]) === x.trim()); return f ? `{{${f}}}` : m; });
  const put = (p: Words) => change({ kinds: { ...d.kinds, [at]: { ...own, ...p } } });
  const write = (part: "subject" | "body", shown: string) => { const v = keyed(shown); put({ [part]: { ...both(own[part]), [l]: v === both(k[part])[l] ? "" : v } }); };
  const insert = (f: string) => {
    const x = last.current, el = x?.el, part = x?.part ?? "body", cur = text(part);
    const i = el?.isConnected ? el.selectionStart ?? cur.length : cur.length, j = el?.isConnected ? el.selectionEnd ?? i : i;
    const put = `{{${t(FIELD[f])}}}`;
    write(part, cur.slice(0, i) + put + cur.slice(j));
    requestAnimationFrame(() => { el?.focus(); el?.setSelectionRange(i + put.length, i + put.length); });
  };
  const sample: Record<string, string> = { title: "CASE-0001, " + t("Check the documents"), number: "CASE-0001", code: "XXXX-XXXX", name: t("Somchai"), org: d.org, link: `${location.origin}/…` };
  const filled = (s: string) => s.replace(/\{\{(\w+)\}\}/g, (m, f) => (k.fields.includes(f) ? sample[f] : m));
  const run = async (f: () => Promise<string>) => { setE(undefined); setMsg(undefined); try { setMsg(await f()); } catch (x: any) { setE(x.message); } };
  const save = () => run(async () => {
    const { fromName, from, replyTo, testTo, kinds } = d;
    setD(await api.put<Mail>("/api/mail", { fromName, from, replyTo, testTo, kinds })); setDirty(false);
    return t("Saved");
  });
  const tryIt = () => run(async () => `${t("Sent to")} ${(await api.post<{ to: string }>("/api/mail/try", { kind: at, lang: l })).to}`);
  const list = (pub: boolean) => d.list.filter((x) => !!x.public === pub).map((x) => (
    <button key={x.key} className={"ml-k" + (x.key === at ? " on" : "")} aria-current={x.key === at || undefined} onClick={() => { setAt(x.key); last.current = undefined; }}>
      <span>{t(x.name)}</span>{d.kinds?.[x.key]?.off ? <small>{t("Not sent")}</small> : d.kinds?.[x.key] ? <small>{t("Own words")}</small> : null}
    </button>));
  return (
    <Page title={t("E-mail")} actions={<>{msg && <span className="small th-ok" role="status">{msg}</span>}<button className="btn" disabled={!dirty} onClick={save}>{t("Save")}</button></>}>
      <Err e={e} />
      {!d.ready && <div className="ml-note" role="status">{t("E-mail is not set up on this platform yet: nothing is sent. You can already prepare the words.")} {t("Whoever runs the platform sets the mail server.")}</div>}
      {d.testTo && <div className="ml-note" role="status"><b>{t("Test mode")}</b>, {t("All e-mails of this organisation go to")} {d.testTo}{dirty && ` (${t("Not saved yet")})`}</div>}
      <div className="tabs" role="tablist">{([["set", "Settings"], ["log", "Sent and waiting e-mails"]] as const).map(([x, l]) => <button key={x} role="tab" aria-selected={tab === x} className={tab === x ? "on" : ""} onClick={() => setTab(x)}>{t(l)}</button>)}</div>
      {tab === "log" ? <MailLog /> : <>
      <div className="row3">
        <Field label={t("Sender's name")}><input value={d.fromName ?? ""} placeholder={look.product || "Case Management"} onChange={(x) => change({ fromName: x.target.value })} /></Field>
        <Field label={t("Sent from")} hint={d.domains?.length ? `${t("Allowed domains")}: ${d.domains.join(", ")}` : t("The platform allows only its own address.")}><input type="email" value={d.from ?? ""} placeholder={d.sender} disabled={!d.domains?.length && !d.from} onChange={(x) => change({ from: x.target.value })} /></Field>
        <Field label={t("Answers go to")}><input type="email" value={d.replyTo ?? ""} placeholder={t("Same as the sender")} onChange={(x) => change({ replyTo: x.target.value })} /></Field>
      </div>
      <TestMode value={d.testTo} onChange={(testTo) => change({ testTo })} />
      <div className="ml">
        <nav aria-label={t("Kinds of e-mail")}><h3>{t("To staff")}</h3>{list(false)}<h3>{t("To people who send requests in")}</h3>{list(true)}</nav>
        <section>
          <div className="ml-h"><h3>{t(k.name)}</h3>
            {k.public && <div className="seg">{(["th", "en"] as const).map((x) => <button key={x} className={x === lang ? "on" : ""} onClick={() => setLang(x)}>{x === "th" ? "ไทย" : "English"}</button>)}</div>}</div>
          {k.always ? <p className="small muted">{t("This e-mail is always sent.")}</p>
            : <label className="chk"><input type="checkbox" checked={!own.off} onChange={(x) => put({ off: !x.target.checked || undefined })} /> {t("Send this e-mail")}{!k.public && <span className="small muted">, {t("The message inside the application comes in any case.")}</span>}</label>}
          {!own.off && <>
            <div className="ml-w"><div><Field label={t("Subject")}><input value={text("subject")} onFocus={(x) => { last.current = { el: x.target, part: "subject" }; }} onChange={(x) => write("subject", x.target.value)} /></Field>
            <Field label={t("Text")}><textarea rows={7} value={text("body")} onFocus={(x) => { last.current = { el: x.target, part: "body" }; }} onChange={(x) => write("body", x.target.value)} /></Field>
            <div className="ml-f"><span className="small muted">{t("Insert")}</span>{k.fields.map((f) => <button key={f} className="btn-s" onMouseDown={(x) => x.preventDefault()} onClick={() => insert(f)}>{t(FIELD[f] ?? f)}</button>)}</div>
              </div>
              <div className="ml-p" role="group" aria-label={t("Preview")}><span className="ml-pt">{t("This is how it arrives")}</span>
                <dl><dt>{t("From")}</dt><dd>{d.fromName || look.product || "Case Management"} &lt;{d.from || d.sender}&gt;</dd><dt>{t("Subject")}</dt><dd><b>{filled(raw("subject"))}</b></dd></dl><p>{filled(raw("body"))}</p></div></div>
            <div className="bar">
              {(own.subject || own.body) && <button className="btn-s" onClick={() => put({ subject: undefined, body: undefined })}>{t("Use the usual words")}</button>}
              <button className="btn-s" disabled={dirty || !d.ready} title={dirty ? t("Save first") : undefined} onClick={tryIt}>{t("Send one to me")}</button></div>
          </>}
        </section>
      </div>
      </>}
    </Page>
  );
}
