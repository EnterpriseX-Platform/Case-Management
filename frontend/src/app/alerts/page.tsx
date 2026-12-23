"use client";
// Alert rules: list with live state, rule editor using the same query
// builder as Explore, contact points and silences.
import { locale } from "@/lib/i18n";
import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { LabelInfo, resolved } from "@/lib/logql";
import { useLoad } from "@/lib/useLoad";
import QueryEditor from "@/components/obs/QueryEditor";
import Dropdown from "@/components/Dropdown";
import { Err } from "@/components/ui";
import { SourcePick, useSources } from "@/components/obs/Panel";

type Rule = { id?: string; source?: string; name: string; query: string; reduce?: string; op: string; threshold: number; every?: string; for?: string; noData?: string; labels?: Record<string, string>; message?: string; contacts?: string[]; paused?: boolean };
type View = Rule & { status: { state: string; since: string; value: number; labels?: Record<string, string>; lastEval: string; error?: string } };
type Contact = { id?: string; name: string; emails?: string[]; webhook?: string };
type Silence = { id?: string; matchers: Record<string, string>; until: string; comment?: string };
type Obs = { contacts?: Contact[]; silences?: Silence[] };
type Hook = { id: string; name: string };

const STATE_CLS: Record<string, string> = { firing: "al-fire", pending: "al-pend", normal: "al-ok", error: "al-fire", paused: "al-off", silenced: "al-off", nodata: "al-pend" };
const blank: Rule = { name: "", query: "", reduce: "last", op: ">", threshold: 0, every: "1m", for: "5m", noData: "ok", contacts: [] };

export default function AlertsPage() {
  const [tab, setTab] = useState<"rules" | "contacts" | "silences">("rules");
  const { data: rules, reload, error } = useLoad(() => api.get<View[]>("/api/alerts"));
  const { data: obs, reload: reloadObs } = useLoad(() => api.get<Obs>("/api/observability"));
  const { data: hooks } = useLoad(() => api.get<Hook[]>("/api/webhooks").catch(() => [] as Hook[]));
  const [edit, setEdit] = useState<Rule | null>(null);
  useEffect(() => { const h = setInterval(reload, 15000); return () => clearInterval(h); }, [reload]);
  return (
    <div className="page">
      <div className="page-head"><h1>Alert rules</h1>
        <div className="actions">{tab === "rules" && !edit && <button className="btn" onClick={() => setEdit({ ...blank })}>New rule</button>}</div></div>
      <div className="fb-seg al-tabs">
        <button className={tab === "rules" ? "on" : ""} onClick={() => setTab("rules")}>Rules</button>
        <button className={tab === "contacts" ? "on" : ""} onClick={() => setTab("contacts")}>Contact points</button>
        <button className={tab === "silences" ? "on" : ""} onClick={() => setTab("silences")}>Silences</button>
      </div>
      <Err e={error} />
      {tab === "rules" && (edit ? <RuleEditor r={edit} contacts={obs?.contacts ?? []} onClose={() => setEdit(null)} onSaved={() => { setEdit(null); reload(); }} /> : (
        <table className="tbl">
          <thead><tr><th>State</th><th>Rule</th><th>Query and condition</th><th>Value</th><th>For</th><th>Sends to</th><th /></tr></thead>
          <tbody>
            {(rules ?? []).map((r) => (
              <tr key={r.id}>
                <td><span className={"al-st " + (STATE_CLS[r.status.state] ?? "")}>{r.status.state}</span>{r.status.since && r.status.state !== "normal" && <div className="small muted">since {new Date(r.status.since).toLocaleTimeString(locale())}</div>}</td>
                <td><button className="link" onClick={() => setEdit(r)}>{r.name}</button>{r.status.error && <div className="small late-t">{r.status.error}</div>}</td>
                <td className="mono small">{r.query} <b>{r.op} {r.threshold}</b></td>
                <td className="r">{r.status.lastEval && !r.status.lastEval.startsWith("0001") ? +r.status.value.toFixed(3) : "—"}</td>
                <td>{r.for || "0s"}</td>
                <td>{(r.contacts ?? []).map((c) => obs?.contacts?.find((x) => x.id === c)?.name ?? c).join(", ") || <span className="muted">—</span>}</td>
                <td className="nw"><button className="btn-s" onClick={() => api.put(`/api/alerts/${r.id}`, { ...r, paused: !r.paused }).then(reload)}>{r.paused ? "Resume" : "Pause"}</button>
                  <button className="btn-s danger" onClick={() => api.del(`/api/alerts/${r.id}`).then(reload)}>Delete</button></td>
              </tr>
            ))}
            {!rules?.length && <tr><td colSpan={7} className="muted">No rules yet.</td></tr>}
          </tbody>
        </table>
      ))}
      {tab === "contacts" && <Contacts list={obs?.contacts ?? []} hooks={hooks ?? []} onSaved={reloadObs} />}
      {tab === "silences" && <Silences list={obs?.silences ?? []} onSaved={reloadObs} />}
    </div>
  );
}

