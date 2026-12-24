"use client";
// The menu of an app with its numbers, what a person keeps at hand, the
// search of the header that finds menu entries too, and the year of the app.
import { Fragment, useEffect, useId, useRef, useState } from "react";
import Link from "@/components/TLink";
import Dropdown from "@lowcode/ui/Dropdown";
import { mayLeave } from "@lowcode/core/leave";
import Icon, { USUAL } from "@lowcode/ui/Icon";
import Modal from "@lowcode/ui/Modal";
import { api, WORK_CHANGED } from "@/lib/api";
import { menuHref, tx, type AppView } from "@/lib/app";
import { fiscal, t } from "@/lib/i18n";
import { usePagePath, usePathname, useRouter, useSearchParams } from "@/lib/nav";
import { chooseYear, usePeriod } from "@/lib/period";
import { litEntry } from "@/lib/menulit";
import { pin, pinned, usePlaces, type Place } from "@/lib/places";

/** An entry one can go to: of the app's menu, or of the workspace outside apps. */
export type Entry = { key: string; label: string; href: string; group?: string; /** its own frame: loaded anew */ out?: boolean };
export const appEntries = (app: AppView | null): Entry[] => (app?.menu ?? []).map((m) => ({ key: m.key, label: tx(m.label), href: menuHref(m), group: tx(m.group) }));

function useMenuCounts(app: AppView, year: number) {
  const [n, setN] = useState<Record<string, number>>({}), path = usePagePath();
  const any = app.menu.some((m) => m.kind === "work" ? m.count !== "none" : m.count && m.count !== "none");
  useEffect(() => {
    if (!any) return setN({});
    let on = true;
    const f = () => api.get<Record<string, number>>(`/api/app/counts?year=${year}`).then((x) => { if (on) setN(x ?? {}); }).catch(() => {});
    f();
    window.addEventListener(WORK_CHANGED, f);
    return () => { on = false; window.removeEventListener(WORK_CHANGED, f); };
  }, [app.key, any, year, path]);
  return n;
}

const CAME = "cm.lit"; // the entry one was at last, in this window: a case opened from a list belongs to that list
export function AppMenuNav({ app }: { app: AppView }) {
  const path = usePathname(), q = useSearchParams();
  const n = useMenuCounts(app, usePeriod()?.year ?? 0);
  let from: string | undefined;
  try { from = sessionStorage.getItem(`${CAME}:${app.key}`) ?? undefined; } catch { /* storage blocked */ }
  const lit = litEntry(app.menu, (m) => menuHref(m as AppView["menu"][number]), { path, list: q.get("list"), type: q.get("type"), from });
  useEffect(() => { if (lit) try { sessionStorage.setItem(`${CAME}:${app.key}`, lit); } catch { /* storage blocked */ } }, [lit, app.key]);
  return <>{app.menu.map((m, i, all) => {
    const href = menuHref(m), g = tx(m.group), out = m.kind === "link" && /^[a-z]+:/i.test(href), on = m.key === lit;
    const what = tx(app.counted?.[m.key]) || (m.kind === "work" ? t("Waits for you") : t("cases"));
    const number = n[m.key] ? <span className="side-n" title={`${what}: ${n[m.key].toLocaleString()}`}>{n[m.key].toLocaleString()}<span className="sr"> {what}</span></span> : null;
    return <Fragment key={m.key}>
      {g && g !== tx(all[i - 1]?.group) && <div className="side-g">{g}</div>}
      {out ? <a className="side-a" href={href} target="_blank" rel="noopener noreferrer"><i className="side-i"><Icon name={m.icon || USUAL.link} /></i><span>{tx(m.label)}</span><span className="sr">{t("opens in a new tab")}</span>{number}</a>
        : <Link href={href} className={"side-a" + (on ? " on" : "")} aria-current={on ? "page" : undefined}><i className="side-i"><Icon name={m.icon || USUAL[m.kind]} /></i><span>{tx(m.label)}</span>{number}</Link>}
    </Fragment>;
  })}</>;
}

const caseHref = (p: Place) => `/cases/${p.ref}`;
/** The pins that still lead somewhere, and the cases opened last that are not pinned. */
function useShortcuts(entries: Entry[], me?: string) {
  const p = usePlaces(me);
  const pins = (p?.pins ?? []).flatMap((x) => { const e = x.kind === "entry" ? entries.find((y) => y.key === x.ref) : undefined; return x.kind === "case" ? [{ ...x, label: x.label ?? "", href: caseHref(x) }] : e ? [{ ...x, label: e.label, href: e.href }] : []; });
  return { p, pins, recent: (p?.recent ?? []).filter((x) => !pinned(p, x)).slice(0, 5).map((x) => ({ ...x, label: x.label ?? "", href: caseHref(x) })) };
}

