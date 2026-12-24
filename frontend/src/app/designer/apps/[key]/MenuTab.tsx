"use client";
import { AppHome, AppMenu, tx } from "@/lib/app";
import { move, part, withPart } from "@/lib/appdraft";
import { t } from "@/lib/i18n";
import Dropdown from "@lowcode/ui/Dropdown";
import { Field } from "@/components/ui";
import Icon, { USUAL as ICON_OF } from "@lowcode/ui/Icon";
import IconPick from "@lowcode/ui/IconPick";
import { ListsCard, PeriodCard } from "./ListsCard";
import { api } from "@/lib/api";
import { type Plans } from "@/lib/activities";
import { useLoad } from "@lowcode/core/useLoad";
import type { Shared } from "./page";

const KINDS: { value: AppMenu["kind"]; label: string; th: string; en: string }[] = [
  { value: "home", label: "First page", th: "หน้าแรก", en: "Home" }, { value: "work", label: "My work", th: "งานของฉัน", en: "My work" },
  { value: "cases", label: "The list of cases", th: "เรื่องทั้งหมด", en: "All cases" }, { value: "list", label: "A saved list", th: "", en: "" }, { value: "new", label: "Open a new case", th: "", en: "" },
  { value: "dashboard", label: "Dashboard", th: "", en: "" }, { value: "report", label: "Report", th: "", en: "" }, { value: "page", label: "Page", th: "", en: "" }, { value: "documents", label: "Documents of cases", th: "เอกสาร", en: "Documents" }, { value: "calendar", label: "Calendar of activities", th: "ปฏิทินกิจกรรม", en: "Calendar" }, { value: "link", label: "Link", th: "", en: "" },
];

