"use client";
// Small choosers of the page editor: drawings, icons, where a button leads,
// and lists whose order one changes.
import { useEffect, useRef, useState } from "react";
import Dropdown from "@lowcode/ui/Dropdown";
import Icon from "@lowcode/ui/Icon";
import { FileField } from "@lowcode/forms/Files";
import { useLoad } from "@lowcode/core/useLoad";
import { api, type PageButton, type ProcessDef, type Screen, type Widget } from "@/lib/api";
import { t } from "@/lib/i18n";
import Motif, { MOTIFS } from "@/components/blocks/Motif";
import { iconFor, SERVICE_ICON_NAMES, SERVICE_ICONS } from "@/components/blocks/icons";
import { ServiceIcon } from "@/components/blocks/parts";
import { say, type Lang } from "@/components/blocks/Words";
import { inList } from "./edit";

export const Prop = ({ label, children }: { label: string; children: React.ReactNode }) => <div className="fb-prop"><span>{t(label)}</span>{children}</div>;
export function Seg<K extends string | number>({ label, of, value, onChange }: { label: string; of: readonly (readonly [K, string])[]; value: K; onChange: (k: K) => void }) {
  return <Prop label={label}><div className="fb-seg pd-seg" role="group" aria-label={t(label)}>{of.map(([k, l]) => <button key={k} type="button" aria-pressed={k === value} className={k === value ? "on" : ""} onClick={() => onChange(k)}>{t(l)}</button>)}</div></Prop>;
}

/** Closes a small box when one presses elsewhere or Escape. */
export function useAway(open: boolean, shut: () => void) {
  const ref = useRef<HTMLDivElement>(null), f = useRef(shut);
  f.current = shut;
  useEffect(() => {
    if (!open) return;
    const away = (e: PointerEvent) => { if (!ref.current?.contains(e.target as Node)) f.current(); };
    const esc = (e: KeyboardEvent) => { if (e.key === "Escape") { e.stopPropagation(); f.current(); ref.current?.querySelector<HTMLElement>("button")?.focus(); } };
    document.addEventListener("pointerdown", away); document.addEventListener("keydown", esc, true);
    return () => { document.removeEventListener("pointerdown", away); document.removeEventListener("keydown", esc, true); };
  }, [open]);
  return ref;
}

const PICTURE = { accept: ["image"] };
/** A picture of one's own, or one of the drawings. */
export function PictureOrDrawing({ w, set, none, noPicture }: { w: Pick<Widget, "image" | "alt" | "motif">; set: (p: Pick<Widget, "image" | "alt" | "motif">) => void; none?: string; noPicture?: boolean }) {
  return <>
    <Prop label="Drawing"><div className="pd-mo" role="group" aria-label={t("Drawing")}>
      {MOTIFS.map((m) => { const on = !w.image && (w.motif ?? none) === m.value; return <button key={m.value} type="button" aria-pressed={on} className={on ? "on" : ""} title={t(m.label)} aria-label={t(m.label)} onClick={() => set({ motif: m.value, image: undefined, alt: undefined })}><Motif name={m.value} at="xMidYMid" /></button>; })}</div></Prop>
    {!noPicture && <Prop label="Or a picture of your own"><FileField multiple={false} value={w.image ? [w.image] : []} onChange={(v) => set({ image: v[0], alt: v[0] ? w.alt : undefined, motif: w.motif })} rule={PICTURE} /></Prop>}
    {w.image && <label className="fb-prop"><span>{t("What the picture shows")}</span><input value={w.alt ?? ""} onChange={(x) => set({ ...w, alt: x.target.value || undefined })} /><span className="small muted">{t("Read aloud to people who cannot see it. Leave empty when it is only decoration.")}</span></label>}
  </>;
}

/** The picture of a service, chosen from the set by its name. */
export function ServiceIconPick({ value, usual, onChange, label }: { value?: string; usual?: string; label: string; onChange: (x?: string) => void }) {
  const [open, setOpen] = useState(false), [q, setQ] = useState(""), ref = useAway(open, () => setOpen(false)), at = value ?? usual;
  const all = SERVICE_ICON_NAMES.filter((k) => !q.trim() || t(SERVICE_ICONS[k].name).toLowerCase().includes(q.trim().toLowerCase()) || iconFor(q.trim()) === k);
  return <div className="pd-ic" ref={ref}><button type="button" aria-expanded={open} aria-label={`${t("Icon")}: ${label}`} onClick={() => setOpen(!open)}>{at ? <ServiceIcon name={at} size={28} /> : <Icon name="plus" size={20} />}</button>
    {open && <div className="pd-ic-g" role="dialog" aria-label={t("Icon")}><input autoFocus type="search" placeholder={t("Search")} aria-label={t("Search")} value={q} onChange={(x) => setQ(x.target.value)} />
      <div>{all.map((k) => <button key={k} type="button" title={t(SERVICE_ICONS[k].name)} aria-label={t(SERVICE_ICONS[k].name)} aria-pressed={k === at} className={k === at ? "on" : ""} onClick={() => { onChange(k === usual ? undefined : k); setOpen(false); }}><ServiceIcon name={k} size={30} /></button>)}</div>
      {value && <button type="button" className="link small" onClick={() => { onChange(undefined); setOpen(false); }}>{t(usual ? "The usual one" : "No icon")}</button>}</div>}</div>;
}

