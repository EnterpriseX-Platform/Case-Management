"use client";
// Data sources: where dashboards may read from, how long events are kept, and
// links made from the text of an event. One button saves the whole page.
import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import { LabelInfo, put, resolved } from "@/lib/logql";
import Dropdown from "@lowcode/ui/Dropdown";
import { useDialog } from "@lowcode/ui/useDialog";
import Nothing from "@/components/Nothing";
import { Empty, Err, Page } from "@/components/ui";
import { roleOptions } from "@/lib/rolenames";

type Derived = { name: string; regex: string; url: string };
type Src = { id?: string; name: string; kind: string; url: string; tenant?: string; secret?: string; user?: string; roles?: string[] };
type Obs = { labels: string[]; retentionDays: number; derivedFields?: Derived[]; sources?: Src[]; exploreRoles?: string[] };
const NONE: never[] = [];
/** What an event says about itself, in words; other keys are those of an app. */
const KEY: Record<string, string> = { case_type: "Case type", event: "What happened", level: "How serious", stage: "Stage", status: "Status", step: "Step", queue: "Queue", assignee: "Who has the work", connector: "Other system", channel: "Channel", actor: "Who did it", rule: "Rule" };
const KEYS = ["case_type", "event", "level", "stage", "status", "step", "queue", "assignee", "connector", "channel", "actor", "rule"];

function Sources({ list: ss, roles, onChange: setSs }: { list: Src[]; roles: string[]; onChange: (s: Src[]) => void }) {
  const [res, setRes] = useState<Record<number, string>>({});
  const dlg = useDialog();
  const u = (i: number, p: Partial<Src>) => setSs(ss.map((x, j) => (j === i ? { ...x, ...p } : x)));
  // one that was never saved goes at once
  const remove = async (i: number) => { if (!ss[i].id || await dlg.confirm(`${t("Delete the source")} “${ss[i].name}”?`, { ok: t("Delete"), danger: true, body: <p>{t("It is gone once you press Save.")}</p> })) setSs(ss.filter((_, j) => j !== i)); };
  return (
    <section className="card mt">
      {dlg.node}
      <h3>{t("External sources")}</h3>
      {!ss.length && <Nothing title={t("No external source yet")}>{t("Add a store of system records or a database, and dashboards can show what it holds.")}</Nothing>}
      {ss.map((x, i) => (
        <div key={i} className="db-vared">
          <div className="pe-row ob-lab"><label className="fb-prop"><span>{t("Kind")}</span><Dropdown options={[{ value: "loki", label: t("Store of system records (Loki)") }, { value: "postgres", label: t("Database (PostgreSQL)") }]} value={x.kind} onChange={(v) => u(i, { kind: v })} /></label>
            <label className="fb-prop"><span>{t("Name")}</span><input value={x.name} onChange={(v) => u(i, { name: v.target.value })} /></label>
            {x.kind === "loki" && <label className="fb-prop"><span>{t("Web address")}</span><input className="mono" placeholder="https://loki.example.com" value={x.url} onChange={(v) => u(i, { url: v.target.value })} /></label>}
            <button className="fb-x" aria-label={`${t("Remove")} ${x.name}`} onClick={() => remove(i)}>×</button></div>
          <div className="pe-row ob-lab">{x.kind === "loki" && <><label className="fb-prop"><span>{t("Name of the organisation there")}</span><input value={x.tenant ?? ""} onChange={(v) => u(i, { tenant: v.target.value || undefined })} /></label>
            <label className="fb-prop"><span>{t("User name")}</span><input value={x.user ?? ""} onChange={(v) => u(i, { user: v.target.value || undefined })} /></label></>}
            <label className="fb-prop"><span>{x.kind === "postgres" ? t("Name under which the address and password of the database are kept") : t("Name under which its password is kept")}</span><input className="mono" placeholder={x.kind === "postgres" ? "orders_db" : "loki_token"} value={x.secret ?? ""} onChange={(v) => u(i, { secret: v.target.value || undefined })} /></label></div>
          <div className="pe-row ob-lab"><label className="fb-prop"><span>{t("Who may read from it")}</span><Dropdown multiple allowCustom a={{ "aria-label": t("Who may read from it") }} options={roleOptions([...roles, ...(x.roles ?? [])])} value={x.roles ?? []} placeholder={t("Administrators and supervisors")} onChange={(v: string[]) => u(i, { roles: v })} /></label>
            <button className="btn-s" onClick={() => api.post<{ labels?: number; tables?: number }>("/api/logs/sources/test", x).then((r: any) => setRes({ ...res, [i]: r.tables != null ? put(t("Connected, {n} tables"), { n: r.tables }) : put(t("Connected, {n} labels"), { n: r.labels }) })).catch((er) => setRes({ ...res, [i]: er.message }))}>{t("Test")}</button></div>
          {res[i] && <span className="small" role="status">{res[i]}</span>}
        </div>
      ))}
      <div className="actions mt"><button className="link small" onClick={() => setSs([...ss, { name: "", kind: "loki", url: "" }])}>+ {t("Add an external source")}</button></div>
    </section>
  );
}

