"use client";
// Making a page on the page itself: the sections stand as people will see
// them, texts are written in place, sections and blocks are dragged by their
// handle, and a small bar on a section sets its ground, width and space.
import { useEffect, useMemo, useRef, useState } from "react";
import Modal from "@lowcode/ui/Modal";
import { useLoad } from "@lowcode/core/useLoad";
import { useTheme } from "@lowcode/look/theme";
import { api, type PageRow, type ProcessDef, type Screen, type Section, type Widget } from "@/lib/api";
import { t } from "@/lib/i18n";
import { useNews } from "@/lib/news";
import { makePages, sectionSamples, toUse, type PageUse } from "@/lib/sitepages";
import { useSession } from "@/lib/useSession";
import { AroundIs, type Around, type Service } from "@/components/blocks/around";
import { EXAMPLE, exampleAround, Mini, TemplateGallery } from "@/components/blocks/Mini";
import { isDrawn, isSection, SectionRow } from "@/components/blocks/Sections";
import { useRounds } from "@/components/RoundLine";
import { Editing, type Lang } from "@/components/blocks/Words";
import ScreenRenderer, { W, widgetLabel, WIDGETS } from "@/components/ScreenRenderer";
import BlockSide, { SectionSide } from "./BlockSide";
import { addRows, copyBlock, copyRow, dropBlock, dropRow, moveRow, place, setBlock, setRow, setWidth, share, toSections, type Spot } from "./edit";
import { Glyph, Seg, useAway } from "./PagePicks";
import { useWearer } from "./wearer";
import type { Wearer } from "@/lib/wearer";

export type Device = "computer" | "tablet" | "phone";
export const DEVICES: { key: Device; label: string; w?: number }[] = [{ key: "computer", label: "Computer" }, { key: "tablet", label: "Tablet", w: 768 }, { key: "phone", label: "Phone", w: 375 }];
type Drag = { row: number; col?: number };
type P = { s: Screen; /** whole: a step of its own for undo */ setRows: (rows: PageRow[], whole?: boolean) => void; device: Device; lang: Lang; /** settings of the page, shown while no block is chosen */ children: React.ReactNode };

/** What stands around the page while it is made: the services and the look of the app that shows it; else the real case types and news of the organisation, or examples. */
export function useMaking(page: string): { around: Around; example: boolean; app?: Wearer & { vars: React.CSSProperties } } {
  const s = useSession(), news = useNews(s?.id);
  const { data } = useLoad(() => api.get<ProcessDef[]>("/api/processes").catch(() => [] as ProcessDef[]));
  const app = useWearer(page, data), rounds = useRounds();
  return useMemo(() => {
    const own: Service[] = app ? app.services : (data ?? []).map((p) => ({ key: p.key, title: p.name, about: p.description, href: "#" })), ex = exampleAround(EXAMPLE.agency.slice(0, 6));
    return { around: { ...ex, outside: false, contact: app?.contact ?? ex.contact, services: data ? (own.length ? own : ex.services) : undefined, news: news?.items.length ? news.items : ex.news, rounds }, example: !!data && !own.length, app };
  }, [data, news, app, rounds]);
}

/** The page stands as wide as on the device; with less room it is drawn smaller, not laid out anew. */
function Frame({ device, worn, children }: { device: Device; /** the look of the app that shows the page */ worn?: React.CSSProperties; children: React.ReactNode }) {
  const box = useRef<HTMLDivElement>(null), [room, setRoom] = useState(0), w = DEVICES.find((d) => d.key === device)!.w ?? 1280;
  useEffect(() => { if (!box.current) return; const o = new ResizeObserver(([x]) => setRoom(x.contentRect.width)); o.observe(box.current); return () => o.disconnect(); }, []);
  const k = room ? Math.max(0.4, Math.min(1, room / w)) : 1;
  return <div ref={box}><div className={"pd-f pd-" + device} style={{ width: device === "computer" ? Math.max(w, Math.min(1440, room)) : w, zoom: k, "--k": k, ...worn } as React.CSSProperties}>{children}</div></div>;
}

