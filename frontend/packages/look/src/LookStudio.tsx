"use client";
// Designing the look of an app, a micro app or the pages for everyone. Three
// steps: start from a finished look, make it one's own with a few big choices,
// and only who wants to opens the details. The real pages stand beside it.
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import Dropdown from "@lowcode/ui/Dropdown";
import DropZone from "@lowcode/ui/DropZone";
import { type KeptLook as Kept, looksOf, pageOf } from "./sources";
import { TONES } from "@lowcode/core/tones";
import { BASE, Choice, CHOICES, Design, designVars, LOOK_KEYS, over, remarks, StartLook, STARTS } from "./design";
import { t } from "@lowcode/core/i18n";
import { contrast, FONTS, isHex, onColor, Theme } from "./theme";
import { COLOURS, CORNERS, cornersOf, moodOf, MOODS, ROOM, roomOf, typeOf, TYPES, withColour, withCorners, withMood, withRoom, withType } from "./big";
import IconPick from "@lowcode/ui/IconPick";
import MiniPage from "./MiniPage";
import { coloursOf } from "./logo";
import { useLoad } from "@lowcode/core/useLoad";

export type LookPage = { value: string; label: string; /** one of the pages always at hand, under this short name */ tab?: string };
const TABS = [["style", "Looks"], ["big", "Make it yours"], ["fine", "Details"]] as const;
const SCREENS = [{ key: "computer", label: "Computer", w: 1366, h: 768 }, { key: "tablet", label: "Tablet", w: 820, h: 1060 }, { key: "phone", label: "Phone", w: 375, h: 740 }] as const;
/** What a choice left out looks like, where that is one of the choices. */
const USUAL: Partial<Record<Choice, string>> = { nav: "side", mark: "bar", icons: "off", head: "plain", sheet: "parts", width: "full", gap: "normal", labels: "top", field: "line", form: "sections" };
const lean = <T extends object>(x: T): T => Object.fromEntries(Object.entries(x).filter(([, v]) => v !== undefined && v !== "")) as T;
const styleOf = (th: Theme) => lean(Object.fromEntries(LOOK_KEYS.map((k) => [k, th[k]]))) as Theme;

/** The marks of the eight colours as they are without a choice (flow.css). */
const USUAL_STATES = ["#0f62fe", "#007d79", "#198038", "#8e6a00", "#ba4e00", "#da1e28", "#8a3ffc", "#6f6f6f"];

