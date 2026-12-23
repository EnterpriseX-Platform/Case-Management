"use client";
// Log lines: time, level colour, line; expand a line for its labels and
// fields with filter-for / filter-out / show-as-column actions, derived
// links and surrounding lines.
import { locale, t } from "@/lib/i18n";
import { Fragment, useMemo, useState } from "react";
import { tp } from "@/lib/tenant";
import { api } from "@/lib/api";
import { jsonLine, LEVEL_COLORS, Row } from "@/lib/logql";

export type LogOpts = { time?: boolean; uniqueLabels?: boolean; wrap?: boolean; prettify?: boolean; dedup?: "none" | "exact" | "numbers" | "signature"; order?: "desc" | "asc"; columns?: string[]; highlight?: string };
/** What can be switched on and off about the lines, in words. */
export const LINE_OPTS = { time: "Time", uniqueLabels: "Only labels that differ", wrap: "Wrap long lines", prettify: "Lay out JSON", controls: "Let readers change this" };
const DEDUP = [["none", "Off"], ["exact", "Same text"], ["numbers", "Same but for numbers"], ["signature", "Same shape"]] as const;
export type Derived = { name: string; regex: string; url: string };

const levelOf = (r: Row) => r.labels.level ?? r.fields?.level ?? (jsonLine(r.line)?.level as string | undefined) ?? "";
const show = (r: Row, prettify?: boolean) => {
  const j = jsonLine(r.line);
  if (!j) return r.line;
  if (prettify) return JSON.stringify(j, null, 2);
  if (typeof j.msg !== "string") return r.line;
  return (typeof j.case === "string" && j.case ? j.case + "  " : "") + j.msg;
};

function dedupKey(r: Row, mode: LogOpts["dedup"]) {
  if (mode === "exact") return r.line;
  if (mode === "numbers") return r.line.replace(/\d+/g, "0");
  if (mode === "signature") return r.line.replace(/[a-zA-Z0-9]/g, "");
  return null;
}

