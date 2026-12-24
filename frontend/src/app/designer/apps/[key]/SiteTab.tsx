"use client";
// The site of the app on the web: its words, pages, menu, accounts, contact
// and look, its own address, and beside it all the site itself as it is now.
import { useCallback, useEffect, useRef, useState } from "react";
import { TemplateGallery } from "@/components/blocks/Mini";
import { Err, Field } from "@/components/ui";
import { api, fetchBlob, type Screen } from "@/lib/api";
import { tx } from "@/lib/app";
import { checkText, move, part, withPart } from "@/lib/appdraft";
import { learn } from "@/lib/href";
import { t } from "@/lib/i18n";
import type { FileAnswer } from "@/lib/publicfile";
import { qrPath } from "@/lib/qr";
import { say } from "@/lib/say";
import { newSite, type SiteAccounts, siteDomains, type SiteDomain, type SiteMenu, siteMenu, siteOfDraft, type SiteSettings, typedHost } from "@/lib/site";
import { makePages, type PageMade } from "@/lib/sitepages";
import { withTenant } from "@/lib/tenant";
import { has, useSession } from "@/lib/useSession";
import { date, dt } from "@lowcode/core/format";
import { slugKey } from "@lowcode/core/keys";
import type { Text } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";
import { over } from "@lowcode/look/design";
import { LookStudio } from "@lowcode/look/LookStudio";
import { useTheme, type Theme } from "@lowcode/look/theme";
import Dropdown from "@lowcode/ui/Dropdown";
import Modal from "@lowcode/ui/Modal";
import { Toggle } from "@lowcode/ui/Toggle";
import { useDialog } from "@lowcode/ui/useDialog";
import { frameOf } from "./frame";
import type { Shared } from "./page";

/** A page was made or filled: the preview reads the pages again. */
const PAGES = "cm-site-pages";
/** The site as the preview gets it, with the ids of what stands on it: its addresses hold them. */
function draftSite({ d, c, screens, procs, nameOf }: Pick<Shared, "d" | "c" | "screens" | "procs" | "nameOf">) {
  const x = siteOfDraft(d.key, c, screens, nameOf), of = (all: { key: string; id?: string }[]) => Object.fromEntries(all.flatMap((y) => (y.id ? [[y.key, y.id]] : [])));
  return { ...x, site: { ...x.site, appId: d.id, ids: { app: of([d]), screen: of([...Object.values(x.pages), ...(x.site.home ? [x.site.home] : [])]), process: of(procs.filter((p) => c.parts?.some((y) => y.public && y.process === p.key))) } } };
}
/** Answers the preview, in whichever tab it stands: the site as the draft has it now. */
export function SiteAnswers({ d, c, screens, procs, nameOf }: Shared) {
  const asked = useRef(new Set<Window>()), now = useRef({ d, c, screens, procs, nameOf });
  now.current = { ...now.current, d, c, procs, nameOf };
  const tell = useCallback(() => asked.current.forEach((w) => { try { w.postMessage({ cmSite: draftSite(now.current) }, location.origin); } catch { asked.current.delete(w); } }), []);
  // a page may have been changed in its own editor meanwhile
  const fresh = useCallback(() => api.get<Screen[]>("/api/screens").then((x) => { now.current.screens = x; }).catch(() => {}).then(tell), [tell]);
  useEffect(() => {
    const f = (e: MessageEvent) => { if (e.origin !== location.origin || !e.source) return;
      const w = e.source as Window, file = e.data?.cmSiteFilePlease;
      if (typeof file === "string") fetchBlob(`/api/files/${encodeURIComponent(file)}?preview=1`).catch(() => undefined).then((blob) => w.postMessage({ cmSiteFile: file, blob } satisfies FileAnswer, location.origin));
      if (e.data?.cmSitePlease) { asked.current.add(w); void fresh(); } };
    window.addEventListener("message", f); window.addEventListener("focus", fresh); window.addEventListener(PAGES, fresh);
    return () => { window.removeEventListener("message", f); window.removeEventListener("focus", fresh); window.removeEventListener(PAGES, fresh); };
  }, [fresh]);
  useEffect(tell, [c, tell]);
  return null;
}

const PARTS = [["words", "Contents"], ["look", "Look"], ["address", "Own address"]] as const;
const ACCOUNTS: [SiteAccounts, string, string][] = [
  ["none", "No accounts", "Everybody sends without one and follows the request with its code."],
  ["offered", "Whoever wants one", "Sending works without an account. With one a person finds all requests in one place."],
  ["needed", "Everybody needs one", "People sign in before they fill in a form."]];
