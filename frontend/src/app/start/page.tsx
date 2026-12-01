"use client";
// The root address: what Case Management is, and the way in (find the
// organisation by e-mail, then its own sign-in).
import { useEffect, useState } from "react";
import { t } from "@/lib/i18n";

type Hit = { key: string; name: string };

const STAGES = [
  { name: "Request", steps: ["Fill in request"], sla: "1 day" },
  { name: "Review", steps: ["Check documents", "Ask for more"], sla: "3 days" },
  { name: "Approval", steps: ["Manager approval", "Director approval"], sla: "2 days" },
  { name: "Done", steps: [], sla: "" },
];

const BUILD = [
  { h: "Stages, flows or simple steps", p: "Lay a case out as stages, draw it as a BPMN 2.0 diagram, or start with a list of steps. Import and export BPMN." },
  { h: "Forms and screens", p: "Drag fields onto a form: tables, files, conditions, pages. The same form works on a desk and on a phone." },
  { h: "Rules and integrations", p: "Decision tables, calculations, calls to other systems, e-mail, timers and escalations, all set on screen." },
];
const WORK = [
  { h: "One worklist", p: "Work sorted by deadline and urgency, queues per team, and the next item one click away." },
  { h: "Deadlines that hold", p: "Goals and deadlines per step and stage, working-day calendars, reminders and escalation." },
  { h: "Find anything", p: "Full-text search across case data, history and the text inside attached documents." },
];
const RUN = [
  { h: "Organisations and access", p: "Each case belongs to an organisation; roles see only the cases and fields they should." },
  { h: "Its own sign-in", p: "An OpenID Connect provider for this and other systems: single sign-on and a second factor." },
  { h: "A record of everything", p: "Audit trail, sign-in log, file-opening log, dashboards and reports in PDF and Excel." },
];

export default function Start() {
  const [email, setEmail] = useState("");
  const [hits, setHits] = useState<Hit[] | null>(null);
  const [last, setLast] = useState("");
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    try { setEmail(localStorage.getItem("cm.lastEmail") ?? ""); } catch { /* storage blocked */ }
    const m = document.cookie.match(/(?:^|; )cm_tenant=([^;]+)/);
    if (m) setLast(decodeURIComponent(m[1]));
  }, []);
  const go = (k: string) => { try { localStorage.setItem("cm.lastEmail", email); } catch { /* storage blocked */ } location.assign(`/${k}/login`); };
  const find = async (ev: React.FormEvent) => {
    ev.preventDefault(); setBusy(true); setE(undefined);
    try {
      const r = await fetch("/api/platform/tenant-of", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ email }) });
      const list: Hit[] = r.ok ? await r.json() : [];
      if (list?.length === 1) return go(list[0].key);
      setHits(list ?? []);
    } catch (x) { setE((x as Error).message); } finally { setBusy(false); }
  };

  return (
    <div className="lp">
      <header className="lp-top"><b>Case Management</b><a href="#sign-in">{t("Sign in")}</a></header>

      <section className="lp-hero">
        <div className="lp-hero-tx">
          <h1>Case management your teams design themselves</h1>
          <p>Requests, applications, inspections and approvals: each one a case with stages, people, deadlines and documents. Your team builds the flow, forms and rules on screen; the system runs every case the same way and keeps the record.</p>
        </div>
        <form id="sign-in" className="lp-in" onSubmit={find}>
          <h2>{t("Sign in")}</h2>
          <label htmlFor="lp-email">{t("Work e-mail")}</label>
          <input id="lp-email" type="email" autoComplete="username" required value={email} onChange={(x) => { setEmail(x.target.value); setHits(null); }} />
          {e && <div className="err">{e}</div>}
          {hits && !hits.length && <div className="err">{t("No organisation uses this e-mail. Check it, or ask your administrator for your organisation's address.")}</div>}
          {hits && hits.length > 1 && (
            <div className="lp-pick">{hits.map((h) => <button type="button" key={h.key} onClick={() => go(h.key)}>{h.name || h.key}<span>/{h.key}</span></button>)}</div>
          )}
          <button className="lp-go" disabled={busy || !email}>{t("Continue")}</button>
          {last && <a className="lp-last" href={`/${last}/login`}>{t("Continue to")} /{last}</a>}
        </form>
      </section>

      <section className="lp-board" aria-label="Example case">
        <div className="lp-board-head"><span className="mono">CASE-2569-00042</span><span>Building permit application</span><span className="lp-due">Due 12 Dec 2026</span></div>
        <div className="lp-lanes">
          {STAGES.map((s, i) => (
            <div key={s.name} className={"lp-lane" + (i === 2 ? " now" : "") + (i < 2 ? " done" : "") + (s.steps.length ? "" : " end")}>
              <div className="lp-stage"><b>{s.name}</b>{s.sla && <small>{s.sla}</small>}</div>
              {s.steps.map((x, j) => <div key={x} className={"lp-step" + (i === 2 && j === 0 ? " cur" : "")}>{x}<small>{i < 2 ? "Done" : i === 2 && j === 0 ? "Line manager · today" : "Only above 500,000"}</small></div>)}
            </div>
          ))}
        </div>
      </section>

      {[{ id: "build", title: "Build", items: BUILD }, { id: "work", title: "Work", items: WORK }, { id: "run", title: "Run", items: RUN }].map((g) => (
        <section key={g.id} className="lp-group">
          <h2>{g.title}</h2>
          <div className="lp-cols">{g.items.map((x) => <div key={x.h}><h3>{x.h}</h3><p>{x.p}</p></div>)}</div>
        </section>
      ))}

      <footer className="lp-foot">Case Management · BPMN 2.0 · OpenID Connect · PostgreSQL</footer>
    </div>
  );
}
