"use client";
// Explore: query the event log like Loki. Label browser, builder or code
// queries (several at once), log volume, lines with details and context,
// detected fields, patterns, metric charts, live tail, split view, history.
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useRouter } from "@/lib/nav";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import {
  exprToString, interpolate, jsonLine, LabelInfo, LogQuery, LogResult, logToString, parseQuery, put, Query, resolved, seriesName, stepWords, TimeRange, LEVEL_COLORS,
} from "@/lib/logql";
import QueryEditor from "@/components/obs/QueryEditor";
import TimePicker from "@/components/obs/TimePicker";
import LogsView, { Derived, LogOpts } from "@/components/obs/logs";
import { colorize, SeriesTable, TimeChart } from "@/components/obs/viz";
import { SourcePick, useSources } from "@/components/obs/Panel";
import Dropdown from "@lowcode/ui/Dropdown";
import Modal from "@lowcode/ui/Modal";
import Nothing from "@/components/Nothing";
import { Err, Page } from "@/components/ui";

type Q = { ref: string; expr: string; hide?: boolean; legend?: string; source?: string };
const REFS = "ABCDEFGHIJ";
const VIEWS = [["logs", "Logs"], ["table", "Table"], ["raw", "Raw text"]] as const;
const HKEY = "cm.explore.history";

function history(): string[] { try { return JSON.parse(localStorage.getItem(HKEY) ?? "[]"); } catch { return []; } }
function remember(q: string) { try { localStorage.setItem(HKEY, JSON.stringify([q, ...history().filter((x) => x !== q)].slice(0, 50))); } catch { /* storage off */ } }

/** Adds a label matcher or a field filter to a log or metric query. */
async function addFilter(query: string, key: string, value: string, op: "=" | "!=", isLabel: boolean): Promise<string> {
  const q: Query = await parseQuery(query);
  const patch = (lq: LogQuery): LogQuery => {
    if (isLabel) return { ...lq, matchers: [...lq.matchers.filter((m) => !(m.name === key && m.op === op)), { name: key, op, value }] };
    const st = lq.stages ?? [];
    const hasParser = st.some((s) => s.kind === "parser");
    const unwrap = st.filter((s) => s.kind === "unwrap");
    return { ...lq, stages: [...st.filter((s) => s.kind !== "unwrap"), ...(hasParser ? [] : [{ kind: "parser", name: "json" }]), { kind: "label", name: key, op, value }, ...unwrap] };
  };
  if (q.log) return logToString(patch(q.log));
  const walk = (e: NonNullable<Query["metric"]>): NonNullable<Query["metric"]> => e.kind === "range" ? { ...e, log: patch(e.log!) } : { ...e, inner: e.inner && walk(e.inner), l: e.l && walk(e.l), r: e.r && walk(e.r) };
  return exprToString(walk(q.metric!));
}

export default function ExplorePage() {
  const [split, setSplit] = useState<{ q: Q[]; r: TimeRange; s?: string } | null>(null);
  return (
    <Page title={t("Explore")}>
      <div className={"ex" + (split ? " ex-split" : "")}>
        <Pane split={!!split} onSplit={(q, r, s) => setSplit(split ? null : { q, r, s })} primary />
        {split && <Pane split onSplit={() => setSplit(null)} init={split} />}
      </div>
    </Page>
  );
}