export function LookStudio({ value, base: given, under, pages, frame, readOnly, logo = true, footer, me, admin, onChange, onError, children }: {
  value: Theme; /** the look it stands on, all together */ base: Theme;
  /** The looks between the organisation's and this one, for the preview. */ under: Theme[];
  pages: LookPage[]; /** name of the preview's frame: which draft it shows */ frame: string;
  readOnly?: boolean; logo?: boolean; footer?: boolean; me?: string; admin?: boolean;
  onChange: (x: Theme) => void; onError: (e?: string) => void; children?: React.ReactNode;
}) {
  const [tab, setTab] = useState<(typeof TABS)[number][0]>("style"), base = useMemo(() => over(BASE, given), [given]);
  const past = useRef<Theme[]>([]), at = useRef(0);
  const [start] = useState(value); // as it was when the designer was opened
  const [, again] = useState(0);
  const put = (x: Theme, step = false) => { // one step back per thing changed, not per shade tried
    const now = Date.now();
    if (step || now - at.current > 900) past.current = [...past.current.slice(-40), value];
    at.current = now;
    onChange(lean(x)); again((n) => n + 1);
  };
  const undo = () => { const x = past.current.pop(); at.current = 0; if (x) { onChange(x); again((n) => n + 1); } };
  const all = over(base, value), d = value.design ?? {}, ad = all.design ?? {};
  const set = (p: Partial<Theme>) => put({ ...value, ...p });
  const setD = (p: Partial<Design>) => { const x = lean({ ...d, ...p }); put({ ...value, design: Object.keys(x).length ? x : undefined }); };
  const pick = (k: Choice, v: string) => setD({ [k]: v === base.design?.[k] || (!base.design?.[k] && v === USUAL[k]) ? undefined : v });
  const wear = (th: Theme, style?: string) => put({ ...lean({ logo: value.logo, footer: value.footer }), ...styleOf(th), design: { ...th.design, sign: d.sign, style } }, true);

  const seg = (k: Choice) => { const c = CHOICES[k], v = ad[k] ?? USUAL[k];
    return <div className="ls-f" key={k}><span className="ls-l">{t(c.label)}{d[k] !== undefined && <Back on={() => setD({ [k]: undefined })} />}</span>
      <div className={"ls-c n" + c.of.length} role="group" aria-label={t(c.label)}>{c.of.map(([w, l]) => <button key={w} type="button" aria-pressed={v === w} className={v === w ? "on" : ""} onClick={() => pick(k, w)}><Drawn k={k} w={w} /><span>{t(l)}</span></button>)}</div></div>; };
  const nums = (label: string, of: number[], v: number | undefined, on: (n?: number) => void, own: boolean, name?: (n: number) => string) => (
    <div className="ls-f"><span className="ls-l">{t(label)}{own && <Back on={() => on(undefined)} />}</span>
      <div className="ls-n" role="group" aria-label={t(label)}>{(v === undefined || of.includes(v) ? of : [...of, v].sort((a, b) => a - b)).map((n) => <button key={n} type="button" aria-pressed={v === n} className={v === n ? "on" : ""} onClick={() => on(n)}>{name ? name(n) : n}</button>)}</div></div>);
  const col = (label: string, v: string | undefined, shown: string, on: (v?: string) => void) => <Colour key={label} label={t(label)} value={v} shown={shown} onChange={on} />;
  const big = (x: Theme) => put(over(value, x), true), mood = moodOf(all);
  const inLogo = useLogoColours(all.logo);
  const accent = isHex(all.accent) ? all.accent! : "#0f62fe", surface = ad.surface ?? "#ffffff";
  const takeLogo = (fs: File[]) => { const f = fs[0]; if (!f) return; if (f.size > 300_000) { onError(t("The logo is too large (keep it under 300 KB)")); return; }
    const r = new FileReader(); r.onload = () => { onError(undefined); set({ logo: String(r.result) }); }; r.readAsDataURL(f); };
  const says = remarks(all);
  // as high as what is left of the window under it, wherever it stands
  const me0 = useRef<HTMLDivElement>(null), [top, setTop] = useState(210);
  useLayoutEffect(() => { if (me0.current) setTop(Math.round(me0.current.getBoundingClientRect().top + window.scrollY) + 16); }, []);

  return (
    <div className="ls" ref={me0} style={{ ["--ls-top" as string]: `${top}px` }}>
      <fieldset className="ls-pane plain" disabled={readOnly}>
        <div className="ls-tabs" role="tablist">{TABS.map(([k, l]) => <button key={k} type="button" role="tab" aria-selected={tab === k} className={tab === k ? "on" : ""} onClick={() => setTab(k)}>{t(l)}</button>)}</div>
        <div className="ls-body">
          {tab === "style" && <Styles all={all} own={value} me={me} admin={admin} wear={wear} plain={() => put(lean({ logo: value.logo, footer: value.footer, design: d.sign ? { sign: d.sign } : undefined }), true)} onError={onError} />}
          {tab === "big" && <>
            {logo && <div className="ls-f"><span className="ls-l">{t("Logo or sign")}</span>
              {value.logo ? <div className="th-logo"><img src={value.logo} alt="" /><button type="button" className="btn-s danger" onClick={() => set({ logo: undefined })}>{t("Remove")}</button></div>
                : <div className="ls-sign"><DropZone accept="image/png,image/jpeg,image/svg+xml,image/webp" onFiles={takeLogo} label={t("Drop a PNG, SVG or JPEG logo")} />
                  <span>{t("or a sign")}<IconPick value={ad.sign} usual="" onChange={(x) => setD({ sign: x })} />{d.sign && <Back on={() => setD({ sign: undefined })} />}</span></div>}</div>}
            <div className="ls-f"><span className="ls-l">{t("Main colour")}</span>
              {inLogo.length > 0 && <div className="ls-sw" role="group" aria-label={t("From the logo")}><small>{t("From the logo")}</small>{inLogo.map((c) => <Swatch key={c} c={c} on={accent === c} pick={() => big(withColour(all, c))} />)}</div>}
              <div className="ls-sw" role="group" aria-label={t("Main colour")}>{COLOURS.map((c) => <Swatch key={c} c={c} on={accent === c} pick={() => big(withColour(all, c))} />)}
                <label className="ls-any" title={t("Another colour")}><input type="color" aria-label={t("Another colour")} value={accent} onChange={(x) => put(over(value, withColour(all, x.target.value)))} /></label></div></div>
            <div className="ls-f"><span className="ls-l">{t("Light or dark")}</span><div className="ls-c n2" role="group" aria-label={t("Light or dark")}>{MOODS.map((m) => { const x = over(all, withMood(all, m.key)), xd = x.design ?? {};
              return <button key={m.key} type="button" aria-pressed={mood === m.key} className={mood === m.key ? "on" : ""} onClick={() => big(m.key === "dark" && ad.nav === "top" ? over(withMood(all, m.key), { design: { nav: "side" } }) : withMood(all, m.key))}>
                <i className="ls-mood" style={{ background: xd.ground ?? "#f4f4f4" }} aria-hidden><b style={{ background: x.header ?? "#ffffff" }} /><b style={{ background: xd.rail ?? xd.surface ?? "#ffffff" }} /><b style={{ background: accent }} /></i><span>{t(m.label)}</span></button>; })}</div></div>
            <div className="ls-f"><span className="ls-l">{t("Lettering")}</span><div className="ls-fonts" role="group" aria-label={t("Lettering")}>{TYPES.map((x) => { const on = typeOf(all) === x.key;
              return <button key={x.key} type="button" aria-pressed={on} className={on ? "on" : ""} onClick={() => big(withType(x.key))}><b style={{ fontFamily: `"${x.heading}"` }}>{t("Budget 2571")}</b><span style={{ fontFamily: `"${x.font}"` }}>{t(x.about)}</span></button>; })}</div></div>
            <div className="ls-f"><span className="ls-l">{t("Corners")}</span><div className="ls-c n4" role="group" aria-label={t("Corners")}>{CORNERS.map((x) => { const on = cornersOf(all) === x.key;
              return <button key={x.key} type="button" aria-pressed={on} className={on ? "on" : ""} onClick={() => big(withCorners(x.key))}><i className="ls-cor" style={{ borderTopLeftRadius: x.card }} aria-hidden /><span>{t(x.label)}</span></button>; })}</div></div>
            <div className="ls-f"><span className="ls-l">{t("Space")}</span><div className="ls-n" role="group" aria-label={t("Space")}>{ROOM.map((x) => { const on = roomOf(all) === x.key;
              return <button key={x.key} type="button" aria-pressed={on} className={on ? "on" : ""} onClick={() => big(withRoom(x.key))}>{t(x.label)}</button>; })}</div></div>
            {seg("nav")}{seg("form")}
            {says.length > 0 && <div className="ls-say" role="status"><b>{t("Mended so that it can be read")}</b>{says.map((x) => <p key={x}>{t(x)}</p>)}</div>}
          </>}
          {tab === "fine" && <>
            <p className="small muted">{t("Single parts, for those who want to go further. Nothing here has to be set.")}</p>
            <Fold name="Colours">
              {col("Main colour (buttons)", value.accent, accent, (v) => set({ accent: v }))}
              {col("Header bar", value.header, all.header ?? "#161616", (v) => set({ header: v }))}
              {col("Behind the menu", d.rail, ad.rail ?? surface, (v) => setD({ rail: v }))}
              {col("Ground", d.ground, ad.ground ?? "#f4f4f4", (v) => setD({ ground: v }))}
              {col("Cards and tables", d.surface, surface, (v) => setD({ surface: v }))}
              {col("Text", d.ink, ad.ink ?? "#161616", (v) => setD({ ink: v }))}
              {col("Headings", isHex(d.title) ? d.title : undefined, isHex(ad.title) ? ad.title! : designVars(all, false)["--cm-title"], (v) => setD({ title: v }))}
              {col("Links and what is chosen", d.link, ad.link ?? accent, (v) => setD({ link: v }))}
              <h4>{t("Charts")}{d.charts && <Back on={() => setD({ charts: undefined })} />}</h4>
              <div className="ls-ch">{[0, 1, 2, 3, 4].map((i) => { const cs = ad.charts ?? ["#0f62fe", "#ba4e00", "#009d9a", "#9f1853", "#8a3ffc"];
                return <input key={i} type="color" aria-label={`${t("Chart colour")} ${i + 1}`} value={cs[i] ?? "#6b7c93"} onChange={(x) => setD({ charts: [0, 1, 2, 3, 4].map((j) => (j === i ? x.target.value : cs[j] ?? "#6b7c93")) })} />; })}</div>
              <h4>{t("Stages and choices")}{d.states && <Back on={() => setD({ states: undefined })} />}</h4>
              <div className="ls-ch">{TONES.map((x, i) => <input key={x.value} type="color" aria-label={`${t("Stages and choices")}: ${t(x.label)}`} title={t(x.label)} value={ad.states?.[i] || USUAL_STATES[i]} onChange={(e) => setD({ states: TONES.map((_, j) => (j === i ? e.target.value : ad.states?.[j] ?? "")) })} />)}</div>
              {says.length ? says.map((x) => <p key={x} className="ls-say">{t(x)}</p>) : <p className="small muted">{t("Every text can be read on its ground (WCAG AA).")} {t("On the buttons")}: {contrast(accent, onColor(accent)).toFixed(1)} : 1</p>}
            </Fold>
            <Fold name="Lettering">
              <div className="ls-f"><span className="ls-l">{t("Font")}{value.font && <Back on={() => set({ font: undefined })} />}</span>
                <Dropdown value={all.font ?? FONTS[0]} options={FONTS.map((f) => ({ value: f, label: f }))} onChange={(v) => set({ font: !v || v === (base.font ?? FONTS[0]) ? undefined : v })} /></div>
              <div className="ls-f"><span className="ls-l">{t("Font of headings")}{d.heading && <Back on={() => setD({ heading: undefined })} />}</span>
                <Dropdown value={ad.heading ?? "*"} options={[{ value: "*", label: t("Same as the text") }, ...FONTS.map((f) => ({ value: f, label: f }))]} onChange={(v) => setD({ heading: v === "*" ? undefined : v })} /></div>
              {nums("Title of a page", [20, 24, 28, 32, 36], ad.headingSize ?? 28, (n) => setD({ headingSize: n }), d.headingSize !== undefined)}
              {nums("Base text size", [13, 14, 15, 16, 17], all.baseSize ?? 14, (n) => set({ baseSize: n }), value.baseSize !== undefined)}
            </Fold>
            <Fold name="Parts">
              {nums("Corners of buttons and fields", [0, 4, 8, 12, 16], all.radius ?? 0, (n) => set({ radius: n }), value.radius !== undefined)}
              {nums("Corners of cards", [0, 4, 8, 12, 18, 24], ad.cardRadius ?? all.radius ?? 0, (n) => setD({ cardRadius: n }), d.cardRadius !== undefined)}
              {(["button", "field", "labels", "card", "table", "state"] as Choice[]).map(seg)}
              <Rows v={all.density ?? "normal"} own={value.density !== undefined} set={(x) => set({ density: x })} />
            </Fold>
            <Fold name="Page and menu">
              {(["mark", "icons", "head", "sheet", "width", "gap"] as Choice[]).map(seg)}
              <div className="ls-f"><span className="ls-l">{t("At night")}{value.mode && <Back on={() => set({ mode: undefined })} />}</span>
                <div className="ls-n">{([["light", "Stay light"], ["system", "Follow device"], ["dark", "Always dark"]] as const).map(([k, l]) => <button key={k} type="button" aria-pressed={(all.mode ?? "light") === k} className={(all.mode ?? "light") === k ? "on" : ""} onClick={() => set({ mode: k })}>{t(l)}</button>)}</div></div>
              {footer && <label className="ls-f"><span className="ls-l">{t("Footer text")}</span><input value={value.footer ?? ""} onChange={(x) => set({ footer: x.target.value || undefined })} /></label>}
            </Fold>
          </>}
        </div>
        <div className="ls-foot"><button type="button" className="btn-s" disabled={!past.current.length} onClick={undo}>{t("Undo")}</button>
          <button type="button" className="btn-s" disabled={JSON.stringify(start) === JSON.stringify(value)} onClick={() => put(start, true)}>{t("Back to the start")}</button>{children}</div>
      </fieldset>
      <Preview layers={[...under, value]} before={[...under, start]} pages={pages} frame={frame} />
    </div>
  );
}