const KINDS: [SiteMenu["kind"], string][] = [["home", "First page"], ["page", "Page"], ["services", "All services"], ["service", "One service"], ["track", "Follow a request"], ["news", "News"], ["data", "Open data"], ["link", "Link"]];

export function SiteTab(s: Shared) {
  const { d, c, edit, readOnly } = s, [at, setAt] = useState<(typeof PARTS)[number][0]>("words"), [path, setPath] = useState("");
  const site = c.site ?? newSite(c), set = useCallback((x: Partial<SiteSettings>) => edit((n) => ({ ...n, site: { ...(n.site ?? newSite(n)), ...x } })), [edit]);
  const services = (c.parts ?? []).filter((p) => p.public);
  if (!site.on) return <section className="card sb-off"><h3>{t("A site for the public")}</h3>
    <p>{t("The app gets pages of its own on the web, where anybody reads about it, sends a request and follows it. It does not look like the pages officials work in.")}</p>
    <p className="muted">{services.length ? `${t("Services that will stand on it")}: ${services.map((p) => tx(p.public!.title) || s.nameOf(p.process)).join(", ")}` : t("No micro app takes requests from the public yet. You can open that in the tab Micro apps.")}</p>
    {!readOnly && <button className="btn" onClick={() => set({ on: true })}>{t(c.site ? "Switch the site on again" : "Make the site")}</button>}</section>;
  return <>
    <div className="sb-top"><div className="seg">{PARTS.map(([k, l]) => <button key={k} type="button" aria-pressed={k === at} className={k === at ? "on" : ""} onClick={() => setAt(k)}>{t(l)}</button>)}</div>
      <Address app={d.key} live={!!d.live} />
      <Toggle label={t("Site is on")} on={site.on} disabled={readOnly} set={(on) => set({ on })} /></div>
    {d.checks.some((x) => x.tab === "site") && <ul className="ap-checks">{d.checks.filter((x) => x.tab === "site").map((x, i) => <li key={i} className={x.level}><span>{checkText(x)}</span></li>)}</ul>}
    {at === "look" ? <SiteLook {...s} site={site} set={set} /> : at === "address" ? <Domains app={d.key} live={!!d.live} /> : <div className="sb-2"><Words {...s} site={site} set={set} show={setPath} /><Preview app={d.key} frame={frameOf(d)} path={path} /></div>}
  </>;
}
type Part = Shared & { site: SiteSettings; set: (x: Partial<SiteSettings>) => void };

/** Where the site stands, to copy, and as a code for the phone. */
function Address({ app, live }: { app: string; live: boolean }) {
  const [copied, setCopied] = useState(false), [qr, setQr] = useState(false), at = withTenant(`/site/${app}`), url = location.origin + at, code = qr ? qrPath(url) : null;
  return <div className="sb-at"><a className="link mono" href={at} target="_blank" rel="noreferrer">{url}</a><button type="button" className="btn-s" onClick={() => navigator.clipboard?.writeText(url).then(() => setCopied(true)).catch(() => {})}>{t(copied ? "Copied" : "Copy")}</button>
    <button type="button" className="btn-s" aria-expanded={qr} onClick={() => setQr(!qr)}>{t("Code to scan")}</button>{!live && <span className="small muted">{t("It opens for everybody once the app is published.")}</span>}
    {code && <div className="sb-qr"><svg viewBox={`-4 -4 ${code.size + 8} ${code.size + 8}`} role="img" aria-label={t("Code to scan")}><rect x={-4} y={-4} width={code.size + 8} height={code.size + 8} fill="#fff" /><path d={code.d} fill="#000" /></svg></div>}</div>;
}

/** A text in both languages; the second one only when asked for. */
function Both({ label, v, set, off, long, hint }: { label: string; v?: Text; set: (x: Text) => void; off: boolean; long?: boolean; hint?: string }) {
  const [en, setEn] = useState(!!part(v, "en")), T = long ? "textarea" : "input";
  return <div className="sb-both"><Field label={label} hint={hint}><T {...(long ? { rows: 3 } : {})} disabled={off} value={part(v, "th")} onChange={(x: React.ChangeEvent<HTMLInputElement & HTMLTextAreaElement>) => set(withPart(v, "th", x.target.value))} /></Field>
    {en ? <Field label={`${label} (English)`}><T {...(long ? { rows: 3 } : {})} disabled={off} value={part(v, "en")} onChange={(x: React.ChangeEvent<HTMLInputElement & HTMLTextAreaElement>) => set(withPart(v, "en", x.target.value))} /></Field> : !off && <button type="button" className="link small" onClick={() => setEn(true)}>{t("Add it in English")}</button>}</div>;
}

