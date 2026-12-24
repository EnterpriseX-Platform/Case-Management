"use client";
// Custom dropdown (no native <select>): searchable, keyboard friendly,
// single or multiple selection.
import { t } from "@lowcode/core/i18n";
import { useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from "react";

export type Option = { value: string; label: string; hint?: string };

type Props = {
  options: Option[];
  value: string | string[] | undefined;
  onChange: (v: any) => void;
  multiple?: boolean;
  placeholder?: string;
  disabled?: boolean;
  /** One of them is always chosen: there is no row for none. */
  required?: boolean;
  /** Stands before what is chosen, not before the choices. */
  prefix?: string;
  allowCustom?: boolean;
  /** Shows values that are not in options (custom entries) in words. */
  fmt?: (v: string) => string;
  /** Somebody else searches: options are those that fit what was typed. */
  server?: { search: (q: string) => void; open?: (o: boolean) => void; busy?: boolean; note?: string };
  /** id and aria-* of the control, from the field around it. */
  a?: Record<string, any>;
};

// a button cannot be required or invalid for screen readers: those stay with the error text
// the name of a dropdown is its label and what is chosen now
const ddAria = (a?: Record<string, any>) => {
  const { "aria-required": _r, "aria-invalid": _i, ...x } = a ?? {};
  if (x.id && x["aria-labelledby"]) x["aria-labelledby"] += ` ${x.id}`;
  return x;
};

export default function Dropdown({ options, value, onChange, multiple, placeholder = "Select", disabled, required, prefix, allowCustom, fmt, a, server }: Props) {
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState("");
  const told = useRef(server);
  told.current = server;
  useEffect(() => { told.current?.search(q); }, [q]);
  useEffect(() => { told.current?.open?.(open); if (!open) setQ(""); }, [open]);
  const [hi, setHi] = useState(0);
  const ref = useRef<HTMLDivElement>(null);
  const lid = useId();
  const sel = useMemo(() => (Array.isArray(value) ? value : value ? [value] : []), [value]);

  useEffect(() => {
    const h = (e: MouseEvent) => ref.current && !ref.current.contains(e.target as Node) && setOpen(false);
    document.addEventListener("mousedown", h);
    return () => document.removeEventListener("mousedown", h);
  }, []);

  // The list lies on top of everything, so a table that scrolls does not cut
  // it off; it opens upwards when there is more room there.
  const pop = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const el = pop.current;
    if (!open || !el) return;
    const place = () => {
      // measured on the screen, set in the page's own (perhaps enlarged) pixels
      const z = parseFloat(document.documentElement.style.getPropertyValue("zoom")) || 1, r = ref.current!.getBoundingClientRect();
      const b = { top: r.top / z, bottom: r.bottom / z, left: r.left / z, width: r.width / z }, H = window.innerHeight / z, W = window.innerWidth / z;
      const below = H - b.bottom, up = below < 300 && b.top > below;
      const w = Math.min(Math.max(b.width, 280), W - 16);
      el.style.width = `${w}px`;
      // a list wider than its button ends where the button does, where it would stand out at the right
      const left = b.left + w > W - 16 ? b.left + b.width - w : b.left;
      el.style.left = `${Math.max(8, Math.min(left, W - w - 8))}px`;
      el.style.top = up ? "auto" : `${b.bottom}px`;
      el.style.bottom = up ? `${H - b.top}px` : "auto";
      el.style.setProperty("--dd-max", `${Math.max(120, Math.min(264, (up ? b.top : below) - 56))}px`);
      if (b.bottom < 0 || b.top > H) setOpen(false);
    };
    el.showPopover?.();
    place();
    el.querySelector<HTMLInputElement>(".dd-search")?.focus({ preventScroll: true });
    const moved = (e: Event) => { if (!el.contains(e.target as Node)) place(); };
    window.addEventListener("scroll", moved, true);
    window.addEventListener("resize", place);
    return () => { window.removeEventListener("scroll", moved, true); window.removeEventListener("resize", place); };
  }, [open]);

  // the arrow keys may lead to one outside the visible part
  useEffect(() => { if (open) document.getElementById(`${lid}-${hi}`)?.scrollIntoView({ block: "nearest" }); }, [hi, open, lid]);

  const list = options.filter((o) => !!server || !q || (o.label + " " + o.value).toLowerCase().includes(q.toLowerCase()));
  const label = (v: string) => options.find((o) => o.value === v)?.label ?? (fmt ? fmt(v) : v);

  // what was typed can be taken as it is, unless it is one of the choices
  const own = allowCustom && q.trim() && !server?.busy && !options.some((o) => o.label.toLowerCase() === q.trim().toLowerCase()) ? q.trim() : "";
  // a few choices are seen at a glance: the box for searching shows when somebody types
  const few = options.length <= 7 && !allowCustom && !server;
  // the mouse leaves the cursor in the box; choosing is a click, which screen readers send too
  const stay = (e: React.MouseEvent) => e.preventDefault();
  const pick = (v: string) => {
    if (multiple) onChange(sel.includes(v) ? sel.filter((x) => x !== v) : [...sel, v]);
    else {
      onChange(v);
      setOpen(false);
    }
    setQ("");
  };

  return (
    <div className={"dd" + (disabled ? " dd-disabled" : "")} ref={ref}>
      <button {...ddAria(a)} type="button" className="dd-btn" disabled={disabled} onClick={() => { if (!open) setHi(Math.max(0, options.findIndex((o) => o.value === sel[0]))); setOpen(!open); }}
        aria-haspopup="listbox" aria-expanded={open}>
        <span className={sel.length ? "" : "muted"}>
          {sel.length ? (prefix ? `${prefix}: ` : "") + sel.map(label).join(", ") : t(placeholder)}
        </span>
        <span className="dd-caret">▾</span>
      </button>
      {open && (
        <div className={"dd-pop" + (few && !q ? " dd-few" : "")} popover="manual" ref={pop}>
          <input className="dd-search" placeholder={t("Search")} aria-label={t("Search")} value={q} role="combobox" aria-expanded aria-autocomplete="list" aria-controls={lid} aria-activedescendant={list[hi] ? `${lid}-${hi}` : undefined}
            onChange={(e) => { setQ(e.target.value); setHi(0); }}
            onKeyDown={(e) => {
              if (e.key === "ArrowDown") setHi(Math.min(hi + 1, list.length - 1));
              else if (e.key === "ArrowUp") setHi(Math.max(hi - 1, 0));
              else if (e.key === "Enter") {
                e.preventDefault();
                if (list[hi]) pick(list[hi].value);
                else if (own) pick(own);
              } else if (e.key === "Escape") { e.stopPropagation(); setOpen(false); }
            }} />
          <div className="dd-list" id={lid} role="listbox" aria-multiselectable={multiple || undefined}>
            {!multiple && !required && sel.length > 0 && !options.some((o) => o.value === "") && (
              <div className="dd-opt muted" role="option" aria-selected={false} onMouseDown={stay} onClick={() => { onChange(""); setOpen(false); }}>{t("— None —")}</div>
            )}
            {list.map((o, i) => (
              <div key={o.value} id={`${lid}-${i}`} role="option" aria-selected={sel.includes(o.value)} className={"dd-opt" + (i === hi ? " hi" : "") + (sel.includes(o.value) ? " on" : "")}
                onMouseEnter={() => setHi(i)} onMouseDown={stay} onClick={() => pick(o.value)}>
                {multiple && <span className="dd-check">{sel.includes(o.value) ? "✓" : ""}</span>}
                <span className="dd-lbl">{o.label}</span>
                {o.hint && <span className="muted dd-hint">{o.hint}</span>}
              </div>
            ))}
            {own && (
              <div className="dd-opt" role="option" aria-selected={false} onMouseDown={stay} onClick={() => pick(own)}>{t("Use")} “{own}”</div>
            )}
            {!list.length && !own && <div className="dd-empty muted">{t(server?.busy ? "Searching…" : "No results")}</div>}
            {server?.note && <div className="dd-empty muted small">{server.note}</div>}
          </div>
        </div>
      )}
    </div>
  );
}
