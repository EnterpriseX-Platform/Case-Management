"use client";
// The versions of a part the cluster still keeps, with who changed what and why.
import { useEffect, useState } from "react";
import Compare from "./Compare";
import RollBack from "./RollBack";
import { Wrong } from "./bits";
import { usePoll } from "./usePoll";
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { cause, put, Revision, Revisions, RollStep, versionOf, Workload } from "@/lib/runtime";

export default function Versions({ w, all, acts, onStarted, onRefused }: { w: Workload; all: Workload[]; /** may be changed from here */ acts: boolean; onStarted: (sure: boolean, steps: RollStep[]) => void; onRefused: () => void }) {
  const { data: d, trouble, reload } = usePoll<Revisions>(`/api/platform/runtime/deployments/${w.name}/revisions`, 60_000);
  const [cmp, setCmp] = useState<number>(), [back, setBack] = useState<number>();
  useEffect(() => { reload(); }, [w.revision]); // eslint-disable-line react-hooks/exhaustive-deps
  const items = d?.items ?? [], now = items.find((x) => x.running)?.no;
  const fits = (x: Revision) => (x.risk === "older" ? t("Older than the database") : x.risk === "unknown" ? t("Not known") : t("Fits"));
  return <section className="ru-sec"><h2>{t("Versions")}</h2>
    {!d && <Wrong e={trouble} />}
    {d && <div className="tbl-fit"><table className="tbl ru-t">
      <thead><tr><th>{t("Version")}</th><th>{t("First used")}</th><th>{t("Who and why")}</th>{d.server && <th>{t("With the database")}</th>}<th><span className="sr">{t("Actions")}</span></th></tr></thead>
      <tbody>{items.map((x) => { const c = cause(x.cause); return <tr key={x.no}>
        <td className="ru-v">{versionOf(x)}<span className="small muted ru-tech">{x.running ? <span className="ru-s ru-ok">{t("In use")}</span> : put(t("no. {no}"), { no: x.no })}{!x.running && x.copies > 0 && ` ${t("some copies still run")}`}</span></td>
        <td data-l={t("First used")}>{dt(x.at)}</td>
        <td data-l={t("Who and why")}>{c.why || c.who ? <>{[c.what, c.who].filter(Boolean).join(", ")}{c.why && <span className={c.who ? "small muted ru-tech" : undefined}>{c.why}</span>}</> : <span className="muted">{t("Nothing noted")}</span>}</td>
        {d.server && <td data-l={t("With the database")}>{fits(x)}</td>}
        <td className="ru-do">{!x.running && now !== undefined && <><button className="btn-s" onClick={() => setCmp(x.no)} aria-label={`${t("Compare")} ${versionOf(x)}`}>{t("Compare")}</button>
          {acts && <button className="btn-s" onClick={() => setBack(x.no)} aria-label={`${t("Go back to this version")} ${versionOf(x)}`}>{t("Go back to this version")}</button>}</>}</td></tr>; })}</tbody>
    </table></div>}
    {d && items.length < 2 && <p className="muted">{t("There is no earlier version to go back to. The cluster keeps the last ten from now on.")}</p>}
    {cmp !== undefined && now !== undefined && <Compare name={w.name} items={items} a={cmp} b={now} onClose={() => setCmp(undefined)} />}
    {back !== undefined && <RollBack w={w} all={all} to={back} onClose={() => setBack(undefined)} onStarted={(sure, steps) => { setBack(undefined); onStarted(sure, steps); }} onRefused={() => { reload(); onRefused(); }} />}
  </section>;
}
