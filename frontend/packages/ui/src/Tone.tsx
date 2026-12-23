"use client";
// Coloured names: always with the word, a colour alone tells nobody anything.
import { ReactNode, useRef, useState } from "react";
import { fieldValue } from "@lowcode/core/format";
import { t } from "@lowcode/core/i18n";
import { tone, toned, TONES } from "@lowcode/core/tones";

export const Tone = ({ color, children }: { color?: string; children: ReactNode }) => (tone(color) ? <span className={tone(color) + " fl-pill"}>{children}</span> : <>{children}</>);

/** A value as people read it, a choice in its colour. */
export function shown(v: unknown, f?: Parameters<typeof fieldValue>[1]): ReactNode {
  const xs = toned(v, f);
  return xs ? <span className="fl-pills">{xs.map((x, i) => <Tone key={i} color={x.color}>{x.label}</Tone>)}</span> : fieldValue(v, f);
}

/** Picks one of the eight colours, or none. */
export function TonePick({ value, onChange, label, disabled }: { value?: string; onChange: (c?: string) => void; label: string; disabled?: boolean }) {
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLSpanElement>(null), btn = useRef<HTMLButtonElement>(null);
  const name = TONES.find((x) => x.value === value)?.label ?? "No colour";
  const pick = (c?: string) => { onChange(c); setOpen(false); btn.current?.focus(); };
  return (
    <span ref={box} className="fl-tp" onBlur={(x) => { if (!box.current?.contains(x.relatedTarget as Node)) setOpen(false); }} onKeyDown={(x) => { if (x.key === "Escape" && open) { x.stopPropagation(); setOpen(false); btn.current?.focus(); } }}>
      <button ref={btn} type="button" className={"fl-sw " + tone(value)} disabled={disabled} aria-expanded={open} aria-label={`${t("Colour of")} ${label}: ${t(name)}`} title={`${t("Colour")}: ${t(name)}`} onClick={() => setOpen(!open)} />
      {open && <span className="fl-tp-l" role="group" aria-label={t("Colour")}>
        {[{ value: "", label: "No colour" }, ...TONES].map((x) => <button key={x.value} type="button" className={"fl-sw " + tone(x.value) + ((value ?? "") === x.value ? " on" : "")} aria-pressed={(value ?? "") === x.value} aria-label={t(x.label)} title={t(x.label)} onClick={() => pick(x.value || undefined)} />)}
      </span>}
    </span>
  );
}
