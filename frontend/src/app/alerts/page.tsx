"use client";
// Alert rules: list with live state, rule editor using the same query
// builder as Explore, contact points and silences.
import { locale, t } from "@/lib/i18n";
import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { durWords, LabelInfo, put, resolved } from "@/lib/logql";
import { LIST, PAIRS } from "@/lib/many";
import { useLoad } from "@lowcode/core/useLoad";
import { useDialog } from "@lowcode/ui/useDialog";
import ManyInput from "@/components/obs/ManyInput";
import QueryEditor from "@/components/obs/QueryEditor";
import Dropdown from "@lowcode/ui/Dropdown";
import Nothing from "@/components/Nothing";
import { Err, Field, Page } from "@/components/ui";
import { SourcePick, useSources } from "@/components/obs/Panel";
import { REDUCE } from "@/components/obs/viz";

type Rule = { id?: string; source?: string; name: string; query: string; reduce?: string; op: string; threshold: number; every?: string; for?: string; noData?: string; labels?: Record<string, string>; message?: string; contacts?: string[]; paused?: boolean };
type View = Rule & { status: { state: string; since: string; value: number; labels?: Record<string, string>; lastEval: string; error?: string } };
type Contact = { id?: string; name: string; emails?: string[]; webhook?: string };
type Silence = { id?: string; matchers: Record<string, string>; until: string; comment?: string };
type Obs = { contacts?: Contact[]; silences?: Silence[] };
type Hook = { id: string; /** the name contacts hold */ key?: string; name: string };

const TABS = [["rules", "Rules"], ["contacts", "Contact points"], ["silences", "Silences"]] as const;
const STATE_CLS: Record<string, string> = { firing: "al-fire", pending: "al-pend", normal: "al-ok", error: "al-fire", paused: "al-off", silenced: "al-off", nodata: "al-pend" };
const STATE: Record<string, string> = { firing: "Alerting", pending: "Condition met, waiting", normal: "Normal", error: "Error", paused: "Paused for now", silenced: "Silenced", nodata: "No data" };
const OPS = [[">", "above"], [">=", "at or above"], ["<", "below"], ["<=", "at or below"], ["==", "equal to"], ["!=", "not equal to"]] as const;
const blank: Rule = { name: "", query: "", reduce: "last", op: ">", threshold: 0, every: "1m", for: "5m", noData: "ok", contacts: [] };
const NONE: never[] = []; // always the same one: a new list would wipe rows that are not saved yet
const times = (l: string[]) => l.map((x) => ({ value: x, label: durWords(x) }));