export default function PageDesign({ s, setRows, device, lang, children }: P) {
  const rows = s.layout.rows, { around, example, app: worn } = useMaking(s.key), theme = useTheme();
  const [sel, setSel] = useState<Spot>(), [drag, setDrag] = useState<Drag>(), [over, setOver] = useState("");
  const [add, setAdd] = useState<number>(), [tpl, setTpl] = useState(false), [use, setUse] = useState<PageUse>(toUse(s));
  const box = useRef<HTMLDivElement>(null), [said, setSaid] = useState("");
  const app = useMemo(() => ({ key: worn?.key ?? s.key.replace(/-(site|home)$/, ""), name: worn?.name || theme.org || s.name }), [s.key, s.name, theme.org, worn]);
  const known = useMemo(() => (example ? [] : (around.services ?? []).map((x) => ({ process: x.key, title: x.title }))), [around, example]);
  const section = sel && rows[sel.row], block = sel?.col !== undefined ? section?.cols[sel.col] : section?.cols.length === 1 ? section.cols[0] : undefined;
  const spot = sel && block ? { row: sel.row, col: sel.col ?? 0 } : undefined;
  // undo may take away what was chosen
  useEffect(() => { if (sel && (!rows[sel.row] || (sel.col !== undefined && !rows[sel.row].cols[sel.col]))) setSel(undefined); }, [rows, sel]);

  const whole = (x: PageRow[], at?: Spot, words?: string) => { setRows(x, true); setSel(at); if (words) setSaid(t(words)); };
  /** Shows and focuses the section that was just moved or added. */
  const show = (row: number) => requestAnimationFrame(() => box.current?.querySelector<HTMLElement>(`[data-row="${row}"]`)?.scrollIntoView({ block: "nearest", behavior: "smooth" }));
  const move = (i: number, to: number) => { const m = moveRow(rows, i, to); if (m.rows !== rows) { whole(m.rows, m.at, "Moved"); show(m.at.row); requestAnimationFrame(() => box.current?.querySelector<HTMLElement>(`[data-row="${m.at.row}"] .pd-h`)?.focus()); } };
  const drop = (at: Spot) => (ev: React.DragEvent) => {
    ev.preventDefault(); ev.stopPropagation(); setDrag(undefined); setOver("");
    if (!drag) return;
    const m = drag.col !== undefined ? place(rows, { from: { row: drag.row, col: drag.col } }, at)
      : at.col === undefined ? moveRow(rows, drag.row, at.row) : rows[drag.row].cols.length === 1 ? place(rows, { from: { row: drag.row, col: 0 } }, at) : { rows, at: { row: drag.row } };
    if (m.rows !== rows) whole(m.rows, m.at, "Moved");
  };
  const hover = (id: string) => (ev: React.DragEvent) => { if (drag) { ev.preventDefault(); ev.stopPropagation(); if (over !== id) setOver(id); } };
  const end = () => { setDrag(undefined); setOver(""); };
  const begin = (x: Drag) => (ev: React.DragEvent) => { ev.stopPropagation(); ev.dataTransfer.effectAllowed = "move"; ev.dataTransfer.setData("text/plain", ""); const el = (ev.target as HTMLElement).closest(x.col === undefined ? ".pd-s" : ".pd-b"); if (el) ev.dataTransfer.setDragImage(el, 20, 20); setDrag(x); };
  const template = (key: string) => { const m = makePages(key, app, { for: use, services: known, old: s }); whole(m.home.layout.rows); setTpl(false); box.current?.scrollTo?.({ top: 0 }); };
  const insert = (more: PageRow[]) => { const at = add ?? rows.length; whole(addRows(rows, at, more).rows, { row: at }, "Something was added"); setAdd(undefined); show(at); };
  const addBlock = (i: number, w: string) => { const col = rows[i].cols.length; whole(setCols(rows, i, col < 3 ? share([...rows[i].cols, fresh(w)]) : [...rows[i].cols, fresh(w)]), { row: i, col }, "Something was added"); };
  const wide = toUse(s) === "site";

  const wrap = (i: number, r: PageRow) => (w: Widget, j: number, inner: React.ReactNode) => {
    const at = { row: i, col: j }, one = r.cols.length === 1, on = sel?.row === i && (sel.col === j || (one && sel.col === undefined)), set = (p: Partial<Widget>) => setRows(setBlock(rows, at, p)), id = `${i}.${j}`;
    return <div className={"pd-b" + (one ? " one" : "") + (on ? " on" : "") + (over === id + "a" ? " before" : over === id + "z" ? " after" : "")} role="group" tabIndex={0} aria-label={widgetLabel(w.widget)}
      onClick={(ev) => { ev.stopPropagation(); setSel(at); }} onFocus={(ev) => { if (ev.target === ev.currentTarget || (ev.target as HTMLElement).classList.contains("wr")) setSel(at); }}
      onKeyDown={(ev) => { if (ev.target !== ev.currentTarget) return; if (ev.key === "Delete" || ev.key === "Backspace") { ev.preventDefault(); whole(dropBlock(rows, at), undefined, "Removed"); } }}
      onDragOver={(ev) => { const b = ev.currentTarget.getBoundingClientRect(); hover(id + (ev.clientX > b.left + b.width / 2 ? "z" : "a"))(ev); }} onDrop={(ev) => drop({ row: i, col: over.endsWith("z") ? j + 1 : j })(ev)}>
      {!one && on && <BlockBar w={w} n={r.cols.length} drag={{ draggable: true, onDragStart: begin(at), onDragEnd: end }} move={(by) => { const m = place(rows, { from: at }, { row: i, col: by < 0 ? j - 1 : j + 2 }); whole(m.rows, m.at, "Moved"); }} at={j}
        width={(x) => whole(setWidth(rows, at, x), at)} copy={() => { const m = copyBlock(rows, at); whole(m.rows, m.at, "Something was added"); }} drop={() => whole(dropBlock(rows, at), undefined, "Removed")} />}
      {isDrawn(w) ? <Editing.Provider value={{ w, lang, set }}>{inner}{on && ADD[w.widget] && <button type="button" className="pd-more" onClick={() => set({ items: [...(w.items ?? []), {}] })}><Glyph k="plus" />{t(ADD[w.widget])}</button>}</Editing.Provider> : <div inert>{inner}</div>}
      {(w.roles?.length || w.from || w.until) && <span className="pd-who">{t("not for everyone or always")}</span>}
    </div>;
  };
  const draw = (w: Widget) => (w.widget === "iframe" && !w.url ? <p className="pb-none">{t("No address yet")}</p> : <Seen w={w} />);

  const gap = (i: number) => <div key={"g" + i} className={"pd-gap" + (over === "g" + i ? " on" : "")} onDragOver={hover("g" + i)} onDrop={drop({ row: i })}><button type="button" onClick={() => setAdd(i)}><Glyph k="plus" />{t("Add a section")}</button></div>;
  const side = <aside className="fb-pane fb-right"><div className="fb-props">
    {sel && section ? <><div className="fb-selbar"><b>{block ? widgetLabel(block.widget) : t("Section")}</b><span className="fb-sp" /><button type="button" className="btn-s" onClick={() => setSel(undefined)}>{t("Whole page")}</button></div>
      {spot && block && <BlockSide key={`${spot.row}.${spot.col}.${block.widget}`} w={block} lang={lang} services={example ? [] : around.services ?? []} set={(p) => setRows(setBlock(rows, spot, p))} section={section} setSection={(p, b) => setRows(setRow(b ? setBlock(rows, spot, b) : rows, spot.row, p))} />}
      {isSection(section) && !(section.ground === "picture" && block?.widget === "hero" && block.look === "picture") && <SectionSide row={section} set={(p) => setRows(setRow(rows, sel.row, p))} />}
    </> : <>{rows.length > 0 && <><button type="button" className="btn-o pd-tpl" onClick={() => setTpl(true)}>{t("Begin from another template")}</button>
      {rows.some((r) => !isSection(r)) && <div className="pd-old"><p>{t("This page was made before there were sections. It goes on looking as it does.")}</p><button type="button" className="btn-s" onClick={() => whole(toSections(rows), undefined)}>{t("Turn it into sections")}</button></div>}</>}{children}</>}
  </div></aside>;

  return <div className="pd">
    <div className="pd-c" ref={box} onClick={() => setSel(undefined)} onClickCapture={(e) => { if ((e.target as HTMLElement).closest("a")) e.preventDefault(); /* links of the page are written here, not followed */ }}>
      {!rows.length ? <Empty use={use} setUse={setUse} app={app} known={known} onPick={template} onOwn={() => setAdd(0)} /> : <>
        {example && <p className="pd-note small">{t("The services on this page are examples until the organisation has case types.")}</p>}
        <Frame device={device} worn={worn?.vars}>
          <AroundIs value={around}><div className={"pgs" + (wide ? " wide" : "")}>
            {rows.map((r, i) => [gap(i), <div key={i} data-row={i} className={"pd-s" + (sel?.row === i ? " on" : "") + (drag?.row === i && drag.col === undefined ? " gone" : "")} onClick={(ev) => { ev.stopPropagation(); setSel({ row: i }); }}>
              <SectionBar r={r} i={i} n={rows.length} drag={{ draggable: true, onDragStart: begin({ row: i }), onDragEnd: end }} set={(p) => whole(setRow(rows, i, p), sel?.row === i ? sel : { row: i })} move={(to) => move(i, to)} copy={() => { const m = copyRow(rows, i); whole(m.rows, m.at, "Something was added"); show(m.at.row); }} drop={() => whole(dropRow(rows, i), undefined, "Removed")} add={(w) => addBlock(i, w)} />
              {isSection(r) ? <SectionRow row={r} draw={draw} wrap={wrap(i, r)} />
                : <div className="ps-old"><div className="srow">{r.cols.map((w, j) => <section key={j} className={"scol sw-" + w.widget} style={{ gridColumn: `span ${w.width || 12}` }}>{wrap(i, r)(w, j, draw(w))}</section>)}</div></div>}</div>])}
            {gap(rows.length)}</div></AroundIs></Frame></>}
      <span className="sr" role="status">{said}</span>
    </div>
    {rows.length > 0 && side}
    {add !== undefined && <SectionGallery onClose={() => setAdd(undefined)} onPick={insert} around={around} />}
    {tpl && <Modal title={t("Choose a template")} onClose={() => setTpl(false)}><div className="pd-tg"><p>{t("What you wrote yourself stays: it goes to the same place of the new page, or to its end. Undo brings the old page back.")}</p><UseSeg use={use} setUse={setUse} /><TemplateGallery use={use} app={app} services={known} onPick={(x) => template(x.key)} /></div></Modal>}
  </div>;
}

