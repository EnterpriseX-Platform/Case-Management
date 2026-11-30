"use client";
// Time range picker: quick relative ranges, an absolute range typed as
// text ("2026-11-23 08:00" or "now-2d"), zoom out and shift.
import { useEffect, useRef, useState } from "react";
import Dropdown from "@/components/Dropdown";
import { rangeLabel, RELATIVE, resolveTime, TimeRange } from "@/lib/logql";

const fmt = (d: Date) => d.toLocaleString("sv-SE").slice(0, 16);

export default function TimePicker({ value, onChange, refresh, onRefresh, onRun }: {
  value: TimeRange; onChange: (r: TimeRange) => void; refresh?: number; onRefresh?: (s: number) => void; onRun?: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [from, setFrom] = useState(value.from);
  const [to, setTo] = useState(value.to);
  const [q, setQ] = useState("");
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => { setFrom(value.from); setTo(value.to); }, [value.from, value.to]);
  useEffect(() => {
    const h = (e: MouseEvent) => ref.current && !ref.current.contains(e.target as Node) && setOpen(false);
    document.addEventListener("mousedown", h);
    return () => document.removeEventListener("mousedown", h);
  }, []);
  const shift = (dir: number) => {
    const f = +resolveTime(value.from), t = +resolveTime(value.to), w = t - f;
    onChange({ from: new Date(f + dir * w / 2).toISOString(), to: new Date(t + dir * w / 2).toISOString() });
  };
  const zoomOut = () => {
    const f = +resolveTime(value.from), t = +resolveTime(value.to), w = t - f;
    onChange({ from: new Date(f - w / 2).toISOString(), to: new Date(Math.min(Date.now(), t + w / 2)).toISOString() });
  };
  const valid = (s: string) => s.startsWith("now") ? /^now(?:[+-]\d+[smhdwMy])?(?:\/[smhdwMy])?$/.test(s) : !isNaN(+new Date(s.replace(" ", "T")));
  return (
    <div className="tp" ref={ref}>
      <button className="tp-sh" aria-label="Earlier" onClick={() => shift(-1)}>‹</button>
      <button className="tp-btn" onClick={() => setOpen(!open)} aria-expanded={open}>{rangeLabel(value)} <span className="dd-caret">▾</span></button>
      <button className="tp-sh" aria-label="Later" onClick={() => shift(1)}>›</button>
      <button className="tp-sh" aria-label="Zoom out" title="Zoom out" onClick={zoomOut}>⊖</button>
      {onRefresh && (
        <span className="tp-ref">
          {onRun && <button className="tp-sh" onClick={onRun} title="Refresh now">↻</button>}
          <Dropdown options={[0, 5, 30, 60, 300, 900].map((s) => ({ value: String(s), label: s === 0 ? "Auto refresh off" : `Every ${s < 60 ? s + "s" : s / 60 + "m"}` }))} value={String(refresh ?? 0)} onChange={(v) => onRefresh(Number(v))} />
        </span>
      )}
      {open && (
        <div className="tp-pop">
          <div className="tp-abs">
            <b>Absolute range</b>
            <label>From<input value={from.startsWith("now") ? from : fmt(new Date(from))} onChange={(e) => setFrom(e.target.value)} className={valid(from) ? "" : "bad"} /></label>
            <label>To<input value={to.startsWith("now") ? to : fmt(new Date(to))} onChange={(e) => setTo(e.target.value)} className={valid(to) ? "" : "bad"} /></label>
            <span className="small muted">Dates as 2026-11-23 08:00, or now-2d, now/d</span>
            <button className="btn" disabled={!valid(from) || !valid(to)} onClick={() => {
              const n = (s: string) => (s.startsWith("now") ? s : new Date(s.replace(" ", "T")).toISOString());
              onChange({ from: n(from), to: n(to) }); setOpen(false);
            }}>Apply</button>
          </div>
          <div className="tp-rel">
            <input placeholder="Search ranges" value={q} onChange={(e) => setQ(e.target.value)} />
            {RELATIVE.filter((r) => !q || r.label.toLowerCase().includes(q.toLowerCase())).map((r) => (
              <button key={r.label} className={value.from === r.from && value.to === (r.to ?? "now") ? "on" : ""} onClick={() => { onChange({ from: r.from, to: r.to ?? "now" }); setOpen(false); }}>{r.label}</button>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