export default function AlertsPage() {
  const [tab, setTab] = useState<(typeof TABS)[number][0]>("rules");
  const { data: rules, reload, error } = useLoad(() => api.get<View[]>("/api/alerts"));
  const { data: obs, reload: reloadObs } = useLoad(() => api.get<Obs>("/api/observability"));
  const { data: hooks } = useLoad(() => api.get<Hook[]>("/api/webhooks").catch(() => [] as Hook[]));
  const [edit, setEdit] = useState<Rule | null>(null);
  const [e, setE] = useState<string>();
  const dlg = useDialog();
  useEffect(() => { const h = setInterval(reload, 15000); return () => clearInterval(h); }, [reload]);
  const run = (p: Promise<unknown>) => p.then(() => { setE(undefined); reload(); }).catch((x) => setE(x.message));
  const remove = async (r: View) => { if (await dlg.confirm(`${t("Delete rule")} “${r.name}”?`, { ok: t("Delete"), danger: true })) run(api.del(`/api/alerts/${r.id}`)); };
  return (
    <Page title={t("Alert rules")} actions={tab === "rules" && !edit && <button className="btn" onClick={() => setEdit({ ...blank })}>{t("New alert rule")}</button>}>
      {dlg.node}
      <div className="tabs" role="tablist">{TABS.map(([k, l]) => <button key={k} role="tab" aria-selected={tab === k} className={tab === k ? "on" : ""} onClick={() => { setTab(k); setE(undefined); }}>{t(l)}</button>)}</div>
      <Err e={e ?? error} />
      {tab === "rules" && (edit ? <RuleEditor r={edit} contacts={obs?.contacts ?? []} onClose={() => setEdit(null)} onSaved={() => { setEdit(null); reload(); }} />
        : rules !== undefined && !rules?.length ? <Nothing title={t("No alert rule yet")}>{t("A rule tells people when a figure goes too high or too low, such as cases past their due date. First add who is told under Contact points, then press New alert rule.")}</Nothing>
        : !!rules && <div className="tbl-wrap"><table className="tbl">
          <thead><tr><th>{t("State")}</th><th>{t("Rule")}</th><th>{t("Query and condition")}</th><th className="r">{t("Value")}</th><th>{t("Must last")}</th><th>{t("Sends to")}</th><th><span className="sr">{t("Actions")}</span></th></tr></thead>
          <tbody>
            {rules.map((r) => (
              <tr key={r.id}>
                <td><span className={"al-st " + (STATE_CLS[r.status.state] ?? "")}>{t(STATE[r.status.state] ?? r.status.state)}</span>{r.status.since && r.status.state !== "normal" && <div className="small muted">{put(t("since {time}"), { time: new Date(r.status.since).toLocaleTimeString(locale()) })}</div>}</td>
                <td><button className="link" onClick={() => setEdit(r)}>{r.name}</button>{r.status.error && <div className="small late-t">{r.status.error}</div>}</td>
                <td className="mono small">{r.query} <b>{r.op} {r.threshold}</b></td>
                <td className="r">{r.status.lastEval && !r.status.lastEval.startsWith("0001") ? +r.status.value.toFixed(3) : "—"}</td>
                <td className="nw">{durWords(r.for || "0s")}</td>
                <td>{(r.contacts ?? []).map((c) => obs?.contacts?.find((x) => x.id === c)?.name ?? c).join(", ") || <span className="muted">—</span>}</td>
                <td className="nw"><button className="btn-s" onClick={() => run(api.put(`/api/alerts/${r.id}`, { ...r, paused: !r.paused }))}>{r.paused ? t("Resume") : t("Pause")}</button>
                  <button className="btn-s danger" onClick={() => remove(r)}>{t("Delete")}</button></td>
              </tr>
            ))}
          </tbody>
        </table></div>
      )}
      {tab === "contacts" && <Contacts list={obs?.contacts ?? NONE} hooks={hooks ?? NONE} onSaved={reloadObs} />}
      {tab === "silences" && <Silences list={obs?.silences ?? NONE} onSaved={reloadObs} />}
    </Page>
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
      <section className="card"><h3>1, {t("Query")}</h3>
        {sources.length > 0 && <div className="pe-src"><SourcePick sources={sources} value={r.source ?? ""} onChange={(v) => u({ source: v || undefined })} /></div>}
        <QueryEditor value={r.query} onChange={(q) => u({ query: q })} labels={labels} metricOnly onRun={preview} sql={sources.find((x) => x.id === r.source)?.kind === "postgres"} />
      </section>
      <section className="card"><h3>2, {t("Condition")}</h3>
        <div className="row3">
          <Field label={t("Value to check, for each series")}><Dropdown options={REDUCE.map((x) => ({ value: x.value, label: t(x.label) }))} value={r.reduce ?? "last"} onChange={(v) => u({ reduce: v })} /></Field>
          <Field label={t("Alert when it is")}><Dropdown options={OPS.map(([value, l]) => ({ value, label: t(l) }))} value={r.op} onChange={(v) => u({ op: v })} /></Field>
          <Field label={t("Compared with")}><input inputMode="decimal" value={r.threshold} onChange={(x) => u({ threshold: Number(x.target.value) })} /></Field>
        </div>
        <button className="btn-s" onClick={preview}>{t("Try it now")}</button>
        {prev && <div role="status" className={"small " + (prev.firing ? "late-t" : "th-ok")}>{prev.noData ? t("No data for this query now.") : put(prev.firing ? t("Now {value}: this would alert") : t("Now {value}: normal"), { value: +prev.value.toFixed(3) })}{prev.labels && Object.keys(prev.labels).length ? `, ${Object.entries(prev.labels).map(([k, v]) => `${k}=${v}`).join(", ")}` : ""}</div>}
      </section>
      <section className="card"><h3>3, {t("How often it is checked")}</h3>
        <div className="row3">
          <Field label={t("Check every")}><Dropdown allowCustom fmt={durWords} options={times(["10s", "30s", "1m", "5m", "15m"])} value={r.every ?? "1m"} onChange={(v) => u({ every: v })} /></Field>
          <Field label={t("Alert once it has lasted")}><Dropdown allowCustom fmt={durWords} options={times(["0s", "1m", "5m", "10m", "30m"])} value={r.for ?? "0s"} onChange={(v) => u({ for: v })} /></Field>
          <Field label={t("When there is no data")}><Dropdown options={[{ value: "ok", label: t("Normal") }, { value: "alerting", label: t("Alerting") }, { value: "keep", label: t("Keep last state") }]} value={r.noData ?? "ok"} onChange={(v) => u({ noData: v })} /></Field>
        </div>
      </section>
      <section className="card"><h3>4, {t("Name, labels and message")}</h3>
        <Field label={t("Name of the rule")}><input value={r.name} onChange={(x) => u({ name: x.target.value })} /></Field>
        <div className="fld"><span className="fld-l">{t("Labels")}</span>
          <div className="pe-row">{Object.entries(r.labels ?? {}).map(([k, v]) => <span key={k} className="wq-chip">{k}={v}<button aria-label={`${t("Remove")} ${k}`} onClick={() => { const l = { ...(r.labels ?? {}) }; delete l[k]; u({ labels: l }); }}>×</button></span>)}
            <input placeholder={t("Label name")} aria-label={t("Label name")} value={lk} onChange={(x) => setLk(x.target.value)} /><input placeholder={t("Label value")} aria-label={t("Label value")} value={lv} onChange={(x) => setLv(x.target.value)} />
            <button className="btn-s" disabled={!lk || !lv} onClick={() => { u({ labels: { ...(r.labels ?? {}), [lk]: lv } }); setLk(""); setLv(""); }}>{t("Add label")}</button></div></div>
        <Field label={t("Message")} hint={t("{{ $value }} becomes the value, {{ $labels.name }} the label of that name.")}><input value={r.message ?? ""} placeholder="{{ $labels.connector }}: {{ $value }}" onChange={(x) => u({ message: x.target.value })} /></Field>
      </section>
      <section className="card"><h3>5, {t("Who is told")}</h3>
        <Field label={t("Contact points")} hint={contacts.length ? undefined : t("No contact points yet. Add them under Contact points.")}><Dropdown multiple options={contacts.map((c) => ({ value: c.id!, label: c.name }))} value={r.contacts ?? []} onChange={(v: string[]) => u({ contacts: v })} placeholder={t("Choose")} /></Field>
      </section>
      <Err e={e} />
      <div className="actions"><button className="btn" disabled={!r.name || !r.query} onClick={save}>{t("Save rule")}</button><button className="btn-s" onClick={onClose}>{t("Cancel")}</button></div>
    </div>
  );
}

