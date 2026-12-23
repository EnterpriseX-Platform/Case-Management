"use client";
// How things stand, and the parts of the system in one table.
import { useState } from "react";
import { Named, NotMeasured, State, Used, Wrong } from "./bits";
import Nothing from "@/components/Nothing";
import { api } from "@/lib/api";
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { changedAt, how, idOf, load, newest, partName, put, standing, trouble, Trouble, versionOf, Workloads } from "@/lib/runtime";
import { useLoad } from "@lowcode/core/useLoad";

export default function Parts({ d, home, open }: { d: Workloads; home: string; open: (id: string) => void }) {
  if (!d.items.length) return <Nothing title={t("Nothing in the cluster is marked as a part of the system")}>{t("Whoever runs the cluster marks it with the label app.kubernetes.io/part-of=case-management.")}</Nothing>;
  const s = standing(d.items, d.at), last = newest(d.items);
  return <>
    <section className="ru-now" aria-live="polite"><h2 className={`ru-s ru-${s.tone}`}>{s.text}</h2>
      {s.list.length > 0 && <ul>{s.list.map((x) => <li key={x.id}><button className="link" onClick={() => open(x.id)}>{x.text}</button></li>)}</ul>}
      {last && <p className="muted">{put(t("Last change: {part}, version {version}, {when}"), { part: partName(last.name), version: versionOf(last), when: dt(changedAt(last)) })}</p>}</section>
    <div className="tbl-fit"><table className="tbl ru-t">
      <thead><tr><th>{t("Part of the system")}</th><th>{t("State")}</th><th>{t("Version")}</th><th className="num">{t("Copies ready")}</th><th className="num">{t("Restarts")}</th><th className="num">{t("Processor")}</th><th className="num">{t("Memory")}</th><th>{t("Last change")}</th></tr></thead>
      <tbody>{d.items.map((w) => { const cs = w.pods.flatMap((p) => p.containers), h = how(w, d.at);
        return <tr key={idOf(w)} className="ru-go" onClick={() => open(idOf(w))}>
          <td><button className="link" onClick={(e) => { e.stopPropagation(); open(idOf(w)); }}><Named name={w.name} /></button></td>
          <td data-l={t("State")}><State h={{ ...h, since: undefined }} /></td><td data-l={t("Version")} className="ru-v">{versionOf(w)}</td>
          <td data-l={t("Copies ready")} className="num">{put(t("{a} of {b}"), { a: w.ready, b: w.wanted })}</td><td data-l={t("Restarts")} className="num">{w.restarts}</td>
          <td data-l={t("Processor")} className="num"><Used load={load(cs, "cpu")} what="cpu" /></td><td data-l={t("Memory")} className="num"><Used load={load(cs, "memory")} what="memory" /></td>
          <td data-l={t("Last change")}>{dt(changedAt(w))}</td></tr>; })}</tbody>
    </table></div>
    <NotMeasured k={d.metrics} />
    <Alerts home={home} />
  </>;
}

/** Nobody looks at this page all day: rules that tell people. */
function Alerts({ home }: { home: string }) {
  const { data, setData } = useLoad(() => api.get<Record<string, boolean>>("/api/platform/runtime/alerts")), [e, setE] = useState<Trouble>(), [busy, setBusy] = useState(false);
  if (!data) return null;
  const all = Object.values(data).every(Boolean), addThem = () => { setBusy(true); setE(undefined); api.post<Record<string, boolean>>("/api/platform/runtime/alerts").then(setData, (x) => setE(trouble(x))).finally(() => setBusy(false)); };
  return <section className="ru-alert"><Wrong e={e} />
    {all ? <p>{t("Rules watch the parts day and night.")} <a href={`/${home}/alerts`}>{t("Choose whom they tell")}</a></p>
      : <p>{t("The system can tell somebody when a part stops, restarts again and again or runs out of memory.")} <button className="btn-s" disabled={busy} onClick={addThem}>{t("Add the rules")}</button></p>}
  </section>;
}
