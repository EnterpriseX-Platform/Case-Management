"use client";
// Data sources: which event keys become labels, how long lines are kept,
// and derived fields that turn text in a line into a link.
import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { LabelInfo, resolved } from "@/lib/logql";
import Dropdown from "@/components/Dropdown";
import { Err } from "@/components/ui";

type Derived = { name: string; regex: string; url: string };
type Src = { id?: string; name: string; kind: string; url: string; tenant?: string; secret?: string; user?: string; roles?: string[] };
type Obs = { labels: string[]; retentionDays: number; derivedFields?: Derived[]; sources?: Src[]; exploreRoles?: string[] };
const KEYS = ["case_type", "event", "level", "stage", "status", "step", "queue", "assignee", "connector", "channel", "actor", "rule"];

function Sources({ list, onSaved }: { list: Src[]; onSaved: (s: Src[]) => void }) {
  const [ss, setSs] = useState<Src[]>(list);
  const [e, setE] = useState<string>();
  const [res, setRes] = useState<Record<number, string>>({});
  useEffect(() => setSs(list), [list]);
  const u = (i: number, p: Partial<Src>) => setSs(ss.map((x, j) => (j === i ? { ...x, ...p } : x)));
  return (
    <section className="card mt">
      <h3>External sources</h3>
      {ss.map((x, i) => (
        <div key={i} className="db-vared">
          <div className="pe-row"><Dropdown options={[{ value: "loki", label: "Loki" }, { value: "postgres", label: "PostgreSQL" }]} value={x.kind} onChange={(v) => u(i, { kind: v })} />
            <input placeholder="Name" value={x.name} onChange={(v) => u(i, { name: v.target.value })} />
            {x.kind === "loki" && <input className="mono" placeholder="https://loki.example.com" value={x.url} onChange={(v) => u(i, { url: v.target.value })} />}
            <button className="fb-x" onClick={() => setSs(ss.filter((_, j) => j !== i))}>×</button></div>
          <div className="pe-row">{x.kind === "loki" && <><input placeholder="Tenant (X-Scope-OrgID)" value={x.tenant ?? ""} onChange={(v) => u(i, { tenant: v.target.value || undefined })} />
            <input placeholder="Basic auth user" value={x.user ?? ""} onChange={(v) => u(i, { user: v.target.value || undefined })} /></>}
            <input className="mono" placeholder={x.kind === "postgres" ? "Secret holding the connection string, e.g. orders_db" : "Secret name, e.g. loki_token"} value={x.secret ?? ""} onChange={(v) => u(i, { secret: v.target.value || undefined })} /></div>
          <div className="pe-row"><input placeholder="Roles that may query (empty = administrators and supervisors)" value={(x.roles ?? []).join(", ")} onChange={(v) => u(i, { roles: v.target.value.split(",").map((y) => y.trim()).filter(Boolean) })} />
            <button className="btn-s" onClick={() => api.post<{ labels?: number; tables?: number }>("/api/logs/sources/test", x).then((r: any) => setRes({ ...res, [i]: r.tables != null ? `Connected · ${r.tables} tables` : `Connected · ${r.labels} labels` })).catch((er) => setRes({ ...res, [i]: er.message }))}>Test</button></div>
          {res[i] && <span className="small">{res[i]}</span>}
        </div>
      ))}
      <div className="actions"><button className="link small" onClick={() => setSs([...ss, { name: "", kind: "loki", url: "" }])}>+ External source</button><span className="fb-sp" />
        <button className="btn-s" onClick={() => api.put<Src[]>("/api/logs/sources", ss).then((x) => { onSaved(x); setE(undefined); }).catch((er) => setE(er.message))}>Save sources</button></div>
      <Err e={e} />
    </section>
  );
}

export default function ObservabilityPage() {
  const [o, setO] = useState<Obs | null>(null);
  const [fields, setFields] = useState<string[]>([]);
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const [roleNames, setRoleNames] = useState<string[]>([]);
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
  if (!o) return <div className="page"><Err e={e} /></div>;
  const save = () => api.put<Obs>("/api/observability", o).then((x) => { setO(x); setMsg("Saved"); setE(undefined); }).catch((x) => { setE(x.message); setMsg(undefined); });
  const df = o.derivedFields ?? [];
  const setD = (i: number, p: Partial<Derived>) => setO({ ...o, derivedFields: df.map((d, j) => (j === i ? { ...d, ...p } : d)) });
  return (
    <div className="page">
      <div className="page-head"><h1>Data sources</h1><div className="actions">{msg && <span className="small th-ok">{msg}</span>}<button className="btn" onClick={save}>Save</button></div></div>
      <Err e={e} />
      <table className="tbl">
        <thead><tr><th>Source</th><th>Kind</th><th>Labels</th><th>Kept for</th></tr></thead>
        <tbody>
          <tr><td>Case events</td><td>Built in · event log</td><td>{o.labels.join(", ")}</td><td>{o.retentionDays} days</td></tr>
          <tr><td>Integration deliveries</td><td>Built in · outbox outcomes</td><td>same as case events</td><td>{o.retentionDays} days</td></tr>
          <tr><td>Escalations and alerts</td><td>Built in</td><td>same as case events</td><td>{o.retentionDays} days</td></tr>
          {(o.sources ?? []).filter((x) => x.id).map((x) => <tr key={x.id}><td>{x.name}</td><td>{x.kind === "postgres" ? "PostgreSQL" : `Loki · ${x.url}`}</td><td>as sent by the source</td><td>source</td></tr>)}
        </tbody>
      </table>
      <Sources list={o.sources ?? []} onSaved={(src) => setO({ ...o, sources: src })} />
      <div className="row2 mt">
        <section className="card">
          <h3>Label settings · case events</h3>
          <label className="fb-prop"><span>Index as labels</span>
            <Dropdown multiple allowCustom options={Array.from(new Set([...KEYS, ...fields, ...o.labels])).map((k) => ({ value: k, label: k }))} value={o.labels} onChange={(v: string[]) => setO({ ...o, labels: v })} /></label>
          <label className="fb-prop mt"><span>Keep lines for (days)</span><input inputMode="numeric" value={o.retentionDays} onChange={(x) => setO({ ...o, retentionDays: Number(x.target.value) || 0 })} /></label>
          <label className="fb-prop mt"><span>Explore and alert rules for</span>
            <Dropdown multiple allowCustom options={Array.from(new Set([...roleNames, ...(o.exploreRoles ?? [])])).map((k) => ({ value: k, label: k }))} value={o.exploreRoles ?? []} onChange={(v: string[]) => setO({ ...o, exploreRoles: v })} placeholder="Administrators and supervisors" /></label>
        </section>
        <section className="card">
          <h3>Derived fields</h3>
          {df.map((d, i) => (
            <div key={i} className="db-vared">
              <div className="pe-row"><input placeholder="Name" value={d.name} onChange={(x) => setD(i, { name: x.target.value })} /><button className="fb-x" onClick={() => setO({ ...o, derivedFields: df.filter((_, j) => j !== i) })}>×</button></div>
              <input className="mono" placeholder={'Regex, e.g. "case_id":"(\\w+)"'} value={d.regex} onChange={(x) => setD(i, { regex: x.target.value })} />
              <input className="mono" placeholder="/cases/${__value.raw}" value={d.url} onChange={(x) => setD(i, { url: x.target.value })} />
            </div>
          ))}
          <button className="link small" onClick={() => setO({ ...o, derivedFields: [...df, { name: "", regex: "", url: "" }] })}>+ Derived field</button>
        </section>
      </div>
    </div>
  );
}