function Pane({ split, onSplit, primary, init }: { split: boolean; onSplit: (q: Q[], r: TimeRange, s?: string) => void; primary?: boolean; init?: { q: Q[]; r: TimeRange; s?: string } }) {
  const router = useRouter();
  const [queries, setQueries] = useState<Q[]>(init?.q ?? [{ ref: "A", expr: "" }]);
  const [range, setRange] = useState<TimeRange>(init?.r ?? { from: "now-1h", to: "now" });
  const sources = useSources();
  const [source, setSource] = useState(init?.s ?? "");
  const [labels, setLabels] = useState<LabelInfo[]>([]);
  const [res, setRes] = useState<Record<string, LogResult>>({});
  const [errs, setErrs] = useState<Record<string, string>>({});
  const [live, setLive] = useState(false);
  const [opts, setOpts] = useState<LogOpts>({ wrap: true, time: true });
  const [derived, setDerived] = useState<Derived[]>([]);
  const [tab, setTab] = useState<"logs" | "table" | "raw">("logs");
  const [mview, setMview] = useState<"chart" | "table">("chart");
  const [showHist, setShowHist] = useState(false);
  const [addDash, setAddDash] = useState(false);
  const [lbOpen, setLbOpen] = useState<string | null>(null);
  const [lbSel, setLbSel] = useState<Record<string, string[]>>({});
  const runSeq = useRef(0);

  useEffect(() => {
    if (!primary || typeof window === "undefined") return;
    const p = new URLSearchParams(location.search);
    const q = p.get("q");
    const r = p.get("from") ? { from: p.get("from")!, to: p.get("to") ?? "now" } : null;
    if (r) setRange(r);
    if (p.get("source")) setSource(p.get("source")!);
    if (q) { const qs = [{ ref: "A", expr: q }]; setQueries(qs); setTimeout(() => run(qs, r ?? range, p.get("source") ?? ""), 0); }
  }, [primary]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    const { from, to } = resolved(range);
    api.get<LabelInfo[]>(`/api/logs/labels?source=${source}&from=${from.toISOString()}&to=${to.toISOString()}`).then((x) => setLabels(x ?? [])).catch(() => setLabels([]));
  }, [range, source]);
  useEffect(() => { if (init) run(init.q, init.r, init.s ?? ""); }, []); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => { api.get<{ derivedFields?: Derived[] }>("/api/observability").then((o) => setDerived(o?.derivedFields ?? [])).catch(() => {}); }, []);

  const run = useCallback((qs: Q[] = queries, r: TimeRange = range, src: string = source) => {
    const n = ++runSeq.current;
    const { from, to } = resolved(r);
    const todo = qs.filter((q) => q.expr.trim() && !q.hide);
    todo.forEach((q) => remember(q.expr));
    if (primary && todo[0]) {
      const u = new URL(location.href); u.searchParams.set("q", todo[0].expr); u.searchParams.set("from", r.from); u.searchParams.set("to", r.to);
      if (src) u.searchParams.set("source", src); else u.searchParams.delete("source");
      history_replace(u.toString());
    }
    Promise.all(todo.map((q) => api.post<LogResult>("/api/logs/query", { source: src || undefined, query: interpolate(q.expr, {}), from, to, limit: 1000 })
      .then((x) => [q.ref, x, undefined] as const).catch((e) => [q.ref, undefined, e.message as string] as const)))
      .then((all) => {
        if (n !== runSeq.current) return;
        const rs: Record<string, LogResult> = {}, es: Record<string, string> = {};
        for (const [ref, x, e] of all) { if (x) rs[ref] = x; if (e) es[ref] = e; }
        setRes(rs); setErrs(es);
      });
  }, [queries, range, primary, source]);

  useEffect(() => {
    if (!live) return;
    const h = setInterval(() => run(), 5000);
    return () => clearInterval(h);
  }, [live, run]);

  const { from, to } = resolved(range);
  const logRef = queries.find((q) => res[q.ref]?.kind === "logs")?.ref;
  const logRes = logRef ? res[logRef] : undefined;
  const metricQs = queries.filter((q) => res[q.ref]?.kind === "matrix");
  const metricSeries = metricQs.flatMap((q) => (res[q.ref].series ?? []).map((s) => ({ s, name: seriesName(s, q.legend, metricQs.length > 1 ? q.ref : undefined) })));
  const step = (logRes ?? res[metricQs[0]?.ref])?.stepMs ?? 60000;
  const upd = (i: number, p: Partial<Q>) => setQueries(queries.map((q, j) => (j === i ? { ...q, ...p } : q)));
  const fields = useMemo(() => {
    const m: Record<string, Record<string, number>> = {};
    for (const r of logRes?.rows ?? []) {
      const f = r.fields ?? Object.fromEntries(Object.entries(jsonLine(r.line) ?? {}).map(([k, v]) => [k, typeof v === "object" ? JSON.stringify(v) : String(v)]));
      for (const [k, v] of Object.entries(f)) { if (k in r.labels || k === "msg") continue; (m[k] ??= {})[v] = (m[k][v] ?? 0) + 1; }
    }
    return m;
  }, [logRes]);
  const filter = async (key: string, value: string, op: "=" | "!=", isLabel: boolean) => {
    const i = Math.max(0, queries.findIndex((q) => q.ref === logRef));
    try { const nq = await addFilter(queries[i].expr, key, value, op, isLabel); const next = queries.map((q, j) => (j === i ? { ...q, expr: nq } : q)); setQueries(next); run(next); }
    catch (e) { setErrs({ ...errs, [queries[i].ref]: (e as Error).message }); }
  };
  const zoom = (f: number, t: number) => { const r = { from: new Date(f).toISOString(), to: new Date(t).toISOString() }; setRange(r); run(queries, r); };
  const selector = Object.entries(lbSel).filter(([, v]) => v.length).map(([k, v]) => (v.length === 1 ? `${k}="${v[0]}"` : `${k}=~"${v.join("|")}"`)).join(", ");
  const useSelector = (asRate: boolean) => {
    if (!selector) return;
    const e = asRate ? `sum by (level) (count_over_time({${selector}} [$__auto]))` : `{${selector}}`;
    const next = queries.map((q, i) => (i === 0 ? { ...q, expr: e } : q)); setQueries(next); run(next);
  };

  return (
    <div className="ex-pane">
      <div className="ex-bar">
        {sources.length ? <span className="ex-srcp"><SourcePick sources={sources} value={source} onChange={(v) => { setSource(v); setRes({}); }} /></span> : <b className="ex-src">{t("Case events")}</b>}
        <span className="fb-sp" />
        <TimePicker value={range} onChange={(r) => { setRange(r); run(queries, r); }} />
        <button className="btn-s" onClick={() => setShowHist(!showHist)}>{t("Earlier queries")}</button>
        <button className="btn-s" onClick={() => onSplit(queries, range, source)}>{split ? (primary ? t("Show one side only") : t("Close")) : t("Two side by side")}</button>
        <button className={"btn-s" + (live ? " ex-live" : "")} onClick={() => setLive(!live)}>{live ? t("Stop following") : t("Follow live")}</button>
        <button className="btn-s" onClick={() => setAddDash(true)} disabled={!queries.some((q) => q.expr)}>{t("Add to dashboard")}</button>
        <button className="btn" onClick={() => run()}>{t("Run query")}</button>
      </div>
      <div className="ex-body">
        {!split && sources.find((x) => x.id === source)?.kind !== "postgres" && (
          <aside className="ex-lb">
            <h3>{t("Labels")}</h3>
            {!labels.length && <div className="small muted">{t("No lines in this time range.")}</div>}
            {labels.map((l) => (
              <div key={l.name}>
                <button className={"ex-lname" + (lbOpen === l.name || lbSel[l.name]?.length ? " on" : "")} onClick={() => setLbOpen(lbOpen === l.name ? null : l.name)}>{l.name}<span>{Object.keys(l.values).length}</span></button>
                {(lbOpen === l.name || lbSel[l.name]?.length) && (
                  <div className="ex-vals">{Object.entries(l.values).sort((a, b) => b[1] - a[1]).slice(0, 40).map(([v, c]) => {
                    const on = lbSel[l.name]?.includes(v);
                    return <button key={v} className={on ? "on" : ""} title={put(t("{n} lines"), { n: c.toLocaleString() })} onClick={() => setLbSel({ ...lbSel, [l.name]: on ? lbSel[l.name].filter((x) => x !== v) : [...(lbSel[l.name] ?? []), v] })}>{v}</button>;
                  })}</div>
                )}
              </div>
            ))}
            {selector && <div className="ex-selector"><code>{`{${selector}}`}</code><div><button className="btn-s" onClick={() => useSelector(false)}>{t("Show logs")}</button><button className="btn-s" onClick={() => useSelector(true)}>{t("Show counts over time")}</button><button className="btn-s" onClick={() => setLbSel({})}>{t("Clear")}</button></div></div>}
          </aside>
        )}
        <main className="ex-main">
          {showHist && (
            <div className="card ex-hist">
              <b>{t("Earlier queries")}</b>
              {!history().length && <span className="small muted">{t("No queries yet. Those you run are kept here, on this device.")}</span>}
              {history().map((h) => <button key={h} className="ex-hrow mono" onClick={() => { const next = [{ ...queries[0], expr: h }, ...queries.slice(1)]; setQueries(next); setShowHist(false); run(next); }}>{h}</button>)}
            </div>
          )}
          {queries.map((q, i) => (
            <div key={q.ref} className="card ex-q">
              <QueryEditor refId={q.ref} value={q.expr} sql={sources.find((x) => x.id === source)?.kind === "postgres"} labels={labels} fields={Object.keys(fields)} onChange={(v) => upd(i, { expr: v })} onRun={() => run()}
                hidden={q.hide} onHide={() => upd(i, { hide: !q.hide })} legend={q.legend} onLegend={(v) => upd(i, { legend: v })}
                onRemove={queries.length > 1 ? () => setQueries(queries.filter((_, j) => j !== i)) : undefined}
                onDuplicate={() => setQueries([...queries, { ...q, ref: REFS[queries.length] ?? String(queries.length) }])} />
              <Err e={errs[q.ref]} />
            </div>
          ))}
          <button className="link" onClick={() => setQueries([...queries, { ref: REFS[queries.length] ?? String(queries.length), expr: "" }])}>+ {t("Add query")}</button>

          {metricQs.length > 0 && (
            <section className="card ex-panel">
              <div className="ex-ph"><b>{t("Graph")}</b><span className="small muted">{put(t("{n} series, one point every {time}, drag over the graph to look closer"), { n: metricSeries.length, time: stepWords(step) })}</span><span className="fb-sp" />
                <div className="fb-seg"><button className={mview === "chart" ? "on" : ""} onClick={() => setMview("chart")}>{t("Graph")}</button><button className={mview === "table" ? "on" : ""} onClick={() => setMview("table")}>{t("Table")}</button></div></div>
              {mview === "chart"
                ? <TimeChart series={colorize(metricSeries.map((x) => x.s), metricSeries.map((x) => x.name), {})} from={+from} to={+to} step={step} onZoom={zoom} height={240} />
                : <SeriesTable series={colorize(metricSeries.map((x) => x.s), metricSeries.map((x) => x.name), {})} />}
            </section>
          )}

          {logRes && (
            <>
              <section className="card ex-panel">
                <div className="ex-ph"><b>{t("Number of lines over time")}</b><span className="small muted">{put(t("{n} lines found, {all} read, {ms} ms"), { n: logRes.matched.toLocaleString(), all: logRes.scanned.toLocaleString(), ms: logRes.tookMs })}{logRes.truncated ? ", " + t("There are more lines than one query reads: choose a shorter time.") : ""}</span></div>
                <TimeChart series={(logRes.volume ?? []).map((s) => ({ ...s, name: s.labels.level ?? t("lines"), color: LEVEL_COLORS[s.labels.level ?? ""] ?? "var(--series-2)" }))}
                  from={+from} to={+to} step={logRes.stepMs} opts={{ style: "bars", stack: true }} onZoom={zoom} height={110} />
              </section>
              <section className="card ex-panel">
                <div className="ex-ph"><b>{t("Logs")}</b><span className="small muted">{(logRes.rows ?? []).length < logRes.matched ? put(t("the newest {n}"), { n: (logRes.rows ?? []).length.toLocaleString() }) : ""}</span><span className="fb-sp" />
                  <div className="fb-seg">{VIEWS.map(([x, l]) => <button key={x} className={tab === x ? "on" : ""} onClick={() => setTab(x)}>{t(l)}</button>)}</div>
                  <button className="btn-s" onClick={() => download(logRes, "csv")}>CSV</button><button className="btn-s" onClick={() => download(logRes, "json")}>JSON</button></div>
                {tab === "logs" && <LogsView rows={logRes.rows ?? []} opts={opts} setOpts={setOpts} derived={derived} onFilter={filter} />}
                {tab === "raw" && <pre className="ex-raw">{(logRes.rows ?? []).map((r) => r.line).join("\n")}</pre>}
                {tab === "table" && <LogTable rows={logRes.rows ?? []} />}
              </section>
              <div className="ex-two">
                <section className="card ex-panel">
                  <div className="ex-ph"><b>{t("Fields found")}</b><span className="small muted">{t("open a field to filter by its values")}</span></div>
                  <Fields fields={fields} total={(logRes.rows ?? []).length} onFilter={(k, v, op) => filter(k, v, op, false)}
                    onChart={(k) => { const lq = queries.find((q) => q.ref === logRef)!; const e = `sum by (${k}) (count_over_time(${lq.expr.includes("| json") ? lq.expr : lq.expr + " | json"} [$__auto]))`; const next = [...queries, { ref: REFS[queries.length] ?? "Z", expr: e }]; setQueries(next); run(next); }}
                    onColumn={(k) => setOpts({ ...opts, columns: Array.from(new Set([...(opts.columns ?? []), k])) })} />
                </section>
                <section className="card ex-panel">
                  <div className="ex-ph"><b>{t("Similar lines")}</b><span className="small muted">{t("lines that differ only in places")}</span></div>
                  {!logRes.patterns?.length ? <div className="small muted ob-pad">{t("No similar lines found.")}</div> : <div className="tbl-wrap"><table className="tbl db-tbl"><tbody>{(logRes.patterns ?? []).map((p) => (
                    <tr key={p.pattern}><td className="r">{p.count}</td><td className="mono small">{p.pattern}</td>
                      <td><button className="link small" onClick={() => { const lit = p.pattern.split("<_>").map((x) => x.trim()).filter((x) => x.length > 3).sort((a, b) => b.length - a.length)[0]; if (lit) filterLine(lit); }}>{t("Only lines like this")}</button></td></tr>
                  ))}</tbody></table></div>}
                </section>
              </div>
            </>
          )}
          {!logRes && !metricQs.length && !Object.keys(errs).length && <Nothing title={t("Nothing searched yet")}>{t("Choose a label or write a query above, then press Run query.")}</Nothing>}
        </main>
      </div>
      {addDash && <AddToDashboard queries={queries.filter((q) => q.expr).map((q) => ({ ...q, source: source || undefined }))} logs={!!logRes && !metricQs.length} range={range} onClose={() => setAddDash(false)} onDone={(id) => router.push(`/dashboards/${id}?edit=1`)} />}
    </div>
  );

  function filterLine(text: string) {
    const i = Math.max(0, queries.findIndex((q) => q.ref === logRef));
    parseQuery(queries[i].expr).then((q) => {
      if (!q.log) return;
      const nq = logToString({ ...q.log, stages: [{ kind: "line", op: "|=", value: text }, ...(q.log.stages ?? [])] });
      const next = queries.map((x, j) => (j === i ? { ...x, expr: nq } : x)); setQueries(next); run(next);
    }).catch(() => {});
  }
}