export function MenuTab(s: Shared) {
  const { c, edit, readOnly, screens, dashboards, reports, nameOf } = s;
  const { data: calendars } = useLoad(() => api.get<Plans>("/api/calendars").then((x) => x.calendars).catch(() => []));
  const menu = c.menu ?? [], homes = c.homes ?? [], lists = c.lists ?? [];
  const roles = (c.roles ?? []).map((r) => ({ value: r.key, label: tx(r.name) || r.key }));
  const portals = screens.filter((x) => x.kind === "portal");
  const targets = (kind: string) => (kind === "new" ? (c.parts ?? []).map((p) => ({ value: p.process, label: nameOf(p.process) }))
    : kind === "dashboard" ? dashboards.map((x) => ({ value: x.key ?? x.id, label: x.name })) : kind === "report" ? reports.filter((x) => x.kind !== "document" || x.live).map((x) => ({ value: x.key ?? x.id, label: x.name })) : kind === "page" ? portals.map((x) => ({ value: x.key, label: x.name })) : kind === "list" ? lists.map((x) => ({ value: x.id!, label: x.name })) : []);
  // the number beside an entry: what waits for the person, or how many cases a list has
  const counts = (m: AppMenu) => [{ value: "none", label: t("No number") }, { value: "work", label: t("Work waiting for the person") }, ...(m.kind === "list" ? [{ value: "own", label: t("The cases of this list") }] : []), ...lists.filter((x) => m.kind !== "list" || x.id !== m.ref).map((x) => ({ value: x.id!, label: `${t("Cases in")} “${x.name}”` }))];
  const usualCount = (m: AppMenu) => (m.kind === "work" ? "work" : "none");
  const set = (i: number, x: Partial<AppMenu>) => edit({ ...c, menu: menu.map((m, j) => (j === i ? { ...m, ...x } : m)) });
  const kind = (i: number, k: AppMenu["kind"]) => { const d = KINDS.find((x) => x.value === k)!; set(i, { kind: k, ref: undefined, label: tx(menu[i].label) ? menu[i].label : { th: d.th, en: d.en } }); };
  const aim = (i: number, ref: string) => { const m = menu[i], l = targets(m.kind).find((x) => x.value === ref)?.label ?? ""; set(i, { ref: ref || undefined, label: tx(m.label) ? m.label : m.kind === "new" ? { th: `สร้าง${l}`, en: `New: ${l}` } : l }); };
  const add = () => { let n = menu.length + 1; while (menu.some((m) => m.key === `m${n}`)) n++; edit({ ...c, menu: [...menu, { key: `m${n}`, label: "", kind: "page" }] }); };
  const setHome = (i: number, x: Partial<AppHome>) => edit({ ...c, homes: homes.map((h, j) => (j === i ? { ...h, ...x } : h)) });
  const to = (k: string, ref: string | undefined, on: (v: string) => void) => (k === "link"
    ? <input type="url" aria-label={t("Address")} placeholder="https://" disabled={readOnly} value={ref ?? ""} onChange={(x) => on(x.target.value)} />
    : k === "calendar" ? <Dropdown disabled={readOnly} value={ref || "own"} options={[{ value: "own", label: t("The calendars of this app") }, ...(calendars ?? []).map((x) => ({ value: x.id, label: x.name }))]} onChange={(v) => on(!v || v === "own" ? "" : v)} />
    : ["new", "dashboard", "report", "page", "list"].includes(k) ? <Dropdown disabled={readOnly} placeholder="Choose what it opens" value={ref} options={targets(k)} onChange={on} /> : null);
  return (<>
    <section className="card">
      <div className="row2">
        <Field label={`${t("Name of the app")} (ไทย)`}><input disabled={readOnly} value={part(c.name, "th")} onChange={(x) => edit({ ...c, name: withPart(c.name, "th", x.target.value) })} /></Field>
        <Field label={`${t("Name of the app")} (English)`}><input disabled={readOnly} value={part(c.name, "en")} onChange={(x) => edit({ ...c, name: withPart(c.name, "en", x.target.value) })} /></Field>
        {(["th", "en"] as const).map((l) => <Field key={l} label={`${t("Short name, for the bar at the top")} (${l === "th" ? "ไทย" : "English"})`}><input disabled={readOnly} maxLength={40} value={part(c.short, l)} onChange={(x) => { const n = withPart(c.short, l, x.target.value); edit({ ...c, short: part(n, "th") || part(n, "en") ? n : undefined }); }} /></Field>)}
      </div>
      <Field label={t("In one line, what it is for")}><input disabled={readOnly} value={c.description ?? ""} onChange={(x) => edit({ ...c, description: x.target.value || undefined })} /></Field>
    </section>
    <section className="card">
      <h3>{t("Menu")}</h3>
      <div className="tbl-wrap"><table className="tbl ap-menu">
        <thead><tr><th /><th>{t("Icon")}</th><th>{t("Name")} (ไทย / English)</th><th>{t("Leads to")} / {t("Number beside it")}</th><th>{t("Seen by")} / {t("Under the heading")}</th><th /></tr></thead>
        <tbody>{menu.map((m, i) => (
          <tr key={m.key}>
            <td className="nw"><button className="pk-x" disabled={readOnly || !i} aria-label={t("Move up")} onClick={() => edit({ ...c, menu: move(menu, i, -1) })}>↑</button>
              <button className="pk-x" disabled={readOnly || i === menu.length - 1} aria-label={t("Move down")} onClick={() => edit({ ...c, menu: move(menu, i, 1) })}>↓</button></td>
            <td><IconPick value={m.icon} usual={ICON_OF[m.kind]} off={readOnly} onChange={(x) => set(i, { icon: x })} /></td>
            <td><input aria-label={t("Name")} disabled={readOnly} value={part(m.label, "th")} onChange={(x) => set(i, { label: withPart(m.label, "th", x.target.value) })} />
              <input placeholder="English" aria-label={t("English name")} disabled={readOnly} value={part(m.label, "en")} onChange={(x) => set(i, { label: withPart(m.label, "en", x.target.value) })} /></td>
            <td><Dropdown disabled={readOnly} value={m.kind} options={KINDS.map((k) => ({ value: k.value, label: t(k.label) }))} onChange={(v) => v && kind(i, v)} />
              {to(m.kind, m.ref, (v) => aim(i, v))}
              <Dropdown disabled={readOnly} placeholder="No number" value={m.count || usualCount(m)} options={counts(m)} onChange={(v) => set(i, { count: !v || v === usualCount(m) ? (v ? undefined : "none") : v })} a={{ "aria-label": `${t("Number beside it")}: ${counts(m).find((x) => x.value === (m.count || usualCount(m)))?.label ?? ""}` }} /></td>
            <td><Dropdown multiple disabled={readOnly} placeholder="Everyone in the app" value={m.roles ?? []} options={roles} onChange={(v) => set(i, { roles: v.length ? v : undefined })} />
              <input placeholder={t("No heading")} aria-label={t("Under the heading")} disabled={readOnly} value={part(m.group, "th")} onChange={(x) => set(i, { group: x.target.value ? withPart(m.group, "th", x.target.value) : undefined })} /></td>
            <td>{!readOnly && <button className="pk-x" aria-label={t("Remove")} onClick={() => edit({ ...c, menu: menu.filter((_, j) => j !== i) })}>×</button>}</td>
          </tr>))}</tbody>
      </table></div>
      {!readOnly && <button className="link" onClick={add}>+ {t("Menu entry")}</button>}
    </section>
    <section className="card">
      <h3>{t("First page")}</h3>
      <p className="small muted">{t("Where people start when they open the app. The first line that fits counts. Without one the app makes its first page itself: what waits for the person, the figures that matter, and the news.")}</p>
      {homes.map((h, i) => (
        <div className="ap-home" key={i}>
          <Dropdown multiple disabled={readOnly} placeholder="Everyone in the app" value={h.roles ?? []} options={roles} onChange={(v) => setHome(i, { roles: v.length ? v : undefined })} />
          <Dropdown disabled={readOnly} value={h.kind} options={[{ value: "work", label: t("My work") }, { value: "dashboard", label: t("Dashboard") }, { value: "page", label: t("Page") }]} onChange={(v) => v && setHome(i, { kind: v, ref: undefined })} />
          {to(h.kind, h.ref, (v) => setHome(i, { ref: v }))}
          <span className="nw"><button className="pk-x" disabled={readOnly || !i} aria-label={t("Move up")} onClick={() => edit({ ...c, homes: move(homes, i, -1) })}>↑</button>
            {!readOnly && <button className="pk-x" aria-label={t("Remove")} onClick={() => edit({ ...c, homes: homes.filter((_, j) => j !== i) })}>×</button>}</span>
        </div>))}
      {!readOnly && <button className="link" onClick={() => edit({ ...c, homes: [...homes, { kind: "work" }] })}>+ {t("First page for a role")}</button>}
    </section>
    <ListsCard {...s} />
    <PeriodCard {...s} />
  </>);
}