export default function ObservabilityPage() {
  const [o, setO] = useState<Obs | null>(null);
  const [fields, setFields] = useState<string[]>([]);
  const [srcs, setSrcs] = useState<Src[]>(); // changed here and not saved yet
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const [roleNames, setRoleNames] = useState<string[]>([]);
  const dlg = useDialog();
  useEffect(() => {
    api.get<{ roles?: string[] }[]>("/api/users").then((us) => setRoleNames(Array.from(new Set((us ?? []).flatMap((u) => u.roles ?? []).filter((r) => !r.startsWith("cm:")))).sort())).catch(() => {});
    api.get<Obs>("/api/observability").then(setO).catch((x) => setE(x.message));
    const { from, to } = resolved({ from: "now-24h", to: "now" });
    api.post<{ rows?: { line: string }[] }>("/api/logs/query", { query: '{event=~".+"}', from, to, limit: 200 }).then((r) => {
      const ks = new Set<string>();
      for (const row of r.rows ?? []) { try { Object.keys(JSON.parse(row.line)).forEach((k) => ks.add(k)); } catch { /* not JSON */ } }
      ks.delete("msg"); setFields(Array.from(ks));
    }).catch(() => {});
    api.get<LabelInfo[]>(`/api/logs/labels?from=${from.toISOString()}&to=${to.toISOString()}`).then((ls) => setFields((f) => Array.from(new Set([...f, ...(ls ?? []).map((l) => l.name)])))).catch(() => {});
  }, []);
  if (!o) return <Err e={e} />;
  const save = async () => {
    setMsg(undefined);
    try {
      // the sources first: when one is refused nothing of the page is saved
      const sources = srcs ? await api.put<Src[]>("/api/logs/sources", srcs) : o.sources;
      if (srcs) { setO({ ...o, sources }); setSrcs(undefined); }
      setO({ ...await api.put<Obs>("/api/observability", o), sources });
      setMsg(t("Saved")); setE(undefined);
    } catch (x) { setE((x as Error).message); }
  };
  const df = o.derivedFields ?? [];
  const setD = (i: number, p: Partial<Derived>) => setO({ ...o, derivedFields: df.map((d, j) => (j === i ? { ...d, ...p } : d)) });
  const drop = async (i: number) => { if (!df[i].name || await dlg.confirm(`${t("Delete the link")} “${df[i].name}”?`, { ok: t("Delete"), danger: true, body: <p>{t("It is gone once you press Save.")}</p> })) setO({ ...o, derivedFields: df.filter((_, j) => j !== i) }); };
  const kept = `${o.retentionDays} ${t("days")}`;
  return (
    <Page title={t("Data sources")} actions={<>{msg && <span className="small th-ok" role="status">{msg}</span>}<button className="btn" onClick={save}>{t("Save")}</button></>}>
      {dlg.node}
      <Err e={e} />
      <div className="tbl-wrap"><table className="tbl">
        <thead><tr><th>{t("Source")}</th><th>{t("Kind")}</th><th>{t("Can be sorted by")}</th><th>{t("Kept for")}</th></tr></thead>
        <tbody>
          <tr><td>{t("Case events")}</td><td>{`${t("Built in")}: ${t("event log")}`}</td><td>{o.labels.map((k) => (KEY[k] ? t(KEY[k]) : k)).join(", ")}</td><td className="nw">{kept}</td></tr>
          <tr><td>{t("Deliveries to other systems")}</td><td>{`${t("Built in")}: ${t("results of sending")}`}</td><td>{t("same as case events")}</td><td className="nw">{kept}</td></tr>
          <tr><td>{t("Escalations and alerts")}</td><td>{t("Built in")}</td><td>{t("same as case events")}</td><td className="nw">{kept}</td></tr>
          {(o.sources ?? []).filter((x) => x.id).map((x) => <tr key={x.id}><td>{x.name}</td><td>{x.kind === "postgres" ? t("Database (PostgreSQL)") : t("Store of system records (Loki)")}</td><td>{t("as sent by the source")}</td><td>{t("set at the source")}</td></tr>)}
        </tbody>
      </table></div>
      <Sources list={srcs ?? o.sources ?? NONE} roles={roleNames} onChange={(x) => { setSrcs(x); setMsg(undefined); }} />
      <div className="row2 mt">
        <section className="card">
          <h3>{t("Case events")}</h3>
          <label className="fb-prop"><span>{t("Events can be found and sorted by")}</span>
            <Dropdown multiple allowCustom options={Array.from(new Set([...KEYS, ...fields, ...o.labels])).map((k) => ({ value: k, label: KEY[k] ? t(KEY[k]) : k }))} value={o.labels} onChange={(v: string[]) => setO({ ...o, labels: v })} /></label>
          <label className="fb-prop mt"><span>{t("Keep events for (days)")}</span><input inputMode="numeric" value={o.retentionDays} onChange={(x) => setO({ ...o, retentionDays: Number(x.target.value) || 0 })} /></label>
          <label className="fb-prop mt"><span>{t("Who may look through events and set alerts")}</span>
            <Dropdown multiple allowCustom options={roleOptions([...roleNames, ...(o.exploreRoles ?? [])])} value={o.exploreRoles ?? []} onChange={(v: string[]) => setO({ ...o, exploreRoles: v })} placeholder={t("Administrators and supervisors")} /></label>
        </section>
        <section className="card">
          <h3>{t("Links made from events")}</h3>
          {!df.length && <Empty>{t("No links yet. Add one to turn text in an event, such as a case number, into a link.")}</Empty>}
          {df.map((d, i) => (
            <div key={i} className="db-vared">
              <div className="pe-row ob-lab"><label className="fb-prop"><span>{t("Name")}</span><input value={d.name} onChange={(x) => setD(i, { name: x.target.value })} /></label><button className="fb-x" aria-label={`${t("Remove")} ${d.name}`} onClick={() => drop(i)}>×</button></div>
              <label className="fb-prop"><span>{t("Text to find (a pattern)")}</span><input className="mono" placeholder={'"case_id":"(\\w+)"'} value={d.regex} onChange={(x) => setD(i, { regex: x.target.value })} /></label>
              <label className="fb-prop"><span>{t("Link to open")}</span><input className="mono" placeholder="/cases/${__value.raw}" value={d.url} onChange={(x) => setD(i, { url: x.target.value })} /></label>
            </div>
          ))}
          <button className="link small" onClick={() => setO({ ...o, derivedFields: [...df, { name: "", regex: "", url: "" }] })}>+ {t("Add a link")}</button>
        </section>
      </div>
    </Page>
  );
}