const setCols = (rows: PageRow[], i: number, cols: Widget[]) => rows.map((r, n) => (n === i ? { ...r, cols } : r));
const ADD: Record<string, string> = { steps: "Add a step", faq: "Add a question", contact: "Add a person or office", files: "Add a file", logos: "Add a logo", links: "Add a link", figures: "Add a figure" };
/** A new block begins with the words of the ready section of its kind. */
const fresh = (w: string): Widget => structuredClone(sectionSamples.flatMap((x) => x.make()).flatMap((r) => r.cols).find((c) => c.widget === w) ?? { widget: w, width: 12, ...(w === "banner" ? { title: "เรื่องที่อยากแจ้งให้ทราบ" } : {}) });
const Seen = ({ w }: { w: Widget }) => { useSession(); return <W w={w} ctx={{}} />; };

type Handle = { draggable: true; onDragStart: (e: React.DragEvent) => void; onDragEnd: () => void };
const Tool = ({ k, label, on, off, act, children }: { k?: string; label: string; on?: boolean; off?: boolean; act: () => void; children?: React.ReactNode }) => <button type="button" title={t(label)} aria-label={t(label)} aria-pressed={on} disabled={off} className={on ? "on" : ""} onClick={(e) => { e.stopPropagation(); act(); }}>{k ? <Glyph k={k} /> : children}</button>;
const GROUND = [["plain", "Without a ground"], ["tint", "Light tint"], ["deep", "Deep colour"], ["picture", "Picture or drawing"]] as const;
const WIDTH = [["text", "As wide as a text"], ["page", "As wide as the page"], ["full", "As wide as the screen"]] as const, SPACE = [["small", "Little space"], ["normal", "Normal space"], ["large", "Much space"]] as const;

