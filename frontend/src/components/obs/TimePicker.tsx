"use client";
// Time range picker: quick relative ranges, an absolute range typed as
// text ("2026-11-23 08:00" or "now-2d"), zoom out and shift.
import { useEffect, useRef, useState } from "react";
import DateInput from "@lowcode/ui/DateInput";
import { t } from "@/lib/i18n";
import { yearDays } from "@lowcode/tables/caselist";
import Icon from "@lowcode/ui/Icon";
import Dropdown from "@lowcode/ui/Dropdown";
import { rangeLabel, RELATIVE, resolveTime, TimeRange, yearOf } from "@/lib/logql";

const fmt = (d: Date) => d.toLocaleString("sv-SE").slice(0, 16);

const iso = (d: Date) => d.toLocaleDateString("sv-SE");
// whole days are enough for cases; minutes matter for system events only
const PLAIN = ["now-7d", "now-30d", "now-90d", "now/d", "now/w", "now/M", "now-1M/M", "now/y", "now/f", "now-1y/f"];

export default function TimePicker({ days, value, onChange, refresh, onRefresh, onRun }: {
  days?: boolean; value: TimeRange; onChange: (r: TimeRange) => void; refresh?: number; onRefresh?: (s: number) => void; onRun?: () => void;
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
    const y = yearOf(value); // a year is followed by a year, a leap year too
    if (y) { const d = yearDays(y.by, y.year + dir); return onChange({ from: new Date(d.from + "T00:00:00").toISOString(), to: new Date(d.to + "T23:59:59").toISOString() }); }
    const f = +resolveTime(value.from), e = +resolveTime(value.to), w = (e - f) / (days ? 1 : 2);
    onChange({ from: new Date(f + dir * w).toISOString(), to: new Date(e + dir * w).toISOString() });
  };
  const zoomOut = () => {
    const f = +resolveTime(value.from), e = +resolveTime(value.to), w = e - f;
    onChange({ from: new Date(f - w / 2).toISOString(), to: new Date(Math.min(Date.now(), e + w / 2)).toISOString() });
  };
  const valid = (s: string) => s.startsWith("now") ? /^now(?:[+-]\d+[smhdwMy])?(?:\/[smhdwMyf])?$/.test(s) : !isNaN(+new Date(s.replace(" ", "T")));
  return (
    <div className="tp" ref={ref}>
      <button className="tp-sh" aria-label={t("Earlier")} onClick={() => shift(-1)}>‹</button>
      <button className="tp-btn" onClick={() => setOpen(!open)} aria-expanded={open}>{rangeLabel(value)} <span className="dd-caret">▾</span></button>
      <button className="tp-sh" aria-label={t("Later")} onClick={() => shift(1)}>›</button>
      {!days && <button className="tp-sh" aria-label={t("Zoom out")} title={t("Zoom out")} onClick={zoomOut}>⊖</button>}
      {onRefresh && (
        <span className="tp-ref">
          {onRun && <button className="tp-sh" onClick={onRun} title={t("Refresh now")} aria-label={t("Refresh now")}><Icon name="again" size={18} /></button>}
          <Dropdown required options={[0, 5, 30, 60, 300, 900].map((s) => ({ value: String(s), label: s === 0 ? t("Auto refresh off") : `${t("Every")} ${s < 60 ? `${s} ${t("seconds")}` : `${s / 60} ${t("minutes")}`}` }))} value={String(refresh ?? 0)} onChange={(v) => onRefresh(Number(v))} />
        </span>
      )}
      {open && (
        <div className="tp-pop">
          <div className="tp-abs">
            <b>{t("From one date to another")}</b>
            {days ? <>
              <div className="tp-d"><span>{t("From date")}</span><DateInput label={t("From date")} value={iso(resolveTime(from))} onChange={(v) => v && setFrom(new Date(v + "T00:00:00").toISOString())} /></div>
              <div className="tp-d"><span>{t("To date")}</span><DateInput label={t("To date")} value={iso(resolveTime(to))} onChange={(v) => v && setTo(new Date(v + "T23:59:59").toISOString())} /></div>
            </> : <>
              <label>{t("From date")}<input value={from.startsWith("now") ? from : fmt(new Date(from))} onChange={(e) => setFrom(e.target.value)} className={valid(from) ? "" : "bad"} /></label>
              <label>{t("To date")}<input value={to.startsWith("now") ? to : fmt(new Date(to))} onChange={(e) => setTo(e.target.value)} className={valid(to) ? "" : "bad"} /></label>
              <span className="small muted">{t("Dates as 2026-11-23 08:00, or now-2d, now/d")}</span></>}
            <button className="btn" disabled={!valid(from) || !valid(to) || resolveTime(from) >= resolveTime(to)} onClick={() => {
              const n = (s: string) => (s.startsWith("now") ? s : new Date(s.replace(" ", "T")).toISOString());
              onChange({ from: n(from), to: n(to) }); setOpen(false);
            }}>{t("Use")}</button>
          </div>
          <div className="tp-rel">
            {!days && <input placeholder={t("Search ranges")} aria-label={t("Search ranges")} value={q} onChange={(e) => setQ(e.target.value)} />}
            {RELATIVE.filter((r) => (days ? PLAIN.includes(r.from) : !q || (r.label + t(r.label)).toLowerCase().includes(q.toLowerCase()))).map((r) => (
              <button key={r.label} className={value.from === r.from && value.to === (r.to ?? "now") ? "on" : ""} onClick={() => { onChange({ from: r.from, to: r.to ?? "now" }); setOpen(false); }}>{t(r.label)}</button>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