/** Rows to drag by their handle, or to move with the arrow keys on it. */
function Sorted<T>({ of, set, row, off, name }: { of: T[]; set: (x: T[]) => void; row: (x: T, i: number) => React.ReactNode; off: boolean; name: (x: T) => string }) {
  const [held, setHeld] = useState(-1), box = useRef<HTMLUListElement>(null);
  const to = (i: number, by: -1 | 1) => { if (i + by < 0 || i + by >= of.length) return; set(move(of, i, by)); requestAnimationFrame(() => box.current?.querySelectorAll<HTMLElement>(".sb-h")[i + by]?.focus()); };
  return <ul className="sb-l" ref={box}>{of.map((x, i) => <li key={i} className={i === held ? "held" : ""} onDragOver={(e) => { if (held < 0) return; e.preventDefault(); if (held !== i) { const n = [...of]; n.splice(i, 0, ...n.splice(held, 1)); set(n); setHeld(i); } }} onDrop={(e) => { e.preventDefault(); setHeld(-1); }}>
    <button type="button" className="sb-h" draggable={!off} disabled={off} aria-label={`${t("Move")}: ${name(x)}. ${t("Drag it, or use the arrow keys")}`} onDragStart={(e) => { e.dataTransfer.effectAllowed = "move"; e.dataTransfer.setData("text/plain", String(i)); setHeld(i); }} onDragEnd={() => setHeld(-1)}
      onKeyDown={(e) => { if (e.key === "ArrowUp" || e.key === "ArrowDown") { e.preventDefault(); to(i, e.key === "ArrowUp" ? -1 : 1); } }}><svg width="16" height="16" viewBox="0 0 16 16" fill="currentColor" aria-hidden>{[4, 8, 12].map((y) => <g key={y}><circle cx="6" cy={y} r="1.2" /><circle cx="10" cy={y} r="1.2" /></g>)}</svg></button>
    <div>{row(x, i)}</div>{!off && <button type="button" className="pk-x" aria-label={`${t("Remove")}: ${name(x)}`} onClick={() => set(of.filter((_, j) => j !== i))}>×</button>}</li>)}</ul>;
}

