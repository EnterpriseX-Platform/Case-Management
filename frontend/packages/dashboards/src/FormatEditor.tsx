"use client";
// How a figure is written, set beside the figure with an example of the result.
import { useState } from "react";
import { t } from "@lowcode/core/i18n";
import Dropdown from "@lowcode/ui/Dropdown";
import type { NumberFormat } from "./model";
import { LIMIT_COLORS, limitCss, SCALES, tidy, write } from "./figures";

const read = (s: string) => { const n = Number(s.replace(/[,\s]/g, "")); return s.trim() && !isNaN(n) ? n : undefined; };
function Num({ value, label, onChange }: { value: number; label: string; onChange: (n: number) => void }) {
  return <input key={value} inputMode="decimal" defaultValue={value} aria-label={label} onBlur={(x) => { const n = read(x.target.value); if (n === undefined) x.target.value = String(value); else if (n !== value) onChange(n); }} />;
}

export default function FormatEditor({ f, percent, money, onChange }: { f?: NumberFormat; percent?: boolean; /** the figure is an amount */ money?: boolean; onChange: (f?: NumberFormat) => void }) {
  const [open, setOpen] = useState(false);
  const x = f ?? {}, set = (p: Partial<NumberFormat>) => onChange(tidy({ ...x, ...p })), limits = x.limits ?? [], words = x.words ?? [];
  const example = write(percent ? 48.256 : 12345678.9, { ...x, limits: undefined, words: undefined, money }, percent);
  if (!open) return <button type="button" className="link small" onClick={() => setOpen(true)}>{t("How the figure is written")}{f && `, ${example.text}${example.unit ? ` ${example.unit}` : ""}`}</button>;
  return <div className="db-fmt">
    <div className="db-fmth"><b className="small">{t("How the figure is written")}</b><button type="button" className="link small" onClick={() => setOpen(false)}>{t("Close")}</button></div>
    {!percent && <div className="db-fmt2"><label><span>{t("Shown in")}</span><Dropdown options={SCALES.map((s) => ({ ...s, label: t(s.label) }))} value={x.scale ?? ""} placeholder={t("As it is")} onChange={(v) => set({ scale: v })} /></label>
      <label><span>{t("Unit of the figure")}</span><input value={x.unit ?? ""} maxLength={40} placeholder={t("e.g. baht")} onChange={(e) => set({ unit: e.target.value })} /></label>
      {x.unit && <label><span>{t("Unit of the figure")} ({t("English")})</span><input value={x.unitEn ?? ""} maxLength={40} onChange={(e) => set({ unitEn: e.target.value })} /></label>}</div>}
    <div className="fb-prop"><span>{t("Decimals")}</span><div className="fb-seg">{[undefined, 0, 1, 2, 3, 4].map((n) => <button type="button" key={String(n)} className={x.decimals === n ? "on" : ""} aria-pressed={x.decimals === n} onClick={() => set({ decimals: n })}>{n ?? t("Auto")}</button>)}</div></div>
    <p className="small muted">{t("Example")}: {example.text}{example.unit ? ` ${example.unit}` : ""}</p>
    <div className="fb-prop"><span>{t("Colour from a value on")}</span>
      {limits.map((l, i) => { const put = (p: Partial<typeof l>) => set({ limits: limits.map((y, j) => (j === i ? { ...y, ...p } : y)) }); return (
        <div key={i} className="db-fmtr"><span aria-hidden>≥</span><Num value={l.from} label={t("From the value")} onChange={(from) => put({ from })} />
          <Dropdown options={LIMIT_COLORS.map((c) => ({ value: c.value, label: t(c.label) }))} value={l.color} onChange={(color) => put({ color })} /><i className="db-dot" style={{ background: limitCss(l.color) }} />
          <button type="button" className="fb-x" aria-label={`${t("Remove")}: ≥ ${l.from}`} onClick={() => set({ limits: limits.filter((_, j) => j !== i) })}>×</button></div>); })}
      <button type="button" className="link small" onClick={() => set({ limits: [...limits, ...(limits.length ? [{ from: limits[limits.length - 1].from + (percent ? 25 : 100), color: limits.length === 1 ? "amber" : "green" }] : [{ from: 0, color: "red" }])] })}>+ {t("Colour limit")}</button></div>
    <div className="fb-prop"><span>{t("A word in place of a value")}</span>
      {words.map((l, i) => { const put = (p: Partial<typeof l>) => set({ words: words.map((y, j) => (j === i ? { ...y, ...p } : y)) }); return (
        <div key={i} className="db-fmtr"><span aria-hidden>=</span><Num value={l.value} label={t("Value")} onChange={(value) => put({ value })} /><input value={l.text} aria-label={t("Word")} placeholder={t("e.g. none")} onChange={(e) => put({ text: e.target.value })} />
          <button type="button" className="fb-x" aria-label={`${t("Remove")}: ${l.text || l.value}`} onClick={() => set({ words: words.filter((_, j) => j !== i) })}>×</button></div>); })}
      <button type="button" className="link small" onClick={() => set({ words: [...words, { value: 0, text: "" }] })}>+ {t("Word for a value")}</button></div>
  </div>;
}