const Back = ({ on }: { on: () => void }) => <button type="button" className="ls-back" title={t("Back to what it was")} aria-label={t("Back to what it was")} onClick={on}>↺</button>;

const Swatch = ({ c, on, pick }: { c: string; on: boolean; pick: () => void }) => <button type="button" className={"ls-dot" + (on ? " on" : "")} style={{ background: c }} aria-label={c} aria-pressed={on} onClick={pick} />;
const Fold = ({ name, children }: { name: string; children: React.ReactNode }) => <details className="ls-fold"><summary>{t(name)}</summary>{children}</details>;
/** The colours of the logo shown now; none while there is none. */
function useLogoColours(logo?: string) {
  const [cs, set] = useState<string[]>([]);
  useEffect(() => { let on = true; if (logo) void coloursOf(logo).then((x) => { if (on) set(x); }); else set([]); return () => { on = false; }; }, [logo]);
  return cs;
}

function Rows({ v, own, set }: { v: string; own: boolean; set: (x?: string) => void }) {
  return <div className="ls-f"><span className="ls-l">{t("Height of table rows")}{own && <Back on={() => set(undefined)} />}</span>
    <div className="ls-n">{([["compact", "Low"], ["normal", "Normal"], ["comfortable", "High"]] as const).map(([k, l]) => <button key={k} type="button" aria-pressed={v === k} className={v === k ? "on" : ""} onClick={() => set(k)}>{t(l)}</button>)}</div></div>;
}