function SectionBar({ r, i, n, drag, set, move, copy, drop, add }: { r: PageRow; i: number; n: number; drag: Handle; set: (p: Partial<Section>) => void; move: (to: number) => void; copy: () => void; drop: () => void; add: (w: string) => void }) {
  const [open, setOpen] = useState(false), ref = useAway(open, () => setOpen(false)), parts = WIDGETS.filter((w) => !w.for || w.for === "portal");
  return <div className="pd-bar" role="toolbar" aria-label={`${t("Section")} ${i + 1}`} onClick={(e) => e.stopPropagation()}>
    <span className="pd-h" role="button" tabIndex={0} title={t("Drag, or press the arrow keys")} aria-label={`${t("Move the section")} ${i + 1}: ${t("Drag, or press the arrow keys")}`} {...drag} onKeyDown={(e) => { if (e.key === "ArrowUp" && i) { e.preventDefault(); move(i - 1); } if (e.key === "ArrowDown" && i < n - 1) { e.preventDefault(); move(i + 2); } }}><Glyph k="drag" /></span>
    <span role="group" aria-label={t("Ground")}>{GROUND.map(([k, l]) => <Tool key={k} label={l} on={(r.ground ?? (isSection(r) ? "plain" : undefined)) === k} act={() => set({ ground: k, ...(k === "picture" || r.ground === "picture" ? { motif: undefined } : {}) })}><i className={"pd-g pd-g-" + k} /></Tool>)}</span>
    <span role="group" aria-label={t("Width")}>{WIDTH.map(([k, l]) => <Tool key={k} k={k} label={l} on={(r.width ?? "page") === k} act={() => set({ width: k, ground: r.ground ?? "plain" })} />)}</span>
    <span role="group" aria-label={t("Space")}>{SPACE.map(([k, l]) => <Tool key={k} k={k} label={l} on={(r.space ?? "normal") === k} act={() => set({ space: k, ground: r.ground ?? "plain" })} />)}</span>
    <span><Tool k="up" label="Up" off={!i} act={() => move(i - 1)} /><Tool k="down" label="Down" off={i >= n - 1} act={() => move(i + 2)} />
      <span className="pd-add" ref={ref}><Tool k="beside" label="Put a block into this section" on={open} act={() => setOpen(!open)} />{open && <div className="pd-pal" role="group" aria-label={t("Blocks")}>{parts.map((w) => <button key={w.value} type="button" onClick={() => { setOpen(false); add(w.value); }}>{t(w.label)}</button>)}</div>}</span>
      <Tool k="copy" label="Duplicate" act={copy} /><Tool k="bin" label="Remove" act={drop} /></span>
  </div>;
}
const PARTS = [[4, "⅓"], [6, "½"], [8, "⅔"], [12, "1"]] as const;
function BlockBar({ w, n, at, drag, move, width, copy, drop }: { w: Widget; n: number; at: number; drag: Handle; move: (by: number) => void; width: (x: number) => void; copy: () => void; drop: () => void }) {
  return <div className="pd-bar pd-bb" role="toolbar" aria-label={widgetLabel(w.widget)} onClick={(e) => e.stopPropagation()}>
    <span className="pd-h" role="button" tabIndex={0} title={t("Drag, or press the arrow keys")} aria-label={`${t("Move")}: ${widgetLabel(w.widget)}`} {...drag} onKeyDown={(e) => { if (e.key === "ArrowLeft" && at) { e.preventDefault(); move(-1); } if (e.key === "ArrowRight" && at < n - 1) { e.preventDefault(); move(1); } }}><Glyph k="drag" /></span>
    <span role="group" aria-label={t("Width")}>{PARTS.map(([x, l]) => <Tool key={x} label={x === 12 ? "The whole width" : x === 4 ? "A third" : x === 6 ? "Half" : "Two thirds"} on={(w.width || 12) === x} act={() => width(x)}>{l}</Tool>)}</span>
    <span><Tool k="copy" label="Duplicate" act={copy} /><Tool k="bin" label="Remove" act={drop} /></span></div>;
}