function RuleEditor({ r: init, contacts, onClose, onSaved }: { r: Rule; contacts: Contact[]; onClose: () => void; onSaved: () => void }) {
  const [r, setR] = useState<Rule>(init);
  const [labels, setLabels] = useState<LabelInfo[]>([]);
  const [prev, setPrev] = useState<{ firing: boolean; value: number; noData: boolean; labels?: Record<string, string> }>();
  const [e, setE] = useState<string>();
  const [lk, setLk] = useState(""); const [lv, setLv] = useState("");
  const sources = useSources();
  useEffect(() => { const { from, to } = resolved({ from: "now-24h", to: "now" }); api.get<LabelInfo[]>(`/api/logs/labels?source=${r.source ?? ""}&from=${from.toISOString()}&to=${to.toISOString()}`).then((x) => setLabels(x ?? [])).catch(() => setLabels([])); }, [r.source]);
  const u = (p: Partial<Rule>) => setR({ ...r, ...p });
  const preview = () => api.post<typeof prev>("/api/alerts/preview", r).then((x) => { setPrev(x); setE(undefined); }).catch((x) => setE(x.message));
  const save = () => api.put(`/api/alerts/${r.id ?? "new"}`, r).then(onSaved).catch((x) => setE(x.message));
  return (
    <div className="al-ed">
      <section className="card"><h3>1 · Query</h3>
        {sources.length > 0 && <div className="pe-src"><SourcePick sources={sources} value={r.source ?? ""} onChange={(v) => u({ source: v || undefined })} /></div>}
        <QueryEditor value={r.query} onChange={(q) => u({ query: q })} labels={labels} metricOnly onRun={preview} sql={sources.find((x) => x.id === r.source)?.kind === "postgres"} />
      </section>
      <section className="card"><h3>2 · Condition</h3>
        <div className="pe-row">
          <span className="small">Reduce each series to its</span>
          <Dropdown options={["last", "max", "min", "avg", "sum"].map((x) => ({ value: x, label: x }))} value={r.reduce ?? "last"} onChange={(v) => u({ reduce: v })} />
          <span className="small">value, then alert when it is</span>
          <Dropdown options={[">", ">=", "<", "<=", "==", "!="].map((x) => ({ value: x, label: { ">": "above", ">=": "at or above", "<": "below", "<=": "at or below", "==": "equal to", "!=": "not equal to" }[x]! }))} value={r.op} onChange={(v) => u({ op: v })} />
          <input inputMode="decimal" className="al-num" value={r.threshold} onChange={(x) => u({ threshold: Number(x.target.value) })} />
          <button className="btn-s" onClick={preview}>Preview</button>
        </div>
        {prev && <div className={"small " + (prev.firing ? "late-t" : "th-ok")}>{prev.noData ? "No data for this query now." : `Now: ${+prev.value.toFixed(3)} → ${prev.firing ? "would fire" : "normal"}`}{prev.labels && Object.keys(prev.labels).length ? ` · ${Object.entries(prev.labels).map(([k, v]) => `${k}=${v}`).join(", ")}` : ""}</div>}
      </section>
      <section className="card"><h3>3 · Evaluation</h3>
        <div className="pe-row">
          <span className="small">Evaluate every</span><Dropdown allowCustom options={["10s", "30s", "1m", "5m", "15m"].map((x) => ({ value: x, label: x }))} value={r.every ?? "1m"} onChange={(v) => u({ every: v })} />
          <span className="small">pending for</span><Dropdown allowCustom options={["0s", "1m", "5m", "10m", "30m"].map((x) => ({ value: x, label: x }))} value={r.for ?? "0s"} onChange={(v) => u({ for: v })} />
          <span className="small">when there is no data</span><Dropdown options={[{ value: "ok", label: "Normal" }, { value: "alerting", label: "Alerting" }, { value: "keep", label: "Keep last state" }]} value={r.noData ?? "ok"} onChange={(v) => u({ noData: v })} />
        </div>
      </section>
      <section className="card"><h3>4 · Labels and message</h3>
        <label className="fb-prop"><span>Name</span><input value={r.name} onChange={(x) => u({ name: x.target.value })} /></label>
        <div className="pe-row">{Object.entries(r.labels ?? {}).map(([k, v]) => <span key={k} className="wq-chip">{k}={v}<button onClick={() => { const l = { ...(r.labels ?? {}) }; delete l[k]; u({ labels: l }); }}>×</button></span>)}
          <input placeholder="label" value={lk} onChange={(x) => setLk(x.target.value)} /><input placeholder="value" value={lv} onChange={(x) => setLv(x.target.value)} />
          <button className="btn-s" disabled={!lk || !lv} onClick={() => { u({ labels: { ...(r.labels ?? {}), [lk]: lv } }); setLk(""); setLv(""); }}>Add label</button></div>
        <label className="fb-prop"><span>Message</span><input value={r.message ?? ""} placeholder="{{ $labels.connector }} at {{ $value }}" onChange={(x) => u({ message: x.target.value })} /></label>
      </section>
      <section className="card"><h3>5 · Notify</h3>
        <Dropdown multiple options={contacts.map((c) => ({ value: c.id!, label: c.name }))} value={r.contacts ?? []} onChange={(v: string[]) => u({ contacts: v })} placeholder="Contact points" />
      </section>
      <Err e={e} />
      <div className="actions"><button className="btn" disabled={!r.name || !r.query} onClick={save}>Save rule</button><button className="btn-s" onClick={onClose}>Cancel</button></div>
    </div>
  );
}