function history_replace(u: string) { try { window.history.replaceState(null, "", u); } catch { /* ignore */ } }

function Fields({ fields, total, onFilter, onChart, onColumn }: { fields: Record<string, Record<string, number>>; total: number; onFilter: (k: string, v: string, op: "=" | "!=") => void; onChart: (k: string) => void; onColumn: (k: string) => void }) {
  const [open, setOpen] = useState<string | null>(null);
  const keys = Object.keys(fields).sort((a, b) => sum(fields[b]) - sum(fields[a]));
  if (!keys.length) return <div className="small muted ob-pad">{t("No fields found in these lines.")}</div>;
  return (
    <div className="ex-fields">
      {keys.map((k) => {
        const vals = Object.entries(fields[k]).sort((a, b) => b[1] - a[1]);
        const nums = vals.map(([v]) => Number(v)).filter((n) => !isNaN(n));
        const numeric = nums.length === vals.length && vals.length > 0;
        const cover = Math.round((sum(fields[k]) / Math.max(1, total)) * 100);
        return (
          <div key={k} className={"ex-f" + (open === k ? " open" : "")}>
            <button className="ex-fh" onClick={() => setOpen(open === k ? null : k)}><b>{k}</b><span className="small muted">{numeric ? put(t("numbers {from}–{to}"), { from: Math.min(...nums), to: Math.max(...nums) }) : put(t("{n} values"), { n: vals.length })}, {cover}%</span><span className="ex-cov"><i style={{ width: `${cover}%` }} /></span></button>
            {open === k && (
              <div className="ex-fv">
                {vals.slice(0, 8).map(([v, c]) => <div key={v}><span className="mono small">{v}</span><span className="small muted">{c}</span><button title={t("Only this value")} aria-label={t("Only this value")} onClick={() => onFilter(k, v, "=")}>⊕</button><button title={t("Without this value")} aria-label={t("Without this value")} onClick={() => onFilter(k, v, "!=")}>⊖</button></div>)}
                <div><button className="link small" onClick={() => onColumn(k)}>{t("Show as column")}</button><button className="link small" onClick={() => onChart(k)}>{put(t("Graph by {name}"), { name: k })}</button></div>
              </div>
            )}
          </div>
        );
      })}
    </div>
  );
}