function Contacts({ list, hooks, onSaved }: { list: Contact[]; hooks: Hook[]; onSaved: () => void }) {
  const [cs, setCs] = useState<Contact[]>(list);
  const [e, setE] = useState<string>();
  const dlg = useDialog();
  useEffect(() => setCs(list), [list]);
  const u = (i: number, p: Partial<Contact>) => setCs(cs.map((c, j) => (j === i ? { ...c, ...p } : c)));
  // one that was never saved goes at once
  const remove = async (i: number) => { if (!cs[i].id || await dlg.confirm(`${t("Delete the contact point")} “${cs[i].name}”?`, { ok: t("Delete"), danger: true, body: <p>{t("It is gone once you press Save.")}</p> })) setCs(cs.filter((_, j) => j !== i)); };
  return (
    <div className="card">
      {dlg.node}
      {!cs.length ? <Nothing title={t("Nobody is told yet")}>{t("Add who gets an e-mail when a rule alerts.")}</Nothing>
        : <div className="tbl-wrap"><table className="tbl tbl-in"><thead><tr><th>{t("Name")}</th><th>{t("E-mail addresses")}</th><th>{t("Webhook")}</th><th><span className="sr">{t("Actions")}</span></th></tr></thead>
        <tbody>{cs.map((c, i) => <tr key={i}>
          <td><input aria-label={t("Name")} value={c.name} onChange={(x) => u(i, { name: x.target.value })} /></td>
          <td><ManyInput kind={LIST} label={t("E-mail addresses")} value={c.emails ?? NONE} placeholder="a@example.com, b@example.com" onChange={(emails) => u(i, { emails })} /></td>
          <td><Dropdown options={[{ value: "", label: t("None") }, ...hooks.map((h) => ({ value: h.key ?? h.id, label: h.name }))]} value={c.webhook ?? ""} placeholder={t("None")} onChange={(v) => u(i, { webhook: v || undefined })} /></td>
          <td><button className="fb-x" aria-label={`${t("Remove")} ${c.name}`} onClick={() => remove(i)}>×</button></td></tr>)}</tbody></table></div>}
      <div className="actions mt"><button className="link" onClick={() => setCs([...cs, { name: "" }])}>+ {t("Add a contact point")}</button><span className="fb-sp" />
        <button className="btn" onClick={() => api.put("/api/alerts-contacts", cs).then(() => { setE(undefined); onSaved(); }).catch((x) => setE(x.message))}>{t("Save")}</button></div>
      <Err e={e} />
    </div>
  );
}

