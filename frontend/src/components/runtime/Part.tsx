"use client";
// One part of the system: its copies, its versions, what the cluster noted.
import { useState } from "react";
import { Acted, RestartDialog } from "./Act";
import CopiesDialog from "./CopiesDialog";
import TurnOn from "./TurnOn";
import Versions from "./Versions";
import { NotMeasured, State, Used, Wrong } from "./bits";
import { usePoll } from "./usePoll";
import Nothing from "@/components/Nothing";
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { ended, eventSays, Goal, hasWords, how, idOf, load, partName, partSays, podHow, put, Status, tagOf, Workload, WorkloadPage, Workloads } from "@/lib/runtime";
import { shortPod } from "@/lib/runtimelog";
import { say } from "@/lib/say";

export default function Part({ w, d, s, onBack, onLog, onActed, reload }: { w: Workload; d: Workloads; s: Status; onBack: () => void; onLog: (pod?: string) => void; onActed: (a: Acted) => void; reload: () => void }) {
  const { data: page, trouble } = usePoll<WorkloadPage>(`/api/platform/runtime/workloads/${idOf(w)}`, 15_000);
  const [ask, setAsk] = useState<"restart" | "copies">(), at = d.at, h = how(w, at), scalable = w.kind === "deployment" && !w.single && !w.autoscaled && !!w.wanted, may = s.actions && !w.actionsOff;
  const isSelf = (name: string) => s.self === `deployment/${name}`, part = partName(w.name), goal = (more: Partial<Goal> = {}): Goal => ({ kind: w.kind, name: w.name, from: w.revision ?? 0, self: isSelf(w.name), began: at, ...more });
  const started = (title: string, sure: boolean, goals: Goal[]) => { setAsk(undefined); onActed({ title, goals, sure, start: Date.now() }); };
  const events = page?.events ?? [];
  return <>
    <button className="link ru-back" onClick={onBack}>{t("All parts")}</button>
    <div className="page-head"><div><h1>{part}</h1>{hasWords(w.name) && <span className="muted">{w.name}</span>}</div>
      <div className="actions"><button className="btn-o" onClick={() => onLog()}>{t("Open the log")}</button>
        {may && scalable && <button className="btn-o" onClick={() => setAsk("copies")}>{t("Number of copies")}</button>}
        {may && <button className="btn-o" onClick={() => setAsk("restart")}>{t("Restart")}</button>}</div></div>
    <p className={`ru-say ru-s ru-${h.tone}`} aria-live="polite">{partSays(w, at) || put(t("Running, {a} of {b} copies ready."), { a: w.ready, b: w.wanted })}</p>
    {w.autoscaled && <p className="muted">{put(t("The cluster sets the number of copies itself, between {a} and {b}."), { a: w.autoscaled.min, b: w.autoscaled.max })}</p>}
    {w.actionsOff && <p className="muted">{say(w.actionsOff)}</p>}

    <section className="ru-sec"><h2>{t("Copies")}</h2>
      {!w.pods.length ? <Nothing small title={t("No copy exists just now")} /> : <div className="tbl-fit"><table className="tbl ru-t">
        <thead><tr><th>{t("Copy (pod)")}</th><th>{t("State")}</th><th>{t("Version")}</th><th>{t("Server")}</th><th>{t("Started")}</th><th>{t("Restarts")}</th><th className="num">{t("Processor")}</th><th className="num">{t("Memory")}</th><th><span className="sr">{t("Actions")}</span></th></tr></thead>
        <tbody>{w.pods.map((p) => { const last = p.containers.map((c) => c.lastEnd).find((x) => x); return <tr key={p.name}>
          <td className="ru-v" title={p.name}>{shortPod(p.name)}{p.self && <span className="small muted ru-tech">{t("gives these answers")}</span>}</td>
          <td data-l={t("State")}><State h={podHow(p, at)} at={at} /></td><td data-l={t("Version")} className="ru-v">{[...new Set(p.containers.map((c) => tagOf(c.tag)))].join(", ")}</td>
          <td data-l={t("Server")} className="ru-v">{p.node ?? "-"}</td><td data-l={t("Started")}>{p.startedAt ? dt(p.startedAt) : "-"}</td>
          <td data-l={t("Restarts")}>{p.restarts}{p.restarts > 0 && last && <span className="small muted ru-tech">{last.at && `${t("last")} ${dt(last.at)} `}{ended(last)}</span>}</td>
          <td data-l={t("Processor")} className="num"><Used load={load(p.containers, "cpu")} what="cpu" /></td><td data-l={t("Memory")} className="num"><Used load={load(p.containers, "memory")} what="memory" /></td>
          <td className="ru-do"><button className="btn-s" onClick={() => onLog(p.name)} aria-label={`${t("Log")} ${shortPod(p.name)}`}>{t("Log")}</button></td></tr>; })}</tbody>
      </table></div>}<NotMeasured k={d.metrics} /></section>

    {w.kind === "deployment" && <Versions w={w} all={d.items} acts={may} onRefused={reload} onStarted={(sure, steps) => started(put(t("{part} goes back to an earlier version"), { part }), sure,
      steps.map((x) => ({ kind: "deployment", name: x.workload, from: x.from, self: x.self ?? isSelf(x.workload), began: at })))} />}
    {!s.actions && <details className="ru-more"><summary>{t("Going back, restarting and the number of copies are not turned on")}</summary><TurnOn s={s} reload={reload} only="actions" /></details>}

    <section className="ru-sec"><h2>{t("What the cluster noted in the last hour")}</h2>
      {!page ? <Wrong e={trouble} /> : !events.length ? <p className="muted">{t("Nothing. The cluster keeps its notes for about an hour.")}</p> : <div className="tbl-fit"><table className="tbl ru-t">
        <thead><tr><th>{t("Time")}</th><th>{t("What happened")}</th><th className="num">{t("Times")}</th></tr></thead>
        <tbody>{events.map((x, i) => <tr key={i}><td className="nw">{dt(x.at)}</td><td data-l={t("What happened")}>{x.warning ? <span className="ru-s ru-warn">{eventSays(x)}</span> : eventSays(x)}<span className="small muted ru-tech" lang="en">{x.text}</span></td><td data-l={t("Times")} className="num">{x.count}</td></tr>)}</tbody>
      </table></div>}</section>
    {ask === "restart" && <RestartDialog kind={w.kind} name={w.name} from={w.revision ?? 0} onClose={() => setAsk(undefined)} onRefused={reload} onStarted={(sure) => started(put(t("{part} restarts"), { part }), sure, [goal()])} />}
    {ask === "copies" && <CopiesDialog w={w} most={s.maxReplicas ?? 10} onClose={() => setAsk(undefined)} onRefused={reload} onStarted={(sure, copies) => started(put(t("{part} gets {n} copies"), { part, n: copies }), sure, [goal({ copies })])} />}
  </>;
}