const sum = (m: Record<string, number>) => Object.values(m).reduce((a, b) => a + b, 0);

function LogTable({ rows }: { rows: LogResult["rows"] & object }) {
  const keys = Array.from(new Set(rows.flatMap((r) => [...Object.keys(r.labels), ...Object.keys(r.fields ?? jsonLine(r.line) ?? {})]))).slice(0, 14);
  return <div className="db-scroll"><table className="tbl db-tbl"><thead><tr><th>{t("Time")}</th>{keys.map((k) => <th key={k}>{k}</th>)}</tr></thead>
    <tbody>{rows.map((r, i) => { const j = jsonLine(r.line) ?? {}; return <tr key={i}><td className="nw">{new Date(r.at).toLocaleString("sv-SE")}</td>{keys.map((k) => <td key={k}>{r.labels[k] ?? r.fields?.[k] ?? (j[k] == null ? "" : String(j[k]))}</td>)}</tr>; })}</tbody></table></div>;
}

function download(r: LogResult, kind: "csv" | "json") {
  const rows = r.rows ?? [];
  let body: string;
  if (kind === "json") body = JSON.stringify(rows, null, 2);
  else {
    const keys = Array.from(new Set(rows.flatMap((x) => Object.keys(x.labels))));
    const esc = (s: string) => `"${s.replace(/"/g, '""')}"`;
    body = ["time," + keys.join(",") + ",line", ...rows.map((x) => [x.at, ...keys.map((k) => x.labels[k] ?? ""), x.line].map(esc).join(","))].join("\n");
  }
  const a = document.createElement("a");
  a.href = URL.createObjectURL(new Blob([body], { type: kind === "json" ? "application/json" : "text/csv" }));
  a.download = `logs.${kind}`; a.click();
}