const UseSeg = ({ use, setUse }: { use: PageUse; setUse: (u: PageUse) => void }) => <Seg label="Who is this page for?" of={[["site", "The public"], ["home", "Our staff"]] as const} value={use} onChange={setUse} />;

function Empty({ use, setUse, app, known, onPick, onOwn }: { use: PageUse; setUse: (u: PageUse) => void; app: { key: string; name: string }; known: { process: string; title: string }[]; onPick: (key: string) => void; onOwn: () => void }) {
  return <div className="pd-0"><h2>{t("What kind of work is this page for?")}</h2><p>{t("Choose the nearest one. You get a whole page with words to change: press any text and write. Everything can be moved, removed or undone.")}</p>
    <UseSeg use={use} setUse={setUse} /><TemplateGallery use={use} app={app} services={known} onPick={(x) => onPick(x.key)} /><p className="pd-or">{t("Or build it piece by piece")} <button type="button" className="btn-o" onClick={(e) => { e.stopPropagation(); onOwn(); }}>{t("Choose the first section")}</button></p></div>;
}

function SectionGallery({ onPick, onClose, around }: { onPick: (rows: PageRow[]) => void; onClose: () => void; around: Around }) {
  const groups = useMemo(() => { const m = new Map<string, { key: string; name: string; rows: PageRow[] }[]>(); for (const x of sectionSamples) m.set(x.group, [...(m.get(x.group) ?? []), { key: x.key, name: x.name, rows: x.make() }]); return [...m]; }, []);
  return <Modal title={t("Add a section")} onClose={onClose} sheet><div className="pd-sg">{groups.map(([g, xs]) => <section key={g}><h4>{t(g)}</h4><ul>{xs.map((x) => <li key={x.key} className="mn-p"><Mini rows={x.rows} services={around.services?.slice(0, 6)} width={1080} tall={0.46} /><button type="button" onClick={() => onPick(structuredClone(x.rows))}><b>{t(x.name)}</b></button></li>)}</ul></section>)}</div></Modal>;
}

/** The page as people will see it, in the width of a device. */
export function PagePreview({ s, device }: { s: Screen; device: Device }) {
  const { around, app } = useMaking(s.key);
  // links of the page are only looked at here
  return <div className="pd-c" onClickCapture={(e) => { if ((e.target as HTMLElement).closest("a")) { e.preventDefault(); e.stopPropagation(); } }}><Frame device={device} worn={app?.vars}><AroundIs value={around}><ScreenRenderer screen={s} ctx={{}} wide={toUse(s) === "site"} /></AroundIs></Frame></div>;
}
