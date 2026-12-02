"use client";
// The root address: what Case Management is. Everything shown is drawn with
// made-up names; nothing comes from a real organisation.
import { useEffect, useState } from "react";
import { t } from "@/lib/i18n";

const STAGES = [
  { name: "Request", sla: "1 day", steps: [["Fill in request", "Done"]] },
  { name: "Review", sla: "3 days", steps: [["Check documents", "Done"], ["Ask for more", "Done"]] },
  { name: "Approval", sla: "2 days", steps: [["Manager approval", "Line manager · today"], ["Director approval", "Only above 500,000"]] },
  { name: "Done", sla: "", steps: [] },
];

const GROUPS = [
  { k: "Build", h: "Design the case on screen", items: [
    ["Three ways to lay out work", "Stages, a BPMN 2.0 diagram, or a simple list of steps. Import and export BPMN."],
    ["Forms without code", "Tables, files, conditions, pages and read-only parts, on desk and phone."],
    ["Rules and connections", "Decision tables, calculations, calls to other systems, e-mail and timers."],
  ] },
  { k: "Work", h: "Give every team one place to work", items: [
    ["A worklist that ranks itself", "By deadline and urgency, with queues per team and fair sharing of work."],
    ["Deadlines that hold", "Goals and deadlines per step, working-day calendars, reminders and escalation."],
    ["Find anything", "Full-text search across case data, history and the text inside documents."],
  ] },
  { k: "Run", h: "Keep control and keep the record", items: [
    ["Organisations and access", "Each organisation has its own address, people, roles and data."],
    ["Its own sign-in", "An OpenID Connect provider with single sign-on and a second factor."],
    ["A record of everything", "Audit trail, sign-in and file logs, dashboards, PDF and Excel reports."],
  ] },
];

function Mark({ size = 24 }: { size?: number }) {
  return <svg width={size} height={size} viewBox="0 0 32 32" aria-hidden="true"><rect width="32" height="32" rx="6" fill="#0f62fe" /><path d="M9 11h6l2 2h6v9H9z" fill="none" stroke="#fff" strokeWidth="2" strokeLinejoin="round" /></svg>;
}

/** A drawn flow in the editor's card style, with a step panel beside it. */
function FlowArt() {
  const card = (x: number, y: number, kind: string, name: string, sel = false) => (
    <g key={name}>
      <rect x={x} y={y} width="160" height="52" fill="#262626" stroke={sel ? "#f4f4f4" : "#525252"} strokeWidth={sel ? 2 : 1} />
      <rect x={x + 10} y={y + 14} width="24" height="24" fill={kind === "Task" ? "#0f62fe" : "#393939"} />
      <text x={x + 44} y={y + 22} fontSize="9" fill="#a8a8a8" letterSpacing=".4">{kind.toUpperCase()}</text>
      <text x={x + 44} y={y + 38} fontSize="12" fill="#f4f4f4">{name}</text>
    </g>
  );
  return (
    <div className="wl-art" aria-hidden="true">
      <div className="wl-art-bar"><span className="on">Select</span><span>Connect</span><span>Hand</span><i /><b>Valid BPMN</b></div>
      <div className="wl-art-body">
        <svg viewBox="0 0 640 300" className="wl-flow">
          <defs><pattern id="dots" width="16" height="16" patternUnits="userSpaceOnUse"><circle cx="1" cy="1" r="1" fill="#393939" /></pattern>
            <marker id="arr" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto"><path d="M0 0L10 5 0 10z" fill="#8d8d8d" /></marker></defs>
          <rect width="640" height="300" fill="url(#dots)" />
          <g fill="none" stroke="#8d8d8d" strokeWidth="1.5" markerEnd="url(#arr)">
            <path d="M52 80H70" /><path d="M230 80H250" /><path d="M410 80H432" />
            <path d="M478 80H520" /><path d="M455 103V200H410" /><path d="M250 200H150V132" strokeDasharray="4 4" />
          </g>
          <circle cx="36" cy="80" r="14" fill="#0f62fe" />
          {card(70, 54, "Task", "Fill in request")}
          {card(250, 54, "Task", "Manager approval", true)}
          <path d="M455 57l23 23-23 23-23-23z" fill="#262626" stroke="#8d8d8d" />
          <text x="430" y="125" fontSize="10" fill="#a8a8a8">Approved?</text>
          {card(250, 174, "Send", "Tell the requester")}
          <circle cx="536" cy="80" r="14" fill="none" stroke="#f4f4f4" strokeWidth="3" />
          <text x="490" y="74" fontSize="10" fill="#a8a8a8">Yes</text><text x="462" y="150" fontSize="10" fill="#a8a8a8">No</text>
        </svg>
        <div className="wl-panel">
          <b>Manager approval</b>
          <h6>WHO DOES IT</h6>
          <p className="on">Someone related to the case<small>Line manager of the requester</small></p>
          <p>A role</p><p>By rules</p>
          <h6>TIME</h6>
          <div className="wl-2"><span>Goal<em>1 day</em></span><span>Deadline<em>2 days</em></span></div>
        </div>
      </div>
    </div>
  );
}

