"use client";
// One service: what it is, the form, and at the end the number and the code.
import { useMemo, useRef, useState } from "react";
import { NoticeText } from "@/components/Notice";
import RoundLine from "@/components/RoundLine";
import RichText from "@lowcode/ui/RichText";
import TaskForm from "@/components/TaskForm";
import Link from "@/components/TLink";
import { Err, Page } from "@/components/ui";
import { api, Form, Work } from "@/lib/api";
import { date, dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { useParams } from "@/lib/nav";
import { Outside, OutsideForm } from "@lowcode/core/outside";
import { keep, kept, PublicForm, Receipt, sendFile, setMyCode, usePublicLook } from "@/lib/public";
import { useSiteInstead } from "@/lib/site";
import { tx } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";

export default function Service() {
  const { app, process } = useParams<{ app: string; process: string }>();
  return useSiteInstead(decodeURIComponent(app), `/s/${process}`) === false ? <OneService app={app} process={process} /> : null;
}
function OneService({ app, process }: { app: string; process: string }) {
  const path = `/api/public/services/${app}/${process}`;
  const old = useRef<ReturnType<typeof kept>>(null);
  const since = useRef(0);
  const { data: f, error } = useLoad(() => api.get<PublicForm>(path).then((x) => {
    old.current = kept({ app: x.app, process: x.process }); // under its names, whatever the address says
    since.current = old.current?.at ?? Date.now();
    return old.current ? { ...x, ticket: old.current.form.ticket } : x;
  }).catch((x) => { throw new Error(x.status === 404 ? t("This service is not open") : x.message); }), [path]);
  usePublicLook(f?.look);
  const [done, setDone] = useState<Receipt>();
  const [read, setRead] = useState(false);
  const ctx = useMemo<OutsideForm | null>(() => f ? {
    purposes: f.purposes, limits: f.limits,
    upload: (x) => sendFile(`${path}/files`, x, { "X-Ticket": f.ticket }),
    draft: (d) => keep(f, f.ticket, d, since.current),
    send: (data) => api.post<Receipt>(path, { ticket: f.ticket, notice: f.notice?.sum ?? "", data }).then((r) => { keep(f, "", null, 0); setMyCode(r.code); setDone(r); window.scrollTo(0, 0); }),
  } : null, [f, path]);
  if (!f || !ctx) return <Page title={t("Online services")} crumb={{ href: "/public", label: t("Online services") }}><Err e={error} /></Page>;
  if (done) return <Sent r={done} title={tx(f.title)} />;
  const crumb = { href: "/public", label: t("Online services") };
  if (!f.schema) return (
    <Page title={tx(f.title)} crumb={crumb}>
      <section className="card narrow">
        <p><b>{t("This service does not take requests now")}</b></p>
        <RoundLine s={f.round} full />
        {tx(f.intro) && <div className="mt"><RichText text={tx(f.intro)} /></div>}
      </section>
    </Page>
  );
  const form = { key: "public", name: tx(f.title), schema: f.schema } as Form;
  const work = { id: "new", name: tx(f.title), assignee: "", status: "open", draft: old.current?.data, draftAt: old.current ? new Date(old.current.at).toISOString() : undefined } as unknown as Work;
  return (
    <Page title={tx(f.title)} crumb={crumb}>
      <div className="pu-2 pu-form">
        <section className="card"><Outside.Provider value={ctx}><TaskForm key={f.ticket} work={work} form={form} rules={f.rules} me="" onDone={() => {}} /></Outside.Provider></section>
        <aside className="card pu-t">
          {tx(f.intro) && <RichText text={tx(f.intro)} />}
          {f.round && <p><RoundLine s={f.round} /></p>}
          {!!f.days && <p><b>{t("Done within")} {f.days} {t("working days")}</b><br /><span className="small muted">{t("Sent outside working hours, it counts from the next working day.")}</span></p>}
          {f.notice && <p className="small">{t("What you write here is used only for this request.")} <button className="link" onClick={() => setRead(true)}>{t("Read the privacy notice")}</button></p>}
        </aside>
      </div>
      {read && f.notice && <NoticeText n={f.notice} onClose={() => setRead(false)} />}
    </Page>
  );
}

function Sent({ r, title }: { r: Receipt; title: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <Page title={t("We received your request")}>
      <section className="card narrow pu-ok">
        <p>{title}</p>
        <dl className="kv"><dt>{t("Case no.")}</dt><dd>{r.number}</dd><dt>{t("Received")}</dt><dd>{dt(r.at)}</dd>
          {r.from !== r.at && <><dt>{t("Counts from")}</dt><dd>{dt(r.from)}</dd></>}{r.due && <><dt>{t("Answer by")}</dt><dd>{date(r.due)}</dd></>}</dl>
        <div className="pu-code"><span className="fld-l">{t("Your code")}</span><b className="mono">{r.code}</b>
          <div className="bar"><button className="btn-o" onClick={() => navigator.clipboard?.writeText(r.code).then(() => setCopied(true)).catch(() => {})}>{copied ? t("Copied") : t("Copy")}</button><button className="btn-o" onClick={() => window.print()}>{t("Print")}</button></div></div>
        <p>{t("Keep this code. It is the only way back to your request, and whoever has it can see the request.")}{r.mailed && <> {t("We also sent it to your e-mail address.")}</>}</p>
        <Link className="btn" href="/public/track">{t("Follow my request")}</Link>
      </section>
    </Page>
  );
}