/** Pinned entries and cases, and what was opened last, below the menu. */
export function Shortcuts({ entries, me }: { entries: Entry[]; me?: string }) {
  const { p, pins, recent } = useShortcuts(entries, me), path = usePathname();
  const [open, setOpen] = useState(false), [e, setE] = useState("");
  if (!p || (!pins.length && !recent.length)) return null;
  const line = (x: { kind: string; ref: string; label: string; href: string }) => <Link key={x.kind + x.ref} href={x.href} title={x.label} className={"side-a sc-a" + (x.kind === "case" && path === x.href ? " here" : "")}><span>{x.label}</span></Link>;
  const set = (x: Place, on: boolean) => pin(x, on).then(() => setE("")).catch((y) => setE(y.message));
  return <div className="side-mine">
    <div className="side-g sc-h"><span>{t(pins.length ? "Pinned" : "Opened last")}</span><button type="button" className="link" onClick={() => setOpen(true)}>{t("Pin…")}</button></div>
    {pins.map(line)}
    {pins.length > 0 && recent.length > 0 && <div className="side-g">{t("Opened last")}</div>}
    {recent.map(line)}
    {open && <Modal title={t("Pinned")} onClose={() => setOpen(false)} footer={<button type="button" className="btn" onClick={() => setOpen(false)}>{t("Done")}</button>}>
      <p className="small muted">{t("What you pin stands below the menu, only for you. A case can be pinned on its own page too.")}</p>
      <div className="sc-l">{[...entries.filter((x) => !x.out).map((x) => ({ kind: "entry" as const, ref: x.key, label: x.label, group: x.group })), ...pins.filter((x) => x.kind === "case"), ...recent].map((x) => <label key={x.kind + x.ref}><input type="checkbox" checked={pinned(p, x)} onChange={(y) => set(x, y.target.checked)} />{x.label}<span className="small muted">{x.kind === "case" ? t("Case") : "group" in x ? x.group : ""}</span></label>)}</div>
      {e && <div className="err">{e}</div>}
    </Modal>}
  </div>;
}

/** Pins the case of the page, or lets it go. */
export function PinCase({ id, me }: { id: string; me?: string }) {
  const p = usePlaces(me), x: Place = { kind: "case", ref: id }, on = pinned(p, x);
  return p ? <button type="button" className="btn-s" aria-pressed={on} onClick={() => { pin(x, !on).catch(() => {}); }}>{t(on ? "Unpin" : "Pin")}</button> : null;
}

/** The search of the header: cases, and the entries of the menu while one types. */
export function HeaderSearch({ entries, me }: { entries: Entry[]; me?: string }) {
  const router = useRouter(), path = usePagePath(), id = useId();
  const [q, setQ] = useState(""), [open, setOpen] = useState(false), [hi, setHi] = useState(-1);
  const box = useRef<HTMLFormElement>(null);
  const { pins, recent } = useShortcuts(entries, me);
  useEffect(() => { setOpen(false); setQ(""); }, [path]);
  useEffect(() => { const f = (e: MouseEvent) => { if (!box.current?.contains(e.target as Node)) setOpen(false); }; document.addEventListener("mousedown", f); return () => document.removeEventListener("mousedown", f); }, []);
  const want = q.trim().toLowerCase();
  const found = want ? entries.filter((e) => `${e.label} ${e.group ?? ""}`.toLowerCase().includes(want)).slice(0, 6).map((e) => ({ label: e.label, note: e.group || t("Menu"), href: e.href, out: e.out }))
    : [...pins.map((x) => ({ label: x.label, note: t("Pinned"), href: x.href })), ...recent.map((x) => ({ label: x.label, note: t("Opened last"), href: x.href }))];
  const all: { label: string; note: string; href: string; out?: boolean }[] = [...found, ...(want ? [{ label: `${t("Search cases")}: “${q.trim()}”`, note: "", href: `/search?q=${encodeURIComponent(q.trim())}` }] : [])];
  const go = (href: string, out?: boolean) => { setOpen(false); if (out) location.assign(href); else if (/^[a-z]+:/i.test(href)) window.open(href, "_blank", "noopener"); else void mayLeave().then((yes) => { if (yes) router.push(href); }); };
  const show = open && all.length > 0;
  return <form className="hdr-search" role="search" ref={box} onSubmit={(e) => { e.preventDefault(); const x = all[hi]; if (x) go(x.href, x.out); else if (want) go(`/search?q=${encodeURIComponent(q.trim())}`); }}>
    <input name="q" type="search" autoComplete="off" value={q} placeholder={t("Search cases and menu")} aria-label={t("Search cases and menu")} role="combobox" aria-expanded={show} aria-controls={id} aria-autocomplete="list" aria-activedescendant={show && hi >= 0 ? `${id}-${hi}` : undefined}
      onFocus={() => { setOpen(true); setHi(-1); }} onBlur={(e) => { if (e.relatedTarget && !box.current?.contains(e.relatedTarget as Node)) setOpen(false); }} onChange={(e) => { setQ(e.target.value); setOpen(true); setHi(-1); }}
      onKeyDown={(e) => { if (e.key === "ArrowDown") { e.preventDefault(); setOpen(true); setHi(Math.min(hi + 1, all.length - 1)); } else if (e.key === "ArrowUp") { e.preventDefault(); setHi(Math.max(hi - 1, -1)); } else if (e.key === "Escape") setOpen(false); }} />
    {show && <div className="hs-pop" id={id} role="listbox" aria-label={t("Search cases and menu")}>{all.map((x, i) => <div key={i} id={`${id}-${i}`} role="option" aria-selected={i === hi} className={"hs-o" + (i === hi ? " hi" : "")} onMouseEnter={() => setHi(i)} onMouseDown={(e) => { e.preventDefault(); go(x.href, x.out); }}><span>{x.label}</span>{x.note && <small>{x.note}</small>}</div>)}</div>}
  </form>;
}

/** The year the app is looked at in; nothing where an app does not work by year. */
export function YearSwitch({ app, className }: { app: AppView | null; className: string }) {
  const p = usePeriod();
  if (!app || !p) return null;
  const name = t(p.by === "fiscalYear" ? "Fiscal year" : "Year"), one = (y: number) => (y ? `${name} ${fiscal(y)}` : t("Every year"));
  return <div className={className}><Dropdown required value={String(p.year)} options={[...p.years, 0].map((y) => ({ value: String(y), label: one(y) }))} onChange={(v) => chooseYear(app.key, Number(v) || 0)} a={{ "aria-label": `${name}: ${one(p.year)}` }} /></div>;
}