export default function Welcome() {
  const [last, setLast] = useState("");
  useEffect(() => {
    const m = document.cookie.match(/(?:^|; )cm_tenant=([^;]+)/);
    if (m) setLast(decodeURIComponent(m[1]));
  }, []);

  return (
    <div className="wl">
      <header className="wl-top">
        <a className="wl-brand" href="/"><Mark /><b>Case Management</b></a>
        <nav><a href="#how">How it works</a><a href="#build">Features</a></nav>
        <span className="sp" />
        {last && <a className="wl-quiet" href={`/${last}/login`}>/{last}</a>}
        <a className="wl-btn" href="/start">{t("Sign in")}</a>
      </header>

      <section className="wl-hero">
        <div className="wl-wrap">
          <h1>Run every request, approval and inspection as a case</h1>
          <p>Your team designs the flow, forms and rules on screen. Case Management runs each case the same way, keeps every deadline in view and records who did what.</p>
          <div className="wl-cta"><a className="wl-btn lg" href="/start">{t("Sign in")}</a><a className="wl-ghost lg" href="#how">See how a case moves</a></div>
          <FlowArt />
        </div>
      </section>

      <section className="wl-how" id="how">
        <div className="wl-wrap">
          <div className="wl-head"><h2>How a case moves</h2><p>Stages, people and deadlines on one board. The current step, who has it and when it is due are always visible.</p></div>
          <div className="lp-board" aria-label="Example case">
            <div className="lp-board-head"><span className="mono">CASE-2026-00042</span><span>Building permit application</span><span className="lp-due">Due 12 Dec 2026</span></div>
            <div className="lp-lanes">
              {STAGES.map((s, i) => (
                <div key={s.name} className={"lp-lane" + (i === 2 ? " now" : "") + (i < 2 ? " done" : "")}>
                  <div className="lp-stage"><b>{s.name}</b>{s.sla && <small>{s.sla}</small>}</div>
                  {s.steps.map(([x, d], j) => <div key={x} className={"lp-step" + (i === 2 && j === 0 ? " cur" : "")}>{x}<small>{d}</small></div>)}
                </div>
              ))}
            </div>
          </div>
        </div>
      </section>

      <section className="wl-feat" id="build">
        <div className="wl-wrap">
          {GROUPS.map((g) => (
            <div key={g.k} className="wl-group">
              <div className="wl-gh"><span>{g.k}</span><h2>{g.h}</h2></div>
              <div className="wl-cols">{g.items.map(([h, p]) => <div key={h}><h3>{h}</h3><p>{p}</p></div>)}</div>
            </div>
          ))}
        </div>
      </section>

      <section className="wl-std">
        <div className="wl-wrap">
          {["BPMN 2.0", "OpenID Connect", "PostgreSQL", "Kubernetes", "REST API", "PDF and Excel"].map((x) => <span key={x}>{x}</span>)}
        </div>
      </section>

      <section className="wl-end">
        <div className="wl-wrap">
          <h2>Sign in to your organisation</h2>
          <a className="wl-btn lg" href="/start">{t("Sign in")}</a>
        </div>
      </section>

      <footer className="wl-foot"><div className="wl-wrap"><Mark size={18} /><span>Case Management</span></div></footer>
    </div>
  );
}