function Words({ d, c, readOnly: off, screens, nameOf, site, set, show }: Part & { show: (path: string) => void }) {
  const [made, setMade] = useState<Screen[]>([]), [e, setE] = useState<string>(), [name, setName] = useState<string>();
  const portals = [...screens.filter((x) => !made.some((m) => m.key === x.key)), ...made].filter((x) => x.kind === "portal"), pages = site.pages ?? [], menu = site.menu ?? [], services = (c.parts ?? []).filter((p) => p.public);
  const auto = siteMenu(siteOfDraft(d.key, c, portals, nameOf).site), contact = site.contact ?? {}, links = site.links ?? [];
  const edits = (key: string) => <a className="btn-s" href={withTenant(`/designer/screens/${key}`)} target="_blank" rel="noreferrer">{t("Edit the page")}</a>;
  /** An empty page of the screen designer that belongs to the site from now on. */
  const create = async (title: string) => {
    const key = slugKey(title, `page-${Math.random().toString(36).slice(2, 7)}`), full = portals.some((x) => x.key === key) ? `${key}-${Math.random().toString(36).slice(2, 5)}` : key;
    try { const x = await api.put<Screen>(`/api/screens/${full}`, { key: full, name: title, kind: "portal", layout: { rows: [] } }); learn("screen", full, x.id ?? ""); setMade([...made, { ...x, key: full, name: title, kind: "portal" } as Screen]); setE(undefined);
      set({ pages: [...pages, { key: full, title }] }); window.dispatchEvent(new Event(PAGES)); show(`/p/${full}`); setName(undefined);
    } catch (x) { setE((x as Error).message); }
  };
  const aim = (m: SiteMenu, i: number, x: Partial<SiteMenu>) => set({ menu: menu.map((y, j) => (j === i ? { ...m, ...x } : y)) });
  const goals = (k: SiteMenu["kind"]) => (k === "page" ? pages.map((p) => ({ value: p.key, label: tx(p.title) || p.key })) : k === "service" ? services.map((p) => ({ value: p.process, label: tx(p.public!.title) || nameOf(p.process) })) : null);
  return <div className="sb-col"><Err e={e} />
    <section className="card"><h3>{t("Name and first words")}</h3>
      <Both label={t("Name of the site")} v={site.title} set={(title) => set({ title })} off={off} />
      <Both label={t("In one or two sentences, what people can do here")} v={site.tagline} set={(tagline) => set({ tagline })} off={off} long /></section>
    <section className="card"><h3>{t("First page")}</h3>
      <div className="sb-pick"><label><input type="radio" name="sb-home" disabled={off} checked={!site.home} onChange={() => { set({ home: undefined }); show(""); }} /><span><b>{t("Made by itself")}</b>{t("From the name, the services, the news and the contact. It is always complete.")}</span></label>
        <label><input type="radio" name="sb-home" disabled={off || !portals.length} checked={!!site.home} onChange={() => { set({ home: portals[0]?.key }); show(""); }} /><span><b>{t("A page I made")}</b>{t("Put together from blocks in the page designer.")}</span></label></div>
      {site.home && <div className="sb-line"><Dropdown disabled={off} value={site.home} options={portals.map((x) => ({ value: x.key, label: x.name }))} onChange={(v) => { if (v) { set({ home: v }); show(""); } }} />{edits(site.home)}</div>}
      <Templates off={off} app={d.key} c={c} site={site} nameOf={nameOf} onError={setE} onMade={(x) => {
        const all = [x.home, ...x.pages]; setMade((m) => [...m.filter((y) => !all.some((z) => z.key === y.key)), ...all]);
        set({ home: x.home.key, pages: [...pages, ...x.pages.filter((p) => !pages.some((y) => y.key === p.key)).map((p) => ({ key: p.key, title: p.name }))], theme: { ...(site.theme?.logo ? { logo: site.theme.logo } : {}), ...(site.theme?.footer ? { footer: site.theme.footer } : {}), ...x.theme } });
        window.dispatchEvent(new Event(PAGES)); show("");
      }} /></section>
    <section className="card"><h3>{t("More pages")}</h3><p className="small muted">{t("About the office, questions and answers, rules: whatever people should read.")}</p>
      {pages.length > 0 && <Sorted of={pages} off={off} name={(p) => tx(p.title) || p.key} set={(x) => set({ pages: x })} row={(p, i) => <div className="sb-line"><input aria-label={t("Name of the page")} disabled={off} value={part(p.title, "th")} onFocus={() => show(`/p/${p.key}`)} onChange={(x) => set({ pages: pages.map((y, j) => (j === i ? { ...p, title: withPart(p.title, "th", x.target.value) } : y)) })} />
        <input aria-label={t("English name")} placeholder="English" disabled={off} value={part(p.title, "en")} onChange={(x) => set({ pages: pages.map((y, j) => (j === i ? { ...p, title: withPart(p.title, "en", x.target.value) } : y)) })} />{edits(p.key)}</div>} />}
      {!off && (name === undefined ? <div className="sb-line"><button type="button" className="btn-s" onClick={() => setName("")}>{t("New page")}</button>
        {portals.some((x) => !pages.some((p) => p.key === x.key)) && <Dropdown value="" placeholder="Take a page there is" options={portals.filter((x) => !pages.some((p) => p.key === x.key)).map((x) => ({ value: x.key, label: x.name }))} onChange={(v) => { if (v) { set({ pages: [...pages, { key: v, title: portals.find((x) => x.key === v)?.name ?? v }] }); show(`/p/${v}`); } }} />}</div>
        : <form className="sb-line" onSubmit={(x) => { x.preventDefault(); if (name.trim()) void create(name.trim()); }}><input autoFocus aria-label={t("Name of the page")} placeholder={t("Name of the page")} value={name} onChange={(x) => setName(x.target.value)} /><button className="btn-s" disabled={!name.trim()}>{t("Create")}</button><button type="button" className="link" onClick={() => setName(undefined)}>{t("Cancel")}</button></form>)}</section>
    <section className="card"><h3>{t("Menu")}</h3>
      {menu.length ? <><Sorted of={menu} off={off} name={(m) => tx(m.label) || m.kind} set={(x) => set({ menu: x })} row={(m, i) => <div className="sb-m">
        <Dropdown disabled={off} value={m.kind} options={KINDS.map(([value, l]) => ({ value, label: t(l) }))} onChange={(v) => v && aim(m, i, { kind: v, to: goals(v)?.[0]?.value })} />
        {goals(m.kind) ? <Dropdown disabled={off} placeholder="Choose what it opens" value={m.to} options={goals(m.kind)!} onChange={(v) => aim(m, i, { to: v })} /> : m.kind === "link" && <input type="url" aria-label={t("Address")} placeholder="https://" disabled={off} value={m.to ?? ""} onChange={(x) => aim(m, i, { to: x.target.value })} />}
        <input aria-label={t("Name")} placeholder={tx(siteMenu({ menu: [{ ...m, label: "" }, { kind: "home", label: "-" }], pages, services: [], news: [], data: false })[0]?.label) || t("Name")} disabled={off} value={part(m.label, "th")} onChange={(x) => aim(m, i, { label: withPart(m.label, "th", x.target.value) })} />
        <input aria-label={t("English name")} placeholder="English" disabled={off} value={part(m.label, "en")} onChange={(x) => aim(m, i, { label: withPart(m.label, "en", x.target.value) })} /></div>} />
        {!off && <div className="sb-line"><button type="button" className="btn-s" onClick={() => set({ menu: [...menu, { kind: "page", label: "", to: pages[0]?.key }] })}>{t("Add an entry")}</button><button type="button" className="link" onClick={() => set({ menu: undefined })}>{t("Let it be made by itself")}</button></div>}</>
        : <><p>{t("Made by itself")}: {auto.map((m) => tx(m.label)).join(", ")}</p>{!off && <button type="button" className="btn-s" onClick={() => set({ menu: auto })}>{t("Arrange it myself")}</button>}</>}</section>
    <section className="card"><h3>{t("Accounts for visitors")}</h3><div className="sb-pick">{ACCOUNTS.map(([k, l, about]) => <label key={k}><input type="radio" name="sb-acc" disabled={off} checked={site.accounts === k} onChange={() => set({ accounts: k })} /><span><b>{t(l)}</b>{t(about)}</span></label>)}</div></section>
    <section className="card"><h3>{t("Contact")}</h3>
      <div className="row2"><Field label={t("Phone")}><input disabled={off} value={contact.phone ?? ""} onChange={(x) => set({ contact: { ...contact, phone: x.target.value || undefined } })} /></Field><Field label={t("E-mail")}><input type="email" disabled={off} value={contact.email ?? ""} onChange={(x) => set({ contact: { ...contact, email: x.target.value || undefined } })} /></Field></div>
      <Both label={t("Address")} v={contact.address} set={(address) => set({ contact: { ...contact, address } })} off={off} long /><Both label={t("Opening hours")} v={contact.hours} set={(hours) => set({ contact: { ...contact, hours } })} off={off} /></section>
    <section className="card"><h3>{t("At the foot")}</h3>
      {links.length > 0 && <Sorted of={links} off={off} name={(l) => tx(l.label) || l.url} set={(x) => set({ links: x })} row={(l, i) => <div className="sb-line"><input aria-label={t("Name")} placeholder={t("Name")} disabled={off} value={part(l.label, "th")} onChange={(x) => set({ links: links.map((y, j) => (j === i ? { ...l, label: withPart(l.label, "th", x.target.value) } : y)) })} /><input type="url" aria-label={t("Address")} placeholder="https://" disabled={off} value={l.url} onChange={(x) => set({ links: links.map((y, j) => (j === i ? { ...l, url: x.target.value } : y)) })} /></div>} />}
      {!off && <button type="button" className="btn-s" onClick={() => set({ links: [...links, { label: "", url: "https://" }] })}>{t("Add a link")}</button>}
      <div className="mt"><Toggle label={t("Show the way in for officials")} on={!!site.staff} disabled={off} set={(staff) => set({ staff })} /></div></section>
  </div>;
}

