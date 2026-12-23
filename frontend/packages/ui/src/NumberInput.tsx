"use client";
// A box for a number: thousands separators while typing, no more decimals
// than the field has, and its unit behind it.
import { useLayoutEffect, useRef, useState } from "react";
import { boxText, typed } from "@lowcode/core/numbers";

export default function NumberInput({ value, onChange, decimals, unit, disabled, right, amount, a }: {
  value: unknown; onChange: (v: number | string | undefined) => void; decimals?: number; unit?: string; disabled?: boolean; right?: boolean; /** satang stand with both digits once nobody types */ amount?: boolean; a?: Record<string, unknown>;
}) {
  const [text, setText] = useState<string>(); // while somebody types here
  const ref = useRef<HTMLInputElement>(null);
  const caret = useRef<number>(undefined);
  const now = text !== undefined && typed(text, decimals).value === value ? text : boxText(value, text !== undefined ? undefined : decimals ?? (amount && typeof value === "number" && Number.isInteger(Math.round(value * 1e6) / 1e4) && !Number.isInteger(value) ? 2 : undefined));
  useLayoutEffect(() => { if (caret.current !== undefined) { ref.current?.setSelectionRange(caret.current, caret.current); caret.current = undefined; } });
  const box = <input {...a} ref={ref} inputMode="decimal" autoComplete="off" disabled={disabled} className={right ? "num" : ""} value={now}
    onBlur={() => setText(undefined)} onChange={(e) => {
      const raw = e.target.value, x = typed(raw, decimals);
      // the same digits stay before the caret, whatever separators came or went
      let left = raw.slice(0, e.target.selectionStart ?? raw.length).replace(/[,\s]/g, "").length, at = 0;
      while (left > 0 && at < x.text.length) { if (x.text[at] !== ",") left--; at++; }
      caret.current = at;
      setText(x.text); onChange(x.value);
    }} />;
  return unit ? <span className="num-u">{box}<span aria-hidden>{unit}</span></span> : box;
}