function Silences({ list, onSaved }: { list: Silence[]; onSaved: () => void }) {
  const [ss, setSs] = useState<Silence[]>(list);
  const [e, setE] = useState<string>();
  const dlg = useDialog();
  useEffect(() => setSs(list), [list]);
  const u = (i: number, p: Partial<Silence>) => setSs(ss.map((c, j) => (j === i ? { ...c, ...p } : c)));
  const remove = async (i: number) => { if (!ss[i].id || await dlg.confirm(t("Delete this silence?"), { ok: t("Delete"), danger: true, body: <p>{t("It is gone once you press Save.")}</p> })) setSs(ss.filter((_, j) => j !== i)); };
  return (
    <div className="card">
      {dlg.node}
      {!ss.length ? <Nothing title={t("Alerts are never quiet")}>{t("Add a time in which nobody is told, for example while the system is maintained.")}</Nothing>
        : <><p className="small muted">{t("Which alerts are kept quiet: write label=value, or rule=name of the rule. Several, separated by commas, must all fit.")}</p>
        <div className="tbl-wrap"><table className="tbl tbl-in"><thead><tr><th>{t("Alerts kept quiet")}</th><th>{t("Quiet until")}</th><th>{t("Note")}</th><th><span className="sr">{t("Actions")}</span></th></tr></thead>
        <tbody>{ss.map((s, i) => <tr key={i}>
          <td><ManyInput kind={PAIRS} label={t("Alerts kept quiet")} placeholder="connector=mail, rule=…" value={s.matchers} onChange={(matchers) => u(i, { matchers })} /></td>
          <td><Dropdown options={[1, 4, 24, 168].map((h) => ({ value: String(h), label: put(t("{time} from now"), { time: durWords(h < 24 ? `${h}h` : `${h / 24}d`) }) }))} value="" placeholder={new Date(s.until).toLocaleString(locale(), { dateStyle: "medium", timeStyle: "short" })} onChange={(v) => u(i, { until: new Date(Date.now() + Number(v) * 36e5).toISOString() })} /></td>
          <td><input aria-label={t("Note")} value={s.comment ?? ""} onChange={(x) => u(i, { comment: x.target.value })} /></td>
          <td><button className="fb-x" aria-label={t("Remove")} onClick={() => remove(i)}>×</button></td></tr>)}</tbody></table></div></>}
      <div className="actions mt"><button className="link" onClick={() => setSs([...ss, { matchers: {}, until: new Date(Date.now() + 36e5).toISOString() }])}>+ {t("Add a silence")}</button><span className="fb-sp" />
        <button className="btn" onClick={() => api.put("/api/alerts-silences", ss).then(() => { setE(undefined); onSaved(); }).catch((x) => setE(x.message))}>{t("Save")}</button></div>
      <Err e={e} />
    </div>
  );
}
