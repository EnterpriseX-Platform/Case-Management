"use client";
// Query editor with two modes that stay in sync: a builder made of
// dropdowns (labels, values and fields come from the data) and code.
import { useEffect, useMemo, useRef, useState } from "react";
import Dropdown from "@/components/Dropdown";
import {
  AGG_OPS, Expr, exprToString, FIELD_OPS, LabelInfo, LINE_OPS, LogQuery, logToString, MATCH_OPS, PARSERS, parseQuery, Query, RANGE_FNS, Stage,
} from "@/lib/logql";

type Metric = { fn: string; range: string; param?: number; unwrap?: string; agg?: string; by: string[]; aggParam?: number };
type Model = { log: LogQuery; metric: Metric | null };

const FORMAT = ["line_format", "label_format", "drop", "keep", "decolorize"];

function toModel(q: Query): Model | null {
  if (q.log) return { log: q.log, metric: null };
  let e = q.metric!;
  let agg: string | undefined, by: string[] = [], aggParam: number | undefined;
  if (e.kind === "agg" && !e.without) { agg = e.fn; by = e.by ?? []; aggParam = e.hasParam ? e.param : undefined; e = e.inner!; }
  if (e.kind !== "range") return null;
  const stages = (e.log!.stages ?? []).filter((s) => s.kind !== "unwrap");
  const uw = (e.log!.stages ?? []).find((s) => s.kind === "unwrap");
  return { log: { matchers: e.log!.matchers, stages }, metric: { fn: e.fn!, range: e.range!, param: e.hasParam ? e.param : undefined, unwrap: uw?.name, agg, by, aggParam } };
}

function canonical(stages: Stage[]) {
  const g = (k: (s: Stage) => boolean) => stages.filter(k);
  return [...g((s) => s.kind === "line"), ...g((s) => s.kind === "parser"), ...g((s) => s.kind === "label"), ...g((s) => FORMAT.includes(s.kind))];
}

function fromModel(m: Model): string {
  const log: LogQuery = { matchers: m.log.matchers, stages: canonical(m.log.stages ?? []) };
  if (!m.metric) return logToString(log);
  const mt = m.metric;
  const withUnwrap: LogQuery = mt.unwrap ? { ...log, stages: [...(log.stages ?? []), { kind: "unwrap", name: mt.unwrap }] } : log;
  let e: Expr = { kind: "range", fn: mt.fn, range: mt.range || "$__auto", log: withUnwrap, ...(mt.fn === "quantile_over_time" ? { hasParam: true, param: mt.param ?? 0.95 } : {}) };
  if (mt.agg) e = { kind: "agg", fn: mt.agg, by: mt.by, inner: e, ...(mt.agg === "topk" || mt.agg === "bottomk" ? { hasParam: true, param: mt.aggParam ?? 5 } : {}) };
  return exprToString(e);
}

export function explain(m: Model): string[] {
  const out: string[] = [];
  out.push("Select lines whose labels match: " + m.log.matchers.map((x) => `${x.name} ${({ "=": "is", "!=": "is not", "=~": "matches", "!~": "does not match" } as Record<string, string>)[x.op]} "${x.value}"`).join(" and ") + ".");
  for (const s of canonical(m.log.stages ?? [])) {
    if (s.kind === "line") out.push(`Keep lines that ${LINE_OPS.find((o) => o.value === s.op)?.label} "${[s.value, ...(s.names ?? [])].join('" or "')}".`);
    if (s.kind === "parser") out.push(`Extract fields with the ${s.name} parser${s.value ? ` (${s.value})` : ""}.`);
    if (s.kind === "label") out.push(`Keep lines where field ${s.name} ${s.op} ${s.value}.`);
    if (s.kind === "line_format") out.push(`Rewrite each line as: ${s.value}`);
    if (s.kind === "label_format") out.push(`Rename or set fields: ${(s.names ?? []).join(", ")}.`);
    if (s.kind === "drop" || s.kind === "keep") out.push(`${s.kind === "drop" ? "Remove" : "Keep only"} fields ${(s.names ?? []).join(", ")}.`);
  }
  if (m.metric) {
    out.push(`For each time step, ${RANGE_FNS.find((f) => f.value === m.metric!.fn)?.label.toLowerCase()}${m.metric.unwrap ? ` "${m.metric.unwrap}"` : ""} over the last ${m.metric.range === "$__auto" ? "step" : m.metric.range}.`);
    if (m.metric.agg) out.push(`Combine series with ${m.metric.agg}${m.metric.by.length ? ` by ${m.metric.by.join(", ")}` : ""}.`);
  }
  return out;
}

