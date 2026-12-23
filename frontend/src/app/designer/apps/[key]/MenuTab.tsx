"use client";
import { AppHome, AppMenu, tx } from "@/lib/app";
import { move, part, withPart } from "@/lib/appdraft";
import { t } from "@/lib/i18n";
import Dropdown from "@/components/Dropdown";
import { Field } from "@/components/ui";
import type { Shared } from "./page";

const KINDS: { value: AppMenu["kind"]; label: string; th: string; en: string }[] = [
  { value: "home", label: "First page", th: "หน้าแรก", en: "Home" }, { value: "work", label: "My work", th: "งานของฉัน", en: "My work" },
  { value: "cases", label: "The list of cases", th: "เรื่องทั้งหมด", en: "All cases" }, { value: "new", label: "Open a new case", th: "", en: "" },
  { value: "dashboard", label: "Dashboard", th: "", en: "" }, { value: "page", label: "Page", th: "", en: "" }, { value: "link", label: "Link", th: "", en: "" },
];

export function MenuTab(s: Shared) {
  const { c, edit, readOnly, screens, dashboards, nameOf } = s;
  const menu = c.menu ?? [], homes = c.homes ?? [];
  const roles = (c.roles ?? []).map((r) => ({ value: r.key, label: tx(r.name) || r.key }));
  const portals = screens.filter((x) => x.kind === "portal");
  const targets = (kind: string) => (kind === "new" ? (c.parts ?? []).map((p) => ({ value: p.process, label: nameOf(p.process) }))
    : kind === "dashboard" ? dashboards.map((x) => ({ value: x.id, label: x.name })) : kind === "page" ? portals.map((x) => ({ value: x.key, label: x.name })) : []);
  const set = (i: number, x: Partial<AppMenu>) => edit({ ...c, menu: menu.map((m, j) => (j === i ? { ...m, ...x } : m)) });
  const kind = (i: number, k: AppMenu["kind"]) => { const d = KINDS.find((x) => x.value === k)!; set(i, { kind: k, ref: undefined, label: tx(menu[i].label) ? menu[i].label : { th: d.th, en: d.en } }); };
  const aim = (i: number, ref: string) => { const m = menu[i], l = targets(m.kind).find((x) => x.value === ref)?.label ?? ""; set(i, { ref, label: tx(m.label) ? m.label : m.kind === "new" ? { th: `สร้าง${l}`, en: `New: ${l}` } : l }); };
  const add = () => { let n = menu.length + 1; while (menu.some((m) => m.key === `m${n}`)) n++; edit({ ...c, menu: [...menu, { key: `m${n}`, label: "", kind: "page" }] }); };
  const setHome = (i: number, x: Partial<AppHome>) => edit({ ...c, homes: homes.map((h, j) => (j === i ? { ...h, ...x } : h)) });
  const to = (k: string, ref: string | undefined, on: (v: string) => void) => (k === "link"
    ? <input type="url" aria-label={t("Address")} placeholder="https://" disabled={readOnly} value={ref ?? ""} onChange={(x) => on(x.target.value)} />
    : ["new", "dashboard", "page"].includes(k) ? <Dropdown disabled={readOnly} placeholder="Choose what it opens" value={ref} options={targets(k)} onChange={on} /> : null);
  return (<>
    <section className="card">
      <div className="row2">
        <Field label={`${t("Name of the app")} (ไทย)`}><input disabled={readOnly} value={part(c.name, "th")} onChange={(x) => edit({ ...c, name: withPart(c.name, "th", x.target.value) })} /></Field>
        <Field label={`${t("Name of the app")} (English)`}><input disabled={readOnly} value={part(c.name, "en")} onChange={(x) => edit({ ...c, name: withPart(c.name, "en", x.target.value) })} /></Field>
      </div>
      <Field label={t("In one line, what it is for")}><input disabled={readOnly} value={c.description ?? ""} onChange={(x) => edit({ ...c, description: x.target.value || undefined })} /></Field>
    </section>
    <section className="card">
      <h3>{t("Menu")}</h3>
      <div className="tbl-wrap"><table className="tbl ap-menu">
        <thead><tr><th /><th>{t("Name")} (ไทย / English)</th><th>{t("Leads to")}</th><th>{t("Seen by")} / {t("Under the heading")}</th><th /></tr></thead>
        <tbody>{menu.map((m, i) => (
          <tr key={m.key}>
            <td className="nw"><button className="pk-x" disabled={readOnly || !i} aria-label={t("Move up")} onClick={() => edit({ ...c, menu: move(menu, i, -1) })}>↑</button>
              <button className="pk-x" disabled={readOnly || i === menu.length - 1} aria-label={t("Move down")} onClick={() => edit({ ...c, menu: move(menu, i, 1) })}>↓</button></td>
            <td><input aria-label={t("Name")} disabled={readOnly} value={part(m.label, "th")} onChange={(x) => set(i, { label: withPart(m.label, "th", x.target.value) })} />
              <input placeholder="English" aria-label={t("English name")} disabled={readOnly} value={part(m.label, "en")} onChange={(x) => set(i, { label: withPart(m.label, "en", x.target.value) })} /></td>
            <td><Dropdown disabled={readOnly} value={m.kind} options={KINDS.map((k) => ({ value: k.value, label: t(k.label) }))} onChange={(v) => v && kind(i, v)} />
              {to(m.kind, m.ref, (v) => aim(i, v))}</td>
            <td><Dropdown multiple disabled={readOnly} placeholder="Everyone in the app" value={m.roles ?? []} options={roles} onChange={(v) => set(i, { roles: v.length ? v : undefined })} />
              <input placeholder={t("No heading")} aria-label={t("Under the heading")} disabled={readOnly} value={part(m.group, "th")} onChange={(x) => set(i, { group: x.target.value ? withPart(m.group, "th", x.target.value) : undefined })} /></td>
            <td>{!readOnly && <button className="pk-x" aria-label={t("Remove")} onClick={() => edit({ ...c, menu: menu.filter((_, j) => j !== i) })}>×</button>}</td>
          </tr>))}</tbody>
      </table></div>
      {!readOnly && <button className="link" onClick={add}>+ {t("Menu entry")}</button>}
    </section>
    <section className="card">
      <h3>{t("First page")}</h3>
      <p className="small muted">{t("Where people start when they open the app. The first line that fits counts; without one they see their work.")}</p>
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
  </>);
}
