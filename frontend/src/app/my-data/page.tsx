"use client";
// What the system knows about the person who is signed in: what they agreed
// to, what they asked, the cases they opened.
import More from "@/components/More";
import { useState } from "react";
import { api } from "@/lib/api";
import { tx } from "@/lib/app";
import { date, dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { ASKS, kindText, Matter, MyData } from "@/lib/privacy";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import { Toggle } from "@lowcode/ui/Toggle";
import Link from "@/components/TLink";
import { useDialog } from "@lowcode/ui/useDialog";
import { Err, Field, Page, Status } from "@/components/ui";

const THEN: Record<string, string> = { hide: "What rests on it is put away, and comes back when you agree again.", erase: "What rests on it is erased and does not come back.", ask: "The officer decides what happens to what rests on it, and tells you." };

export default function MyDataPage() {
  const { data, error, reload } = useLoad(() => api.get<MyData>("/api/my/data"));
  const { data: asked, reload: again } = useLoad(() => api.get<Matter[]>("/api/my/requests"));
  const [ask, setAsk] = useState<{ kind: string; text: string }>();
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const dlg = useDialog();
  if (!data) return <Page title={t("My personal data")}><Err e={error} /></Page>;
  const p = data.person;
  const change = async (c: MyData["consents"][number]) => {
    if (c.given && !(await dlg.confirm(t("Take your consent back?"), { ok: t("Take it back"), danger: c.then === "erase", body: <p>{t(THEN[c.then ?? "ask"])}</p> }))) return;
    api.post(`/api/my/consents/${c.purpose}`, { app: c.app ?? "", given: !c.given }).then(() => { setE(undefined); setMsg(t("Saved")); reload(); }).catch((x) => setE(x.message));
  };
  const send = () => api.post("/api/my/requests", ask).then(() => { setAsk(undefined); setE(undefined); setMsg(t("Sent. You get an answer within 30 days.")); again(); }).catch((x) => setE(x.message));
  return (
    <Page title={t("My personal data")} actions={<><button className="btn" onClick={() => setAsk({ kind: "access", text: "" })}>{t("Ask about my data")}</button>
      <More><button className="btn-o" onClick={() => api.download("/api/my/data/copy").catch((x) => setE(x.message))}>{t("Get a copy")}</button></More></>}>
      {dlg.node}<Err e={e} />{msg && <div className="ok">{msg}</div>}
      {ask && <section className="card narrow md-ask">
        <Field label={t("What do you ask for?")}><Dropdown options={ASKS.map(([value, l]) => ({ value, label: t(l) }))} value={ask.kind} onChange={(v) => setAsk({ ...ask, kind: v })} /></Field>
        <Field label={t("In a few words")}><textarea rows={3} value={ask.text} onChange={(x) => setAsk({ ...ask, text: x.target.value })} /></Field>
        <div className="bar"><button className="btn" disabled={!ask.text.trim()} onClick={send}>{t("Send")}</button><button className="btn-o" onClick={() => setAsk(undefined)}>{t("Cancel")}</button></div>
      </section>}
      <div className="pv2">
       <div>
        <section className="card"><h3>{t("What I agreed to")}</h3>
          {data.consents.length ? <ul className="pv-l">{data.consents.map((c) => <li key={`${c.app}${c.purpose}`}>
            <div><b>{tx(c.name) || c.purpose}</b><p>{c.text}</p><span className="small muted">{c.given ? t("Agreed") : t("Not agreed")} {dt(c.at)}{c.asked > 1 && <>, {c.yes}/{c.asked} {t("cases")}</>}{c.newer && <>, {t("The wording was changed since")}</>}</span></div>
            <Toggle label={c.given ? t("Agreed") : t("Not agreed")} on={c.given} set={() => change(c)} /></li>)}</ul>
            : <p className="muted">{t("You were not asked for a consent yet.")}</p>}
        </section>
        <section className="card"><h3>{t("My account")}</h3>
          <dl className="kv"><dt>{t("Name")}</dt><dd>{p.name || p.id}</dd>{p.email && <><dt>{t("E-mail")}</dt><dd>{p.email}</dd></>}{p.organization && <><dt>{t("Organisation")}</dt><dd>{p.organization}</dd></>}
            <dt>{t("Sign-in log, last year")}</dt><dd>{data.signIns} {t("entries")}</dd></dl>
          {data.notices.length > 0 && <><h4>{t("Privacy notices I confirmed")}</h4><ul className="pv-l">{data.notices.map((n) => <li key={(n.app ?? "") + n.sum}><div>{tx(n.title) || t("Privacy notice")} <span className="small muted">{dt(n.at)}</span></div></li>)}</ul></>}
        </section>
       </div>
       <div>
        <section className="card"><h3>{t("What I asked")}</h3>
          {asked?.length ? <ul className="pv-l">{asked.map((m) => <li key={m.id}><div><b>{t(kindText(m.kind))}</b><p>{m.text}</p>
            {(m.steps ?? []).map((x, i) => <p key={i} className="pv-a">{x.text}<span className="small muted"> {date(x.at)}</span></p>)}
            <span className="small muted">{m.state === "open" ? `${t("Answer by")} ${date(m.dueAt)}` : t(m.state === "done" ? "Done" : "Refused")}</span></div></li>)}</ul>
            : <p className="muted">{t("Nothing yet.")}</p>}
        </section>
        <section className="card"><h3>{t("Cases I opened")} ({data.cases.length})</h3>
          <div className="pv-sc">{data.cases.map((c) => <div key={c.id} className="pv-c">{c.erased ? <span>{c.number}</span> : <Link href={c.app ? `/a/${c.app}/cases/${c.id}` : `/cases/${c.id}`}>{c.number}</Link>}
            <span className="pv-ct">{c.erased ? `${t("Data destroyed on")} ${date(c.erased)}` : c.title}</span><Status s={c.status} /></div>)}
            {!data.cases.length && <p className="muted">{t("Nothing yet.")}</p>}</div>
        </section>
       </div>
      </div>
    </Page>
  );
}