export default function LogsView({ rows, opts, setOpts, derived = [], onFilter, compact }: {
  rows: Row[]; opts: LogOpts; setOpts?: (o: LogOpts) => void; derived?: Derived[];
  onFilter?: (key: string, value: string, op: "=" | "!=", isLabel: boolean) => void; compact?: boolean;
}) {
  const [open, setOpen] = useState<number | null>(null);
  const [ctx, setCtx] = useState<{ i: number; rows: Row[] } | null>(null);
  const list = useMemo(() => {
    let out = rows.map((r) => ({ r, n: 1 }));
    if (opts.dedup && opts.dedup !== "none") {
      const res: { r: Row; n: number }[] = [];
      for (const x of out) { const k = dedupKey(x.r, opts.dedup); const last = res[res.length - 1]; if (last && dedupKey(last.r, opts.dedup) === k) last.n++; else res.push({ ...x }); }
      out = res;
    }
    if (opts.order === "asc") out = out.slice().reverse();
    return out;
  }, [rows, opts.dedup, opts.order]);
  const common = useMemo(() => {
    if (!opts.uniqueLabels || !rows.length) return new Set<string>();
    const ks = Object.keys(rows[0].labels).filter((k) => rows.every((r) => r.labels[k] === rows[0].labels[k]));
    return new Set(ks);
  }, [rows, opts.uniqueLabels]);
  const hl = (text: string) => {
    if (!opts.highlight) return text;
    const parts = text.split(opts.highlight);
    return parts.map((p, i) => <Fragment key={i}>{p}{i < parts.length - 1 && <mark>{opts.highlight}</mark>}</Fragment>);
  };
  const loadCtx = (i: number, r: Row) => {
    const j = jsonLine(r.line);
    const key = j?.case_id ? "case_id" : j?.case ? "case" : Object.keys(r.labels)[0];
    const value = String(j?.[key] ?? r.labels[key] ?? "");
    api.get<Row[]>(`/api/logs/context?at=${encodeURIComponent(r.at)}&key=${key}&value=${encodeURIComponent(value)}&n=10`).then((x) => setCtx({ i, rows: x ?? [] })).catch(() => setCtx({ i, rows: [] }));
  };
  return (
    <div className={"ob-logs" + (opts.wrap === false ? " nowrap" : "") + (compact ? " compact" : "")}>
      {setOpts && (
        <div className="ob-lopts">
          {(["time", "uniqueLabels", "wrap", "prettify"] as const).map((k) => (
            <button key={k} className={"ob-ck" + ((k === "time" || k === "wrap" ? opts[k] !== false : opts[k]) ? " on" : "")}
              onClick={() => setOpts({ ...opts, [k]: !(k === "time" || k === "wrap" ? opts[k] !== false : opts[k]) })}>
              {t(LINE_OPTS[k])}
            </button>
          ))}
          <span className="ob-seg">{t("Join repeated lines")} {DEDUP.map(([d, l]) => <button key={d} className={(opts.dedup ?? "none") === d ? "on" : ""} onClick={() => setOpts({ ...opts, dedup: d })}>{t(l)}</button>)}</span>
          <span className="ob-seg">{(["desc", "asc"] as const).map((d) => <button key={d} className={(opts.order ?? "desc") === d ? "on" : ""} onClick={() => setOpts({ ...opts, order: d })}>{d === "desc" ? t("Newest first") : t("Oldest first")}</button>)}</span>
          <input className="ob-hl" placeholder={t("Highlight text")} aria-label={t("Highlight text")} value={opts.highlight ?? ""} onChange={(e) => setOpts({ ...opts, highlight: e.target.value || undefined })} />
          {(opts.columns ?? []).map((c) => <span key={c} className="wq-chip">{c}<button aria-label={`${t("Hide column")} ${c}`} onClick={() => setOpts({ ...opts, columns: (opts.columns ?? []).filter((x) => x !== c) })}>×</button></span>)}
        </div>
      )}
      <div className="ob-lines">
        {!list.length && <div className="small muted ob-pad">{t("No lines match in this time range.")}</div>}
        {list.map(({ r, n }, i) => {
          const lv = levelOf(r);
          const all = { ...r.labels, ...(r.fields ?? {}) };
          const j = jsonLine(r.line);
          return (
            <div key={i} className={"ob-lr" + (open === i ? " open" : "")}>
              <div className="ob-lh" onClick={() => { setOpen(open === i ? null : i); setCtx(null); }}>
                <span className="ob-lv" style={{ background: LEVEL_COLORS[lv] ?? "var(--status-none)" }} />
                {opts.time !== false && <span className="ob-t">{new Date(r.at).toLocaleString("sv-SE").replace("T", " ")}.{String(new Date(r.at).getMilliseconds()).padStart(3, "0")}</span>}
                {opts.uniqueLabels && <span className="ob-ul">{Object.entries(r.labels).filter(([k]) => !common.has(k)).map(([k, v]) => <span key={k}>{k}={v}</span>)}</span>}
                {(opts.columns ?? []).map((c) => <span key={c} className="ob-col">{all[c] ?? String(j?.[c] ?? "")}</span>)}
                <span className="ob-msg">{n > 1 && <b className="ob-dup">{n}×</b>}{hl(show(r, opts.prettify))}</span>
              </div>
              {open === i && (
                <div className="ob-det">
                  <table><tbody>
                    <tr><td colSpan={3} className="ob-grp">{t("Labels")}</td></tr>
                    {Object.entries(r.labels).map(([k, v]) => <FieldRow key={k} k={k} v={v} label onFilter={onFilter} opts={opts} setOpts={setOpts} />)}
                    {(r.fields || j) && <tr><td colSpan={3} className="ob-grp">{t("Fields")}</td></tr>}
                    {Object.entries(r.fields ?? Object.fromEntries(Object.entries(j ?? {}).filter(([k]) => !(k in r.labels)).map(([k, v]) => [k, typeof v === "object" ? JSON.stringify(v) : String(v)]))).map(([k, v]) => <FieldRow key={k} k={k} v={v} onFilter={onFilter} opts={opts} setOpts={setOpts} />)}
                    {derived.map((d) => { let m: RegExpMatchArray | null = null; try { m = r.line.match(new RegExp(d.regex)); } catch { /* bad pattern */ }
                      if (!m) return null; const v = m[1] ?? m[0];
                      return <tr key={d.name}><td className="ob-acts" /><td className="ob-k">{d.name}</td><td><a href={d.url.replace(/\$\{__value\.raw\}/g, encodeURIComponent(v))} target={/^https?:/.test(d.url) ? "_blank" : undefined} rel="noreferrer">{v} ↗</a></td></tr>; })}
                  </tbody></table>
                  <div className="ob-dact">
                    <button className="link" onClick={() => loadCtx(i, r)}>{t("Lines before and after")}</button>
                    <button className="link" onClick={() => navigator.clipboard?.writeText(r.line)}>{t("Copy line")}</button>
                    {j?.case_id ? <a className="link" href={tp(`/cases/${j.case_id}`)}>{t("Open case")}</a> : null}
                  </div>
                  {ctx?.i === i && (
                    <div className="ob-ctx">
                      {!ctx.rows.length && <span className="small muted">{t("No other lines for this item.")}</span>}
                      {ctx.rows.map((c, k) => <div key={k} className={c.at === r.at && c.line === r.line ? "cur" : ""}><span className="ob-t">{new Date(c.at).toLocaleTimeString(locale())}</span> {show(c)}</div>)}
                    </div>
                  )}
                </div>
              )}
            </div>
          );
        })}
      </div>
    </div>
  );
}

function FieldRow({ k, v, label, onFilter, opts, setOpts }: { k: string; v: string; label?: boolean; onFilter?: (k: string, v: string, op: "=" | "!=", isLabel: boolean) => void; opts: LogOpts; setOpts?: (o: LogOpts) => void }) {
  const col = (opts.columns ?? []).includes(k);
  return (
    <tr>
      <td className="ob-acts">
        {onFilter && <><button title={t("Only this value")} aria-label={t("Only this value")} onClick={() => onFilter(k, v, "=", !!label)}>⊕</button><button title={t("Without this value")} aria-label={t("Without this value")} onClick={() => onFilter(k, v, "!=", !!label)}>⊖</button></>}
        {setOpts && <button title={col ? t("Hide column") : t("Show as column")} aria-label={col ? t("Hide column") : t("Show as column")} className={col ? "on" : ""} onClick={() => setOpts({ ...opts, columns: col ? (opts.columns ?? []).filter((x) => x !== k) : [...(opts.columns ?? []), k] })}>▤</button>}
      </td>
      <td className="ob-k">{k}</td><td className="ob-v">{v}</td>
    </tr>
  );
}