/** One colour: what is shown now, and the way back to the one it stands on. */
function Colour({ label, value, shown, onChange }: { label: string; value?: string; shown: string; onChange: (v?: string) => void }) {
  const [txt, setTxt] = useState(value ?? shown);
  useEffect(() => setTxt(value ?? shown), [value, shown]);
  return <div className="ls-col"><input type="color" aria-label={label} value={isHex(value) ? value : shown} onChange={(x) => onChange(x.target.value)} /><span>{label}</span>
    {value ? <Back on={() => onChange(undefined)} /> : <i />}
    <input className="mono" aria-label={`${label} (#rrggbb)`} spellCheck={false} maxLength={7} value={txt} onChange={(x) => { const v = x.target.value.trim(); setTxt(v); if (isHex(v)) onChange(v.toLowerCase()); }} onBlur={() => setTxt(value ?? shown)} /></div>;
}

/** A small drawing of a choice, in the colours of the designer. */
function Drawn({ k, w }: { k: Choice; w: string }) { return <i className={`dr dr-${k} dr-${w}`} aria-hidden><b /><b /><b /></i>; }

/** Ready-made styles and those kept in the organisation. */
function Styles({ all, own, me, admin, wear, plain, onError }: { all: Theme; own: Theme; me?: string; admin?: boolean; wear: (t: Theme, style?: string) => void; /** nothing of its own */ plain: () => void; onError: (e?: string) => void }) {
  const { data: kept, setData } = useLoad(() => Promise.resolve(looksOf()?.all() ?? []).catch(() => [] as Kept[]));
  const [name, setName] = useState("");
  const keep = () => looksOf()?.keep(name, styleOf(all)).then((x) => { setData([...(kept ?? []), x]); setName(""); onError(undefined); }).catch((x) => onError(x.message));
  const drop = (id: string) => looksOf()?.drop(id).then(() => setData((kept ?? []).filter((x) => x.id !== id))).catch((x) => onError(x.message));
  const card = (s: Pick<StartLook, "key" | "name" | "about" | "theme">, more?: React.ReactNode) => <div key={s.key} className={"ls-st" + (own.design?.style === s.key ? " on" : "")}>
    <button type="button" aria-pressed={own.design?.style === s.key} onClick={() => wear(s.theme, s.key)}><MiniPage theme={s.theme} /><b>{s.name}</b><span>{s.about}</span></button>{more}</div>;
  return <>
    <p className="small muted">{t("Start from a style, then change any part of it. Your content stays as it is.")}</p>
    <div className="ls-sts">{STARTS.map((s) => card({ ...s, name: t(s.name), about: t(s.about) }))}</div>
    <button type="button" className="btn-s ls-wide" disabled={!Object.keys(styleOf(own)).length} onClick={plain}>{t("Without a look of its own")}</button>
    <h4>{t("Kept in the organisation")}</h4>
    {!!kept?.length && <div className="ls-sts">{kept.map((k) => card({ key: k.id, name: k.name, about: k.theme.font ?? "", theme: k.theme }, (admin || k.by === me) && <button type="button" className="ls-x" aria-label={`${t("Remove")} ${k.name}`} onClick={() => drop(k.id)}>×</button>))}</div>}
    <div className="ls-keep"><input value={name} placeholder={t("Name of this look")} aria-label={t("Name of this look")} onChange={(x) => setName(x.target.value)} /><button type="button" className="btn-s" disabled={!name.trim()} onClick={keep}>{t("Keep for other apps")}</button></div>
  </>;
}