/** First pages that are filled already, each with its own composition and look, to go on from. */
function Templates({ off, app, c, site, nameOf, onMade, onError }: { off: boolean; app: string; c: Shared["c"]; site: SiteSettings; nameOf: (k: string) => string; onMade: (x: PageMade) => void; onError: (e?: string) => void }) {
  const [open, setOpen] = useState(false), [busy, setBusy] = useState(""), dlg = useDialog();
  const known = (c.parts ?? []).filter((p) => p.public).map((p) => ({ process: p.process, title: tx(p.public!.title) ? p.public!.title : nameOf(p.process) }));
  const take = async (key: string) => {
    if ((site.home || site.theme) && !(await dlg.confirm(t("Take this template? What you wrote yourself stays where the new page has a place for it; the look changes."), { ok: t("Take it") }))) return;
    setBusy(key); onError(undefined);
    try {
      // as they are now: the page may be open in its editor in another tab
      const now = (await api.get<Screen[]>("/api/screens")).filter((x) => x.kind === "portal"), own = `${app}-site`, mine = now.find((x) => x.key === own), from = now.find((x) => x.key === site.home);
      // a page made elsewhere may be in use elsewhere: its words are taken over, the page itself is left alone
      const old = mine ?? (from && { key: own, name: from.name, kind: from.kind, layout: from.layout });
      const x = makePages(key, { key: app, name: tx(site.title) ? site.title : c.name, intro: site.tagline }, { for: "site", services: known, old: old ?? null });
      const more = x.pages.filter((p) => !now.some((y) => y.key === p.key)); // a second page somebody worked on is left as it is
      for (const p of [x.home, ...more]) learn("screen", p.key, (await api.put<Screen>(`/api/screens/${encodeURIComponent(p.key)}`, p)).id ?? "");
      onMade(x); setOpen(false);
    } catch (x) { onError((x as Error).message); }
    setBusy("");
  };
  if (off) return null;
  return <div className="mt"><button type="button" className="btn-s" aria-expanded={open} onClick={() => setOpen(!open)}>{t("Make one from a template")}</button>
    {open && <Modal title={t("Make one from a template")} onClose={() => setOpen(false)}><TemplateGallery use="site" look app={{ key: app, name: tx(site.title) ? site.title : c.name, intro: site.tagline }} services={known.map((x) => ({ process: x.process, title: tx(x.title) }))} busy={!!busy} onPick={(x) => void take(x.key)} /></Modal>}{dlg.node}</div>;
}

