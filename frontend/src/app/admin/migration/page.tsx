"use client";
// Running cases go on under another version of their steps: choose the two
// versions, see what differs and which cases are ready, then move them.
import { fiscal, t } from "@/lib/i18n";
import { useDialog } from "@lowcode/ui/useDialog";
import { useMemo, useState } from "react";
import { api, ProcessDef, Version } from "@/lib/api";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import { say } from "@/lib/say";
import { stepName, stepsOf } from "@/lib/stepnames";
import { th } from "@lowcode/core/format";
import Nothing from "@/components/Nothing";
import { Err, Field, Page } from "@/components/ui";

type Step = { id: string; name?: string };
type Res = { jobId?: string; dryRun: boolean; diff: { added?: Step[]; removed?: Step[]; changed?: Step[] }; unmapped: string[]; cases: { caseId: string; number: string; moves: Record<string, string>; error?: string }[] | null; OK: number; Failed: number };

export default function Migration() {
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const [key, setKey] = useState("");
  const { data: vers } = useLoad(() => (key ? api.get<Version[]>(`/api/processes/${key}/versions`) : Promise.resolve([])), [key]);
  const [from, setFrom] = useState(""), [to, setTo] = useState("");
  const [map, setMap] = useState<Record<string, string>>({});
  const [res, setRes] = useState<Res>();
  const [tried, setTried] = useState(""); // the choices the result on the page was made with
  const [busy, setBusy] = useState(false);
  const dlg = useDialog();
  const [e, setE] = useState<string>();
  const options = (ok: (v: Version) => boolean) => (vers ?? []).filter(ok).map((v) => ({ value: v.id, label: [`${t("Version")} ${v.no}`, v.fiscalYear ? fiscal(v.fiscalYear) : "", th(v.status)].filter(Boolean).join(", ") }));
  const steps = useMemo(() => { const of = (id: string) => stepsOf(vers?.find((v) => v.id === id)?.bpmn); return { old: of(from), now: of(to) }; }, [vers, from, to]);
  const before = (id: string) => stepName(id, steps.old, steps.now) || t("Step without a name"), after = (id: string) => stepName(id, steps.now, steps.old) || t("Step without a name");
  const again = () => { setRes(undefined); setMap({}); setE(undefined); };
  const run = async (dryRun: boolean) => {
    setBusy(true);
    try { setRes(await api.post<Res>("/api/migrations", { from, to, mapping: map, dryRun })); setTried(JSON.stringify(map)); setE(undefined); } catch (x) { setE((x as Error).message); }
    setBusy(false);
  };
  const go = async () => { if (await dlg.confirm(t("Move cases to the new version?"), { ok: t("Migrate"), body: <p>{res?.OK} {t("cases go on under the new version. This cannot be undone.")}</p> })) run(false); };
  const gone = res?.dryRun ? Array.from(new Set([...res.unmapped, ...Object.keys(map)])) : [], retry = gone.length > 0 && (res!.unmapped.length > 0 || JSON.stringify(map) !== tried), cases = res?.cases ?? [];
  const lines = res ? ([["Steps added", res.diff.added, after], ["Steps taken out", res.diff.removed, before], ["Steps changed", res.diff.changed, after]] as const).filter(([, l]) => l?.length) : [];
  return (
    <Page title={t("Version migration")}>
      {dlg.node}
      <p className="ad-lead">{t("A case keeps the version it was opened with. Here cases that are still running can go on under a newer one. Nothing changes until you have seen the result of the trial.")}</p>
      <section className="card">
        <div className="row3">
          <Field label={t("Case type")}><Dropdown options={(procs ?? []).map((p) => ({ value: p.key, label: p.name }))} value={key} onChange={(k) => { setKey(k); setFrom(""); setTo(""); again(); }} /></Field>
          <Field label={t("From version")}><Dropdown disabled={!key} options={options((v) => v.status !== "draft" && v.id !== to)} value={from} onChange={(v) => { setFrom(v); again(); }} /></Field>
          <Field label={t("To version")} hint={t("Only versions that were approved or are in use")}><Dropdown disabled={!key} options={options((v) => (v.status === "approved" || v.status === "published") && v.id !== from)} value={to} onChange={(v) => { setTo(v); again(); }} /></Field>
        </div>
        <div className="bar"><button className={res ? "btn-o" : "btn"} disabled={!from || !to || busy} onClick={() => run(true)}>{t("Dry run")}</button></div>
        <Err e={e} />
      </section>
      {res && (
        <section className="card mt" aria-live="polite">
          <h3>{t(res.dryRun ? "Result of the trial" : "Result")}</h3>
          <div className="mg-sum">
            <div><b>{res.OK}</b><span>{t(res.dryRun ? "Cases ready" : "Cases moved")}</span></div>
            <div className={res.Failed ? "late-t" : ""}><b>{res.Failed}</b><span>{t("Cases that cannot move")}</span></div>
          </div>
          {lines.length > 0 && <dl className="kv mg-diff">{lines.map(([label, l, name]) => <div key={label} style={{ display: "contents" }}><dt>{t(label)}</dt><dd>{l!.map((x) => x.name || name(x.id)).join(", ")}</dd></div>)}</dl>}
          {gone.length > 0 && <>
            <h4 className="mt">{t("Cases stand at steps that are gone: choose where each goes")}</h4>
            <div className="mg-map">{gone.map((n) => <label key={n}><span>{before(n)}</span>
              <Dropdown options={steps.now.map((x) => ({ value: x.id, label: x.name || t("Step without a name") }))} value={map[n] ?? ""} onChange={(v) => setMap({ ...map, [n]: v })} /></label>)}</div>
          </>}
          {cases.length ? <div className="tbl-wrap mt"><table className="tbl">
            <thead><tr><th>{t("Case")}</th><th>{t("Old step → new step")}</th><th>{t("Result")}</th></tr></thead>
            <tbody>{cases.map((c) => (
              <tr key={c.caseId}><td className="nw">{c.number}</td><td>{Object.entries(c.moves).map(([a, b]) => (before(a) === after(b) ? before(a) : `${before(a)} → ${after(b)}`)).join(", ") || "—"}</td>
                <td className={c.error ? "late-t" : ""}>{c.error ? (res.dryRun && res.unmapped.length ? t("Its step is gone: choose another above") : say(c.error)) : t(res.dryRun ? "Ready" : "Moved")}</td></tr>
            ))}</tbody>
          </table></div> : <Nothing small level={3} title={t("No case is running under the old version")}>{t("There is nothing to move.")}</Nothing>}
          {res.dryRun && cases.length > 0 && <div className="bar mt">
            {retry ? <button className="btn" disabled={gone.some((n) => !map[n]) || busy} onClick={() => run(true)}>{t("Try with these steps")}</button>
              : <button className="btn" disabled={!res.OK || busy} onClick={go}>{t("Migrate")} {res.OK} {t("cases")}</button>}</div>}
        </section>
      )}
    </Page>
  );
}