/** The pages themselves in a frame of the size of a screen, told the look being made. */
function Preview({ layers, before, pages, frame }: { layers: Theme[]; before: Theme[]; pages: LookPage[]; frame: string }) {
  const [old, setOld] = useState(false);
  const [page, setPage] = useState(pages[0]?.value ?? "");
  const [size, setSize] = useState<(typeof SCREENS)[number]["key"]>("computer");
  const box = useRef<HTMLDivElement>(null), fr = useRef<HTMLIFrameElement>(null);
  const [room, setRoom] = useState({ w: 0, h: 0 });
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    const o = new ResizeObserver(() => setRoom({ w: el.clientWidth, h: el.clientHeight }));
    o.observe(el);
    return () => o.disconnect();
  }, []);
  const made = JSON.stringify(layers), was = JSON.stringify(before), same = made === was, now = old ? was : made;
  useEffect(() => setOld(false), [made]); // a change shows what is being made again
  const tell = useCallback(() => fr.current?.contentWindow?.postMessage({ cmLook: JSON.parse(now) }, location.origin), [now]);
  useEffect(() => { // when the page in the frame is ready it asks, and it is told of every change
    tell();
    const f = (e: MessageEvent) => { if (e.origin === location.origin && e.source === fr.current?.contentWindow && e.data?.cmLookPlease) tell(); };
    window.addEventListener("message", f);
    return () => window.removeEventListener("message", f);
  }, [tell]);
  const s = SCREENS.find((x) => x.key === size)!, k = room.w ? Math.min(1, room.w / s.w, size === "computer" ? 1 : room.h / s.h) : 0;
  const h = size === "computer" && k ? Math.max(s.h, room.h / k) : s.h; // a wide page takes all the height there is
  const here = pages.some((x) => x.value === page) ? page : pages[0]?.value, tabs = pages.filter((x) => x.tab);
  return (
    <section className="ls-pv" aria-label={t("Preview")}>
      <div className="ls-bar">{tabs.length > 0 && <div className="ls-pages" role="group" aria-label={t("Page shown")}>{tabs.map((x) => <button key={x.value} type="button" aria-pressed={x.value === here} className={x.value === here ? "on" : ""} onClick={() => setPage(x.value)}>{x.tab}</button>)}</div>}
        {pages.length > tabs.length && <div className="ls-page"><Dropdown a={{ "aria-label": t("Page shown") }} placeholder={t("Other pages")} value={tabs.some((x) => x.value === here) ? undefined : here} options={pages.filter((x) => !x.tab)} onChange={(v) => v && setPage(v)} /></div>}
        <span className="fb-sp" />
        <div className="ls-n" role="group" aria-label={t("Compare")}>{([[true, "Before"], [false, "Now"]] as const).map(([k, l]) => <button key={l} type="button" disabled={same} aria-pressed={old === k} className={old === k ? "on" : ""} onClick={() => setOld(k)}>{t(l)}</button>)}</div>
        <div className="ls-n" role="group" aria-label={t("Screen")}>{SCREENS.map((x) => <button key={x.key} type="button" aria-pressed={x.key === size} className={x.key === size ? "on" : ""} onClick={() => setSize(x.key)}>{t(x.label)}</button>)}</div></div>
      <div className="ls-room" ref={box}>{k > 0 && here && <div className={"ls-scr ls-" + size} style={{ width: s.w * k, height: h * k }}>
        <iframe key={here + frame} ref={fr} name={frame} title={t("Preview")} src={pageOf(here)} style={{ width: s.w, height: h, transform: `scale(${k})` }} /></div>}</div>
    </section>
  );
}