const SCREENS = { computer: [1366, 820], phone: [390, 780] } as const;
function Preview({ app, frame, path }: { app: string; frame: string; path: string }) {
  const [on, setOn] = useState<keyof typeof SCREENS>("computer"), box = useRef<HTMLDivElement>(null), [w, setW] = useState(600), [W, least] = SCREENS[on], k = Math.min(1, w / W);
  // as much of the page as the window has room for
  const tall = Math.round(Math.max(least * k, Math.min(window.innerHeight - 160, 820))), H = Math.round(tall / k);
  useEffect(() => { if (!box.current) return; const o = new ResizeObserver(([x]) => setW(x.contentRect.width)); o.observe(box.current); return () => o.disconnect(); }, []);
  return <div className="sb-pv"><div className="seg">{([["computer", "Computer"], ["phone", "Phone"]] as const).map(([x, l]) => <button key={x} type="button" aria-pressed={x === on} className={x === on ? "on" : ""} onClick={() => setOn(x)}>{t(l)}</button>)}</div>
    <div ref={box} className="sb-box" style={{ height: tall }}><iframe name={frame} title={t("Preview of the site")} src={withTenant(`/site/${app}${path}`)} style={{ width: W, height: H, transform: `scale(${k})`, left: Math.max(0, (w - W * k) / 2) }} /></div></div>;
}

function SiteLook({ d, c, readOnly, site, set }: Part) {
  const { now: _n, portal: _p, ...org } = useTheme(), me = useSession(), [e, setE] = useState<string>(), at = `/site/${d.key}`;
  return <><Err e={e} /><p className="small muted">{t("It begins with the look of the app. What you change here counts only on the site.")}</p>
    <LookStudio value={site.theme ?? {}} base={over(over(org, { header: "#ffffff" }), c.theme)} under={[{ header: "#ffffff" }, c.theme ?? {}]} frame={frameOf(d)} footer readOnly={readOnly} me={me?.id} admin={has(me, "cm:admin")} onError={setE}
      pages={[{ value: at, label: t("First page"), tab: t("First page") }, { value: `${at}/services`, label: t("Services"), tab: t("Services") }, { value: `${at}/me`, label: t("My requests"), tab: t("My requests") }, { value: `${at}/track`, label: t("Follow a request") }]}
      onChange={(x: Theme) => set({ theme: Object.keys(x).length ? x : undefined })} /></>;
}