function AddToDashboard({ queries, logs, range, onClose, onDone }: { queries: Q[]; logs: boolean; range: TimeRange; onClose: () => void; onDone: (id: string) => void }) {
  const [dashes, setDashes] = useState<{ id: string; name: string }[]>([]);
  const [pick, setPick] = useState("new");
  const [title, setTitle] = useState(logs ? "Logs" : "Events");
  const [e, setE] = useState<string>();
  useEffect(() => { api.get<{ id: string; name: string }[]>("/api/dashboards").then((x) => setDashes(x ?? [])).catch(() => {}); }, []);
  const save = async () => {
    try {
      const panel = { type: "query", title, w: 12, viz: logs ? "logs" : "timeseries", queries: queries.map((q) => ({ ref: q.ref, expr: q.expr, legend: q.legend, source: q.source })), pos: { x: 0, y: 999, w: 24, h: 8 } };
      let d: any = pick === "new" ? { name: "New dashboard", widgets: [], from: range.from, to: range.to } : await api.get(`/api/dashboards/${pick}`);
      if (d.draft) d = { ...d.draft.content, rev: d.rev }; // an official one: onto the change that is being made
      d = { ...d, widgets: [...(d.widgets ?? []), panel] };
      const saved = await api.put<{ id: string }>(`/api/dashboards/${pick === "new" ? "new" : pick}`, d);
      onDone(saved.id);
    } catch (x) { setE((x as Error).message); }
  };
  return (
    <Modal title={t("Add to dashboard")} onClose={onClose} footer={<><button className="btn-s" onClick={onClose}>{t("Cancel")}</button><button className="btn" onClick={save}>{t("Add panel")}</button></>}>
      <label className="fb-prop"><span>{t("Dashboard")}</span><Dropdown options={[{ value: "new", label: t("New dashboard") }, ...dashes.map((d) => ({ value: d.id, label: d.name }))]} value={pick} onChange={setPick} /></label>
      <label className="fb-prop"><span>{t("Panel title")}</span><input value={title} onChange={(x) => setTitle(x.target.value)} /></label>
      <Err e={e} />
    </Modal>
  );
}
