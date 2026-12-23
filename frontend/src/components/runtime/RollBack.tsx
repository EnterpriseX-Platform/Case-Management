"use client";
// Going back to an earlier version: what would happen is read before anything is done.
import { useEffect, useState } from "react";
import { ActDialog } from "./Act";
import { ChangeTable } from "./Compare";
import { Named, Wrong } from "./bits";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import { partName, Plan, planSays, put, RollStep, tagIn, trouble, Trouble, versionOf, Workload } from "@/lib/runtime";
import { say } from "@/lib/say";

export default function RollBack({ w, all, to, onClose, onStarted, onRefused }: { w: Workload; all: Workload[]; to: number; onClose: () => void; onStarted: (sure: boolean, steps: RollStep[]) => void; onRefused: () => void }) {
  const [together, setTogether] = useState<boolean>(), [p, setP] = useState<Plan & { asked: boolean }>(), [e, setE] = useState<Trouble>(), [yes, setYes] = useState(false), [turn, setTurn] = useState(0);
  const path = `/api/platform/runtime/deployments/${w.name}/rollback`;
  useEffect(() => {
    let dead = false;
    api.get<Plan>(`${path}?to=${to}${together ? "&together=1" : ""}`).then((x) => {
      if (dead) return;
      setE(undefined);
      // the same program under several names belongs together, unless one of them cannot follow
      if (together === undefined && x.together.length && !x.missing?.length) setTogether(true);
      else setP({ ...x, asked: !!together });
    }, (x) => { if (!dead) setE(trouble(x)); });
    return () => { dead = true; };
  }, [path, to, together, turn]);
  const title = put(t("Take {part} back to an earlier version"), { part: partName(w.name) });
  return <ActDialog title={title} ok={t("Go back")} path={path} body={{ from: p?.from ?? 0, to, together: !!together, accept: yes }} blocked={!p || !!p.refused} ready={p?.asked === !!together && (!p.risk || yes)}
    onClose={onClose} onStarted={(sure, steps) => onStarted(sure, steps ?? p?.steps ?? [])} onRefused={() => { setTurn(turn + 1); setYes(false); onRefused(); }}>
    <Wrong e={e} />
    {!p && !e && <p className="muted" role="status">{t("Loading…")}</p>}
    {p && <PlanBody p={p} all={all} together={!!together} setTogether={(x) => { setTogether(x); setYes(false); }} yes={yes} setYes={setYes} />}
  </ActDialog>;
}

/** What going back would do, and what is known about the database. */
export function PlanBody({ p, all, together, setTogether, yes, setYes }: { p: Plan; all: Workload[]; together: boolean; setTogether: (x: boolean) => void; yes: boolean; setYes: (x: boolean) => void }) {
  const others = p.together, from = (name: string) => { const x = all.find((y) => y.kind === "deployment" && y.name === name); return x ? versionOf(x) : "-"; };
  return <>
    {p.refused && <div className="err" role="alert">{say(p.refused)}</div>}
    <table className="tbl ru-t ru-plan"><thead><tr><th>{t("Part of the system")}</th><th>{t("Now")}</th><th>{t("Afterwards")}</th></tr></thead>
      <tbody>{p.steps.map((x) => <tr key={x.workload}><td><Named name={x.workload} /></td><td data-l={t("Now")} className="ru-v">{from(x.workload)}</td><td data-l={t("Afterwards")} className="ru-v"><b>{tagIn(x.image)}</b></td></tr>)}</tbody></table>
    {(others.length > 0 || !!p.missing?.length) && <label className="ru-ck"><input type="checkbox" checked={together} disabled={!!p.missing?.length} onChange={(x) => setTogether(x.target.checked)} />
      <span>{put(t("Take back together with {names}, which run the same program"), { names: [...others, ...(p.missing ?? [])].map(partName).join(", ") })}
        {!!p.missing?.length && <span className="small muted ru-tech">{put(t("Not possible: the cluster does not keep this version of {names} any more."), { names: p.missing.map(partName).join(", ") })}</span>}</span></label>}
    <h3 className="ru-h">{t("Before you go back")}</h3>
    <ul className="ru-list">{planSays(p, together).map((x) => <li key={x}>{x}</li>)}</ul>
    <details className="ru-more"><summary>{put(t("What differs between the versions ({n})"), { n: p.changes?.length ?? 0 })}</summary><ChangeTable list={p.changes ?? []} /></details>
    {p.risk && !p.refused && <label className="ru-ck"><input type="checkbox" checked={yes} onChange={(x) => setYes(x.target.checked)} /><span>{t("I have read what can happen to the database and accept it.")}</span></label>}
  </>;
}