/** The domains of the site: the record that proves one, and how it stands. */
function Domains({ app, live }: { app: string; live: boolean }) {
  const me = useSession(), may = has(me, "cm:admin"), { data, error, reload } = useLoad(async () => (may ? siteDomains.all(app) : []), [app, may]), [host, setHost] = useState(""), [e, setE] = useState<string>(), [busy, setBusy] = useState(""), dlg = useDialog();
  const run = (k: string, p: Promise<unknown>) => { setBusy(k); setE(undefined); return p.then(() => { reload(); return true; }).catch((x) => { setE(say(x.message)); return false; }).finally(() => setBusy("")); };
  if (!may) return <section className="card"><h3>{t("An address of its own")}</h3><p>{t("An administrator of the organisation can put the site on a web address of its own.")}</p></section>;
  return <div className="sb-col">{dlg.node}<Err e={e ?? error} />
    <section className="card"><h3>{t("An address of its own")}</h3><p>{t("The site can stand on an address that belongs to your office, such as fund.example.go.th. The address above goes on working.")}</p>
      <form className="sb-line" onSubmit={(x) => { x.preventDefault(); const h = typedHost(host); if (!h) { setE(t("Write only the address, such as fund.example.go.th")); return; } void run("+", siteDomains.add(app, h)).then((ok) => { if (ok) setHost(""); }); }}><input className="mono" aria-label={t("Web address")} placeholder="fund.example.go.th" autoCapitalize="none" spellCheck={false} value={host} onChange={(x) => setHost(x.target.value)} /><button className="btn" disabled={!host.trim() || !!busy}>{t("Add")}</button></form></section>
    {data?.map((x) => <section className="card" key={x.host}><div className="sb-dh"><h3 className="mono">{x.host}</h3><span className={"tag " + (x.state === "proven" ? "green" : x.state === "lost" ? "red" : "")}>{t(x.state === "proven" ? "In use" : x.state === "lost" ? "Proof is gone" : "Waiting for the proof")}</span></div>
      <p>{x.state === "proven" ? t(live ? "The site stands on this address." : "The address is yours. The site opens there once the app is published.") : x.state === "lost" ? <>{t("The record below was there and is gone. Put it back.")} {x.off && <>{t("Otherwise the site leaves this address on")} <b>{date(x.off)}</b></>}</> : t("Give these two records to whoever looks after the names of your office. It can take some hours until they are seen.")}</p>
      <table className="tbl sb-dns"><thead><tr><th>{t("Kind")}</th><th>{t("Name")}</th><th>{t("Value")}</th><th /></tr></thead><tbody><Rec kind="TXT" name={x.name} value={x.value} why={t("Proves that the address is yours")} /><Rec kind="CNAME" name={x.host} value={location.hostname} why={t("Leads visitors here")} /></tbody></table>
      {x.state !== "proven" && <p className="small muted">{t("The address also needs a certificate, so that it opens with https. Ask whoever runs this system.")}</p>}
      <div className="sb-line"><button type="button" className="btn-s" disabled={!!busy} onClick={() => void run(x.host, siteDomains.check(app, x.host))}>{t(busy === x.host ? "Looking…" : "Look now")}</button>{x.checked && <span className="small muted">{t("Last looked")} {dt(x.checked)}</span>}
        <button type="button" className="btn-s danger" disabled={!!busy} onClick={async () => { if (await dlg.confirm(`${t("Take this address off the site?")} ${x.host}`, { ok: t("Take it off"), danger: true })) void run(x.host, siteDomains.drop(app, x.host)); }}>{t("Take it off")}</button></div></section>)}
  </div>;
}
const Rec = ({ kind, name, value, why }: { kind: string; name: string; value: string; why: string }) => { const [c, set] = useState(""), copy = (x: string) => navigator.clipboard?.writeText(x).then(() => set(x)).catch(() => {});
  return <tr><td><b>{kind}</b><div className="small muted">{why}</div></td><td className="mono"><button type="button" className="link" title={t("Copy")} onClick={() => copy(name)}>{name}</button></td><td className="mono"><button type="button" className="link" title={t("Copy")} onClick={() => copy(value)}>{value}</button></td><td className="small" role="status">{c && t("Copied")}</td></tr>; };