export default function QueryEditor({ value, onChange, onRun, labels, fields = [], refId, logsAllowed = true, metricOnly, onRemove, onDuplicate, hidden, onHide, legend, onLegend, sql }: {
  value: string; onChange: (q: string) => void; onRun?: () => void; labels: LabelInfo[]; fields?: string[]; refId?: string; sql?: boolean;
  logsAllowed?: boolean; metricOnly?: boolean; onRemove?: () => void; onDuplicate?: () => void; hidden?: boolean; onHide?: () => void;
  legend?: string; onLegend?: (s: string) => void;
}) {
  const [mode, setMode] = useState<"builder" | "code">(sql ? "code" : "builder");
  const [model, setModel] = useState<Model | null>(null);
  const [err, setErr] = useState<string>();
  const [why, setWhy] = useState(false);
  const last = useRef<string | null>(null);
  const sqlRef = useRef(sql);
  sqlRef.current = sql;
  useEffect(() => {
    if (sql) { setMode("code"); setErr(undefined); last.current = null; return; }
    if (value === last.current) return;
    last.current = value;
    if (!value.trim()) { setModel({ log: { matchers: [], stages: [] }, metric: metricOnly ? { fn: "count_over_time", range: "$__auto", by: [], agg: "sum" } : null }); setErr(undefined); return; }
    const asked = value;
    parseQuery(value).then((q) => { if (sqlRef.current || last.current !== asked) return; const m = toModel(q); setModel(m); setErr(undefined); if (!m) setMode("code"); })
      .catch((e) => { if (sqlRef.current || last.current !== asked) return; setErr(e.message); setMode("code"); });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [value, sql]);
  const set = (m: Model) => { setModel(m); if (!m.log.matchers.length) return; const s = fromModel(m); last.current = s; onChange(s); setErr(undefined); };
  const labelOpts = labels.map((l) => ({ value: l.name, label: l.name, hint: String(Object.keys(l.values).length) }));
  const valuesOf = (n: string) => Object.entries(labels.find((l) => l.name === n)?.values ?? {}).sort((a, b) => b[1] - a[1]).map(([v, c]) => ({ value: v, label: v, hint: String(c) }));
  const fieldOpts = useMemo(() => Array.from(new Set([...fields, ...labels.map((l) => l.name)])).map((f) => ({ value: f, label: f })), [fields, labels]);
  const stages = model?.log.stages ?? [];
  const setStages = (fn: (s: Stage[]) => Stage[]) => model && set({ ...model, log: { ...model.log, stages: fn(stages) } });
  const updStage = (st: Stage, p: Partial<Stage>) => setStages((ss) => ss.map((x) => (x === st ? { ...x, ...p } : x)));
  const rmStage = (st: Stage) => setStages((ss) => ss.filter((x) => x !== st));
  const group = (kinds: string[]) => stages.filter((s) => kinds.includes(s.kind));
  const isMetric = !!model?.metric;
  const toggleMetric = (m: boolean) => model && set({ ...model, metric: m ? { fn: "count_over_time", range: "$__auto", agg: "sum", by: [] } : null });

  return (
    <div className={"qe" + (hidden ? " qe-hidden" : "")}>
      <div className="qe-h">
        {refId && <b className="qe-id">{refId}</b>}
        {sql ? <span className="small muted">SQL</span> : <div className="fb-seg"><button className={mode === "builder" ? "on" : ""} disabled={!model} onClick={() => setMode("builder")}>Builder</button><button className={mode === "code" ? "on" : ""} onClick={() => setMode("code")}>Code</button></div>}
        {mode === "builder" && model && !metricOnly && logsAllowed && <div className="fb-seg"><button className={!isMetric ? "on" : ""} onClick={() => toggleMetric(false)}>Logs</button><button className={isMetric ? "on" : ""} onClick={() => toggleMetric(true)}>Metric</button></div>}
        {mode === "builder" && model && <button className={"ob-ck" + (why ? " on" : "")} onClick={() => setWhy(!why)}>Explain</button>}
        {onLegend && (isMetric || sql) && <input className="qe-legend" placeholder="Legend, e.g. {{level}}" value={legend ?? ""} onChange={(e) => onLegend(e.target.value)} />}
        <span className="fb-sp" />
        {onDuplicate && <button className="btn-s" onClick={onDuplicate}>Duplicate</button>}
        {onHide && <button className="btn-s" onClick={onHide}>{hidden ? "Show" : "Hide"}</button>}
        {onRemove && <button className="btn-s danger" onClick={onRemove}>Remove</button>}
      </div>
      {mode === "code" || !model || sql ? (
        <>
          <textarea className="qe-code" rows={Math.min(8, Math.max(2, value.split("\n").length))} value={value} spellCheck={false}
            placeholder={sql ? "SELECT $__timeGroup(created_at) AS time, status, count(*) FROM orders WHERE $__timeFilter(created_at) GROUP BY 1, 2" : '{level="error"} |= "text" | json'} onChange={(e) => { last.current = ""; onChange(e.target.value); }}
            onKeyDown={(e) => { if (e.key === "Enter" && (e.metaKey || e.ctrlKey || e.shiftKey)) { e.preventDefault(); onRun?.(); } }} />
          {sql ? <div className="qe-sugg mono small">{["$__timeFilter(col)", "$__timeGroup(col)", "$__timeFrom", "$__timeTo", "$__interval"].map((m) => <button key={m} className="wq-chip" onClick={() => onChange(value + (value.endsWith(" ") || !value ? "" : " ") + m)}>{m}</button>)}</div> :
          <div className="qe-sugg">{labelOpts.slice(0, 14).map((l) => <button key={l.value} className="wq-chip" onClick={() => onChange(value + (value.trim() ? "" : "{") + l.value)}>{l.value}</button>)}</div>}
        </>
      ) : (
        <div className="qe-b">
          <Row k="Label filters">
            {model.log.matchers.map((m, i) => (
              <span key={i} className="qe-op">
                <Dropdown options={labelOpts} value={m.name} onChange={(v) => set({ ...model, log: { ...model.log, matchers: model.log.matchers.map((x, j) => (j === i ? { ...x, name: v, value: "" } : x)) } })} allowCustom placeholder="label" />
                <Dropdown options={MATCH_OPS.map((o) => ({ value: o, label: o }))} value={m.op} onChange={(v) => set({ ...model, log: { ...model.log, matchers: model.log.matchers.map((x, j) => (j === i ? { ...x, op: v } : x)) } })} />
                <Dropdown options={valuesOf(m.name)} value={m.op.includes("~") ? m.value.split("|").filter(Boolean) : m.value} multiple={m.op.includes("~")} allowCustom placeholder="value"
                  onChange={(v: string | string[]) => set({ ...model, log: { ...model.log, matchers: model.log.matchers.map((x, j) => (j === i ? { ...x, value: Array.isArray(v) ? v.join("|") : v } : x)) } })} />
                <button className="fb-x" aria-label="Remove" onClick={() => set({ ...model, log: { ...model.log, matchers: model.log.matchers.filter((_, j) => j !== i) } })}>×</button>
              </span>
            ))}
            <AddPick label="+ Label filter" options={labelOpts} onPick={(n) => set({ ...model, log: { ...model.log, matchers: [...model.log.matchers, { name: n, op: "=", value: valuesOf(n)[0]?.value ?? "" }] } })} />
          </Row>
          <Row k="Line filters">
            {group(["line"]).map((s, i) => (
              <span key={i} className="qe-op">
                <Dropdown options={LINE_OPS} value={s.op} onChange={(v) => updStage(s, { op: v })} />
                <input value={s.value ?? ""} onChange={(e) => updStage(s, { value: e.target.value })} placeholder="text" />
                <button className="fb-x" aria-label="Remove" onClick={() => rmStage(s)}>×</button>
              </span>
            ))}
            <button className="link small" onClick={() => setStages((ss) => [...ss, { kind: "line", op: "|=", value: "" }])}>+ Line filter</button>
          </Row>
          <Row k="Parse">
            {group(["parser"]).map((s, i) => (
              <span key={i} className="qe-op">
                <Dropdown options={PARSERS.map((p) => ({ value: p, label: p }))} value={s.name} onChange={(v) => updStage(s, { name: v, value: v === "regexp" ? "(?P<name>\\w+)" : v === "pattern" ? "<_> <field> <_>" : undefined })} />
                {(s.name === "regexp" || s.name === "pattern") && <input className="mono" value={s.value ?? ""} onChange={(e) => updStage(s, { value: e.target.value })} />}
                <button className="fb-x" aria-label="Remove" onClick={() => rmStage(s)}>×</button>
              </span>
            ))}
            {!group(["parser"]).length && <AddPick label="+ Parser" options={PARSERS.map((p) => ({ value: p, label: p }))} onPick={(p) => setStages((ss) => [...ss, { kind: "parser", name: p, value: p === "regexp" ? "(?P<name>\\w+)" : p === "pattern" ? "<_> <field> <_>" : undefined }])} />}
          </Row>
          <Row k="Field filters">
            {group(["label"]).map((s, i) => (
              <span key={i} className="qe-op">
                <Dropdown options={fieldOpts} value={s.name} onChange={(v) => updStage(s, { name: v })} allowCustom placeholder="field" />
                <Dropdown options={FIELD_OPS.map((o) => ({ value: o, label: o }))} value={s.op} onChange={(v) => updStage(s, { op: v })} />
                <input value={s.value ?? ""} onChange={(e) => updStage(s, { value: e.target.value })} placeholder="value" />
                <button className="fb-x" aria-label="Remove" onClick={() => rmStage(s)}>×</button>
              </span>
            ))}
            <AddPick label="+ Field filter" options={fieldOpts} onPick={(f) => setStages((ss) => [...ss, ...(ss.some((x) => x.kind === "parser") ? [] : [{ kind: "parser", name: "json" }]), { kind: "label", name: f, op: "=", value: "" }])} />
          </Row>
          <Row k="Format">
            {group(FORMAT).map((s, i) => (
              <span key={i} className="qe-op">
                <span className="small">{s.kind}</span>
                {s.kind === "line_format" && <input className="mono wide" value={s.value ?? ""} onChange={(e) => updStage(s, { value: e.target.value })} />}
                {(s.kind === "drop" || s.kind === "keep") && <Dropdown multiple allowCustom options={fieldOpts} value={s.names ?? []} onChange={(v: string[]) => updStage(s, { names: v })} />}
                {s.kind === "label_format" && <input className="mono" value={(s.names ?? []).join(", ")} placeholder="new=old" onChange={(e) => updStage(s, { names: e.target.value.split(",").map((x) => x.trim()).filter((x) => x.includes("=")) })} />}
                <button className="fb-x" aria-label="Remove" onClick={() => rmStage(s)}>×</button>
              </span>
            ))}
            <AddPick label="+ Format" options={FORMAT.map((f) => ({ value: f, label: f }))} onPick={(f) => setStages((ss) => [...ss, { kind: f, value: f === "line_format" ? "{{.msg}}" : undefined, names: f === "label_format" ? [] : f === "drop" || f === "keep" ? [] : undefined }])} />
          </Row>
          {model.metric && (
            <>
              <Row k="Range function">
                <span className="qe-op">
                  <Dropdown options={RANGE_FNS.map((f) => ({ value: f.value, label: f.label, hint: f.value }))} value={model.metric.fn} onChange={(v) => set({ ...model, metric: { ...model.metric!, fn: v, unwrap: RANGE_FNS.find((f) => f.value === v)?.unwrap ? model.metric!.unwrap ?? fields[0] : undefined } })} />
                  {model.metric.fn === "quantile_over_time" && <input className="narrowin" value={model.metric.param ?? 0.95} onChange={(e) => set({ ...model, metric: { ...model.metric!, param: Number(e.target.value) } })} />}
                  {RANGE_FNS.find((f) => f.value === model.metric!.fn)?.unwrap && <Dropdown options={fieldOpts} allowCustom placeholder="field" value={model.metric.unwrap} onChange={(v) => set({ ...model, metric: { ...model.metric!, unwrap: v }, log: { ...model.log, stages: stages.some((x) => x.kind === "parser") ? stages : [{ kind: "parser", name: "json" }, ...stages] } })} />}
                  <span className="small muted">over</span>
                  <Dropdown allowCustom options={["$__auto", "1m", "5m", "15m", "1h", "1d"].map((r) => ({ value: r, label: r === "$__auto" ? "auto (step)" : r }))} value={model.metric.range} onChange={(v) => set({ ...model, metric: { ...model.metric!, range: v } })} />
                </span>
              </Row>
              <Row k="Aggregation">
                <span className="qe-op">
                  <Dropdown options={[{ value: "", label: "none" }, ...AGG_OPS.map((o) => ({ value: o, label: o }))]} value={model.metric.agg ?? ""} onChange={(v) => set({ ...model, metric: { ...model.metric!, agg: v || undefined } })} />
                  {(model.metric.agg === "topk" || model.metric.agg === "bottomk") && <input className="narrowin" value={model.metric.aggParam ?? 5} onChange={(e) => set({ ...model, metric: { ...model.metric!, aggParam: Number(e.target.value) } })} />}
                  {model.metric.agg && <><span className="small muted">by</span><Dropdown multiple allowCustom options={fieldOpts} value={model.metric.by} onChange={(v: string[]) => set({ ...model, metric: { ...model.metric!, by: v } })} placeholder="all" /></>}
                </span>
              </Row>
            </>
          )}
          <div className="qe-preview mono">{value || "—"}</div>
          {why && <ol className="qe-why small">{explain(model).map((l, i) => <li key={i}>{l}</li>)}</ol>}
        </div>
      )}
      {err && <div className="small late-t">{err}</div>}
    </div>
  );
}

function Row({ k, children }: { k: string; children: React.ReactNode }) {
  return <div className="qe-row"><span className="qe-k">{k}</span><div className="qe-ops">{children}</div></div>;
}

function AddPick({ label, options, onPick }: { label: string; options: { value: string; label: string }[]; onPick: (v: string) => void }) {
  const [open, setOpen] = useState(false);
  if (!open) return <button className="link small" onClick={() => setOpen(true)}>{label}</button>;
  return <span className="qe-op"><Dropdown options={options} value="" allowCustom onChange={(v) => { onPick(v); setOpen(false); }} placeholder="Choose" /><button className="fb-x" onClick={() => setOpen(false)}>×</button></span>;
}
