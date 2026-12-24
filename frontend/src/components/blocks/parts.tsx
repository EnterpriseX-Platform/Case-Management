"use client";
// Small things several blocks are made of.
import { useId, useMemo, useRef, useState } from "react";
import Link from "@/components/TLink";
import RoundLine from "@/components/RoundLine";
import { useRouter } from "@/lib/nav";
import { t } from "@/lib/i18n";
import type { FileRef, PageButton, Widget } from "@/lib/api";
import { linkable } from "@lowcode/ui/markup";
import UiIcon, { ICONS } from "@lowcode/ui/Icon";
import { leadsTo, useAround, usePicture, type Service } from "./around";
import { SERVICE_ICONS } from "./icons";
import Words, { say, useEdit } from "./Words";

/** A picture for a service: one of our service pictures, or one of the menu. */
export function ServiceIcon({ name, size = 32 }: { name?: string; size?: number }) {
  const x = SERVICE_ICONS[name ?? ""] ?? (name && ICONS.includes(name) ? undefined : SERVICE_ICONS.request);
  return x ? <svg className="svi" viewBox="0 0 32 32" width={size} height={size} aria-hidden focusable="false"><path className="svi-f" d={x.f} /><path className="svi-d" d={x.d} /></svg> : <UiIcon name={name!} size={size} />;
}

export function Photo({ file, alt, className }: { file?: FileRef; alt?: string; className?: string }) {
  const url = usePicture(file);
  return url ? <img className={className} src={url} alt={alt ?? ""} /> : <span className={"pb-wait " + (className ?? "")} aria-hidden />;
}

/** A link, or while the page is being written only its words. */
export function Go({ url, className, children, ...rest }: { url?: string; className?: string; children: React.ReactNode } & Omit<React.HTMLAttributes<HTMLElement>, "className">) {
  if (useEdit() || !url || !linkable(url)) return <span className={className} {...rest}>{children}</span>;
  return url.startsWith("/") ? <Link href={url} className={className} {...rest}>{children}</Link>
    : <a href={url} className={className} {...rest} {...(/^https?:/i.test(url) ? { target: "_blank", rel: "noopener noreferrer" } : {})}>{children}</a>;
}

/** Whether people see a button of the block: one with words that leads somewhere. */
export const hasButtons = (w: Widget, outside: boolean) => (w.buttons ?? []).some((b) => leadsTo(b, outside) && say(b, "title"));

/** The buttons of a block: the first is the main one, unless they are quiet. One that leads nowhere is seen only by who writes the page. */
export function Buttons({ w, quiet }: { w: Widget; quiet?: boolean }) {
  const { outside } = useAround(), e = useEdit();
  const all = (w.buttons ?? []).map((b, i) => ({ b, i, url: leadsTo(b, outside) })).filter((x) => e || (x.url && say(x.b, "title")));
  if (!all.length) return null;
  return <div className="pb-bt">{all.map(({ b, i, url }) => <Go key={i} url={url} className={(i || quiet ? "btn-o" : "btn") + (e && !url ? " nowhere" : "")}><Words of={b} k="title" at={{ list: "buttons", i }} ph="Text of the button" /></Go>)}</div>;
}

/** Heading and lead of a section. */
export function Lead({ w, ph = "Heading" }: { w: Widget; ph?: string }) {
  const e = useEdit(), title = !!e || !!say(w, "title"), text = !!e || !!say(w, "text");
  if (!title && !text) return null;
  return <header className="pb-l">{title && <h2><Words of={w} k="title" ph={ph} /></h2>}{text && <p><Words of={w} k="text" ph="In short (may stay empty)" /></p>}</header>;
}

export const serviceMeta = (s: Service) => (s.round || s.days ? <span className="sv-m">{s.round && <RoundLine s={s.round} />}{!!s.days && <span>{t("Done within")} {s.days} {t("working days")}</span>}</span> : null);

const norm = (x: string) => x.toLowerCase().replace(/\s+/g, " ").trim();
/** Services whose name or description has every word asked for, names first. */
export function findServices(all: Service[], q: string): Service[] {
  const ws = norm(q).split(" ").filter(Boolean), inn = (x: string) => ws.every((w) => norm(x).includes(w));
  return ws.length ? [...all.filter((s) => inn(s.title)), ...all.filter((s) => !inn(s.title) && inn(`${s.title} ${s.about ?? ""}`))] : [];
}

/** Finds a service while one types: arrows and Enter, or a press. */
export function ServiceSearch({ label }: { label?: string }) {
  const { services, outside } = useAround(), r = useRouter(), e = useEdit(), id = useId();
  const [q, setQ] = useState(""), [at, setAt] = useState(-1), [open, setOpen] = useState(false), box = useRef<HTMLDivElement>(null);
  const hits = useMemo(() => findServices(services ?? [], q).slice(0, 7), [services, q]), shown = open && !!q.trim();
  const go = (s?: Service) => { if (s) r.push(s.href); };
  return <div className="ss" ref={box} role="search" onBlur={(x) => { if (!box.current?.contains(x.relatedTarget as Node)) setOpen(false); }}>
    <div className="ss-f" inert={!!e}><UiIcon name="search" size={22} />
      <input type="search" role="combobox" autoComplete="off" aria-expanded={shown} aria-controls={id} aria-autocomplete="list" aria-activedescendant={shown && at >= 0 ? `${id}-${at}` : undefined} aria-label={label ?? t("Search services")} placeholder={t("What do you need to do?")} value={q}
        onChange={(x) => { setQ(x.target.value); setAt(-1); setOpen(true); }} onFocus={() => setOpen(true)}
        onKeyDown={(x) => { if (x.nativeEvent.isComposing) return; if (x.key === "ArrowDown" || x.key === "ArrowUp") { x.preventDefault(); setOpen(true); setAt((n) => (hits.length ? (n + (x.key === "ArrowDown" ? 1 : hits.length + (n < 0 ? 1 : 0) - 1)) % hits.length : -1)); } else if (x.key === "Enter") go(hits[Math.max(0, at)]); else if (x.key === "Escape") { if (shown) x.preventDefault(); setOpen(false); } }} />
      <button type="button" className="btn" onClick={() => (hits.length ? go(hits[Math.max(0, at)]) : r.push(leadsTo({ to: "services" }, outside)!))}>{t("Search")}</button></div>
    <div className="ss-p" hidden={!shown}><ul id={id} role="listbox" aria-label={t("Services")}>{hits.map((s, i) => <li key={s.key} id={`${id}-${i}`} role="option" aria-selected={i === at} onPointerDown={(x) => x.preventDefault()} onClick={() => go(s)} onMouseEnter={() => setAt(i)}><b>{s.title}</b>{s.about && <span>{s.about}</span>}</li>)}</ul>
      {!hits.length && <p role="status">{t("No service fits these words")} <Link href={leadsTo({ to: "services" }, outside)!}>{t("See all services")}</Link></p>}</div>
  </div>;
}
