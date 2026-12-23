"use client";
import { fiscal, t } from "@/lib/i18n";
import Link from "@/components/TLink";
import { useState } from "react";
import { api, Case, CaseModel, ProcessDef, Version } from "@/lib/api";
import { canCreate, useMyAccess } from "@/lib/access";
import { useMenuLabel } from "@/lib/app";
import { dt, overdue } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import Dropdown from "@/components/Dropdown";
import ExportCases from "@/components/ExportCases";
import { Empty, Err, Page, Status } from "@/components/ui";

const PAGE = 100;

export default function Cases() {
  const [proc, setProc] = useState("");
  const [fy, setFy] = useState("");
  const [st, setSt] = useState("");
  const [stage, setStage] = useState("");
  const [mine, setMine] = useState(false);
  // stages belong to a case type: offered once one is chosen
  const { data: stages } = useLoad(async () => {
    if (!proc) return [];
    const vs = await api.get<Version[]>(`/api/processes/${proc}/versions`).catch(() => [] as Version[]);
    const v = vs?.find((x) => x.status === "published") ?? vs?.[0];
    return v ? (await api.get<CaseModel>(`/api/versions/${v.id}/model`).catch(() => null))?.stages ?? [] : [];
  }, [proc]);
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const q = new URLSearchParams({ process: proc, fiscalYear: fy, status: st, stage, mine: mine ? "1" : "" }).toString();
  const { data: first, error } = useLoad(() => api.page<Case>(`/api/cases?limit=${PAGE}&${q}`), [q]);
  const [rest, setRest] = useState<{ q: string; items: Case[]; more: boolean }>();
  const [busy, setBusy] = useState(false);
  const [e, setE] = useState<string>();
  const older = rest?.q === q ? rest : undefined;
  const data = first && [...first.items, ...(older?.items ?? [])];
  const more = older ? older.more : first?.more;
  const loadMore = () => {
    if (!data?.length) return;
    setBusy(true);
    api.page<Case>(`/api/cases?limit=${PAGE}&${q}&before=${data[data.length - 1].id}`)
      .then((p) => { setRest({ q, items: [...(older?.items ?? []), ...p.items], more: p.more }); setE(undefined); })
      .catch((x) => setE(x.message)).finally(() => setBusy(false));
  };
  const acc = useMyAccess();
  const opens = (procs ?? []).filter((p) => canCreate(acc, p.key));
  const title = useMenuLabel("cases", undefined, t("All cases"));
  const years = Array.from(new Set((data ?? []).map((c) => c.fiscalYear).filter(Boolean)));
  return (
    <Page title={title} actions={<><ExportCases filter={{ process: proc, fiscalYear: fy, status: st }} title={title} />{opens.length > 0 && <Link className="btn" href={opens.length === 1 ? `/cases/new?type=${encodeURIComponent(opens[0].key)}` : "/cases/new"}>{t("New case")}</Link>}</>}>
      <div className="filters">
        <Dropdown placeholder={t("All case types")} value={proc} onChange={(x) => { setProc(x); setStage(""); }} options={(procs ?? []).map((p) => ({ value: p.key, label: p.name }))} />
        {(years.length > 0 || fy) && <Dropdown placeholder={t("All fiscal years")} value={fy} onChange={setFy} options={years.map((y) => ({ value: String(y), label: String(fiscal(y)) }))} />}
        <Dropdown placeholder={t("All statuses")} value={st} onChange={setSt} options={["running", "completed", "cancelled", "failed"].map((x) => ({ value: x, label: t(x === "running" ? "In progress" : x === "completed" ? "Completed" : x === "cancelled" ? "Cancelled" : "Failed") }))} />
        <button type="button" className={"chip-b" + (mine ? " on" : "")} aria-pressed={mine} onClick={() => setMine(!mine)}>{t("Opened by me")}</button>
        {(proc || fy || st || mine) && <button type="button" className="link" onClick={() => { setProc(""); setStage(""); setFy(""); setSt(""); setMine(false); }}>{t("Clear")}</button>}
      </div>
      {(stages?.length ?? 0) > 1 && <div className="chips-b" role="group" aria-label={t("Stage")}>
        <button type="button" className={"chip-b" + (stage ? "" : " on")} aria-pressed={!stage} onClick={() => setStage("")}>{t("All stages")}</button>
        {stages!.map((x) => <button key={x.key} type="button" className={"chip-b" + (stage === x.key ? " on" : "")} aria-pressed={stage === x.key} onClick={() => setStage(x.key)}>{x.name}</button>)}
      </div>}
      <Err e={error ?? e} />
      {data?.length ? (<>
        <table className="tbl cl">
          <thead><tr><th>{t("Case")}</th><th>{t("Now at")}</th><th>{t("With")}</th><th>{t("Due")}</th><th>{t("Last updated")}</th></tr></thead>
          <tbody>
            {data.map((c) => {
              const now = c.now ?? [], one = now[0];
              const due = now.map((n) => n.dueAt).filter(Boolean).sort()[0];
              const who = Array.from(new Set(now.map((n) => n.who || n.role).filter(Boolean)));
              return (
                <tr key={c.id}>
                  <td><Link href={`/cases/${c.id}`}>{c.title || c.number}</Link>
                    <div className="small muted">{c.number}{!proc && <> · {procs?.find((p) => p.key === c.processKey)?.name ?? c.processKey}</>}{c.fiscalYear ? ` · ${fiscal(c.fiscalYear)}` : ""}</div></td>
                  <td>{c.status === "running" ? <>{Array.from(new Set(now.map((n) => n.name))).slice(0, 2).join(", ") || "-"}{c.stageName && c.stageName !== one?.name && <div className="small muted">{c.stageName}</div>}</> : <Status s={c.status} />}</td>
                  <td>{c.status === "running" ? <>{who.slice(0, 2).join(", ") || "-"}{who.length > 2 ? ` +${who.length - 2}` : ""}{one && !one.who && one.role && <div className="small muted">{t("Nobody has taken it")}</div>}</> : ""}</td>
                  <td className={"nw" + (overdue(due) && c.status === "running" ? " late-t" : "")}>{c.status === "running" && due ? dt(due) : ""}</td>
                  <td className="nw">{dt(c.updatedAt)}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
        <div className="bar small muted">{t("Showing")} {data.length.toLocaleString()}{more ? <> · <button className="link" disabled={busy} onClick={loadMore}>{t("Show older cases")}</button></> : null}</div>
      </>) : data && <Empty>{t("No cases")}</Empty>}
    </Page>
  );
}