const WHERE = [["services", "All services"], ["service", "One service"], ["track", "Following a request"], ["news", "News"], ["page", "Another page"], ["work", "My work"], ["cases", "Cases one may see"], ["link", "An address on the web"]] as const;
/** The buttons of a block: their words are written on the page, where they lead is chosen here. */
export function ButtonsEdit({ list = [], set, lang, most = 2, words }: { list?: PageButton[]; set: (x?: PageButton[]) => void; lang: Lang; most?: number; /** the words are written here: they cannot be on the page itself */ words?: boolean }) {
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes").catch(() => [] as ProcessDef[]));
  const { data: pages } = useLoad(() => api.get<Screen[]>("/api/screens").catch(() => [] as Screen[]));
  const put = (i: number, p: Partial<PageButton>) => set(inList.set(list, i, p));
  return <Prop label="Buttons"><div className="bp-items">{list.map((b, i) => <div key={i} className="bp-item">
    <div className="pd-it"><b>{say(b, "title", lang) || t("Button")}</b><Moves i={i} n={list.length} move={(by) => set(inList.move(list, i, by))} drop={() => { const x = inList.drop(list, i); set(x.length ? x : undefined); }} name={say(b, "title", lang) || t("Button")} /></div>
    {words && <input aria-label={t("Text of the button")} placeholder={t("Text of the button")} value={(lang === "en" ? b.titleEn : b.title) ?? ""} onChange={(x) => put(i, lang === "en" ? { titleEn: x.target.value || undefined } : { title: x.target.value || undefined })} />}
    <Dropdown placeholder={t("Where does it lead?")} value={b.to ?? (b.url ? "link" : "")} options={WHERE.map(([value, l]) => ({ value, label: t(l) }))} onChange={(v) => put(i, { to: (v || undefined) as PageButton["to"], ref: undefined, url: undefined })} />
    {b.to === "service" && <Dropdown placeholder={t("Choose a service")} value={b.ref ?? ""} options={(procs ?? []).map((p) => ({ value: p.key, label: p.name }))} onChange={(v) => put(i, { ref: v || undefined })} />}
    {b.to === "page" && <Dropdown placeholder={t("Choose a page")} value={b.ref ?? ""} options={(pages ?? []).filter((p) => p.kind === "portal").map((p) => ({ value: p.key, label: p.name }))} onChange={(v) => put(i, { ref: v || undefined })} />}
    {(b.to === "link" || (!b.to && b.url !== undefined)) && <input aria-label={t("Address")} placeholder="https://" value={b.url ?? ""} onChange={(x) => put(i, { url: x.target.value || undefined })} />}
  </div>)}{list.length < most && <button type="button" className="btn-s" onClick={() => set([...list, { to: "services", title: "ดูบริการ" }])}>{t("Add a button")}</button>}</div></Prop>;
}

export function Moves({ i, n, move, drop, name }: { i: number; n: number; move: (by: number) => void; drop?: () => void; name: string }) {
  return <span className="pd-mv"><button type="button" disabled={!i} aria-label={`${t("Up")}: ${name}`} title={t("Up")} onClick={() => move(-1)}><Glyph k="up" /></button><button type="button" disabled={i >= n - 1} aria-label={`${t("Down")}: ${name}`} title={t("Down")} onClick={() => move(1)}><Glyph k="down" /></button>
    {drop && <button type="button" aria-label={`${t("Remove")}: ${name}`} title={t("Remove")} onClick={drop}><Glyph k="bin" /></button>}</span>;
}

const G: Record<string, string> = {
  up: "M12 19V5M6 11l6-6 6 6", down: "M12 5v14M6 13l6 6 6-6", bin: "M5 7h14M9 7V4.500h6V7M7 7l1 13h8l1-13M10.500 11v5.500M13.500 11v5.500", copy: "M8 8h12v12H8zM16 8V4H4v12h4", plus: "M12 5v14M5 12h14",
  drag: "M9 5.500h.01M15 5.500h.01M9 12h.01M15 12h.01M9 18.500h.01M15 18.500h.01", text: "M8 4v16M16 4v16M10.500 9h3M10.500 12h3M10.500 15h3", page: "M5 4v16M19 4v16M8 9h8M8 12h8M8 15h8", full: "M3 12h18M7 8l-4 4 4 4M17 8l4 4-4 4",
  small: "M5 10h14M5 14h14", normal: "M5 7.500h14M5 16.500h14", large: "M5 4h14M5 20h14", eye: "M2.500 12S6 5.500 12 5.500 21.500 12 21.500 12 18 18.500 12 18.500 2.500 12 2.500 12zM12 14.800a2.800 2.800 0 1 0 0-5.600 2.800 2.800 0 0 0 0 5.600z", beside: "M4 5h7v14H4zM16.500 9v6M13.500 12h6",
};
export const Glyph = ({ k }: { k: string }) => <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" strokeWidth={k === "drag" ? 2.600 : 1.700} strokeLinecap="round" strokeLinejoin="round" aria-hidden focusable="false"><path d={G[k]} /></svg>;