function Contacts({ list, hooks, onSaved }: { list: Contact[]; hooks: Hook[]; onSaved: () => void }) {
  const [cs, setCs] = useState<Contact[]>(list);
  const [e, setE] = useState<string>();
  useEffect(() => setCs(list), [list]);
  const u = (i: number, p: Partial<Contact>) => setCs(cs.map((c, j) => (j === i ? { ...c, ...p } : c)));
  return (
    <div className="card">
      <table className="tbl tbl-in"><thead><tr><th>Name</th><th>E-mail addresses</th><th>Webhook</th><th /></tr></thead>
        <tbody>{cs.map((c, i) => <tr key={i}>
          <td><input value={c.name} onChange={(x) => u(i, { name: x.target.value })} /></td>
          <td><input value={(c.emails ?? []).join(", ")} placeholder="a@example.com, b@example.com" onChange={(x) => u(i, { emails: x.target.value.split(",").map((y) => y.trim()).filter(Boolean) })} /></td>
          <td><Dropdown options={[{ value: "", label: "None" }, ...hooks.map((h) => ({ value: h.id, label: h.name }))]} value={c.webhook ?? ""} onChange={(v) => u(i, { webhook: v || undefined })} /></td>
          <td><button className="fb-x" onClick={() => setCs(cs.filter((_, j) => j !== i))}>×</button></td></tr>)}</tbody></table>
      <div className="actions mt"><button className="link" onClick={() => setCs([...cs, { name: "" }])}>+ Contact point</button><span className="fb-sp" />
        <button className="btn" onClick={() => api.put("/api/alerts-contacts", cs).then(() => { setE(undefined); onSaved(); }).catch((x) => setE(x.message))}>Save</button></div>
      <Err e={e} />
    </div>
  );
}

function Silences({ list, onSaved }: { list: Silence[]; onSaved: () => void }) {
  const [ss, setSs] = useState<Silence[]>(list);
  const [e, setE] = useState<string>();
  useEffect(() => setSs(list), [list]);
  const u = (i: number, p: Partial<Silence>) => setSs(ss.map((c, j) => (j === i ? { ...c, ...p } : c)));
  return (
    <div className="card">
      <table className="tbl tbl-in"><thead><tr><th>Matches (label=value, rule=name)</th><th>Until</th><th>Comment</th><th /></tr></thead>
        <tbody>{ss.map((s, i) => <tr key={i}>
          <td><input value={Object.entries(s.matchers).map(([k, v]) => `${k}=${v}`).join(", ")} onChange={(x) => u(i, { matchers: Object.fromEntries(x.target.value.split(",").map((y) => y.trim().split("=")).filter((p) => p.length === 2 && p[0])) })} /></td>
          <td><Dropdown options={[1, 4, 24, 168].map((h) => ({ value: String(h), label: h < 24 ? `${h} h from now` : `${h / 24} d from now` }))} value="" placeholder={new Date(s.until).toLocaleString(locale(), { dateStyle: "medium", timeStyle: "short" })} onChange={(v) => u(i, { until: new Date(Date.now() + Number(v) * 36e5).toISOString() })} /></td>
          <td><input value={s.comment ?? ""} onChange={(x) => u(i, { comment: x.target.value })} /></td>
          <td><button className="fb-x" onClick={() => setSs(ss.filter((_, j) => j !== i))}>×</button></td></tr>)}</tbody></table>
      <div className="actions mt"><button className="link" onClick={() => setSs([...ss, { matchers: {}, until: new Date(Date.now() + 36e5).toISOString() }])}>+ Silence</button><span className="fb-sp" />
        <button className="btn" onClick={() => api.put("/api/alerts-silences", ss).then(() => { setE(undefined); onSaved(); }).catch((x) => setE(x.message))}>Save</button></div>
      <Err e={e} />
    </div>
  );
}
