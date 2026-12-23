"use client";
import { useState } from "react";
import { part, rename, withPart } from "@/lib/appdraft";
import { AppNotice } from "@/lib/app";
import { t } from "@/lib/i18n";
import Dropdown from "@/components/Dropdown";
import { Field } from "@/components/ui";
import type { Shared } from "./page";

/** Which roles of the organisation, and which people, have each role of the app. */
export function RolesTab({ d, c, edit, readOnly, users, orgRoles, needs, nameOf, access, save }: Shared) {
  const [name, setName] = useState("");
  const roles = c.roles ?? [];
  const usedBy = (k: string) => (c.parts ?? []).filter((p) => needs[p.versionId]?.roles.includes(k)).map((p) => nameOf(p.process));
  const members = access.members ?? [];
  const setPeople = (role: string, who: string[]) => {
    const rest = members.map((m) => ({ ...m, roles: (m.roles ?? []).filter((r) => r !== role) }));
    for (const u of who) { const m = rest.find((x) => x.user === u); if (m) m.roles.push(role); else rest.push({ user: u, roles: [role] }); }
    save({ access: { ...access, members: rest } });
  };
  const addRole = () => {
    const key = name.trim().replace(/[:*]/g, "");
    if (key && !roles.some((r) => r.key === key)) edit({ ...c, roles: [...roles, { key, name: key }] });
    setName("");
  };
  return (
    <section className="card">
      <p className="small muted">{t("The flows of the micro apps ask for these roles. Say who has them in this app: roles of the organisation, or people by name. People by name count at once, the rest with the next release.")}</p>
      <div className="tbl-wrap"><table className="tbl ap-roles">
        <thead><tr><th>{t("Role in the app")}</th><th>{t("English name")}</th><th>{t("Roles of the organisation")}</th><th>{t("People by name")}</th><th /></tr></thead>
        <tbody>{roles.map((r) => {
          const used = usedBy(r.key);
          const people = members.filter((m) => m.roles?.includes(r.key)).map((m) => m.user);
          return (
            <tr key={r.key}>
              <td><input aria-label={t("Role in the app")} disabled={readOnly} value={part(r.name, "th")} placeholder={r.key} onChange={(x) => edit(rename(c, r.key, "th", x.target.value))} />
                <div className="small muted">{used.length ? `${t("Used in")} ${used.join(", ")}` : t("Only for menus")}</div></td>
              <td><input aria-label={t("English name")} disabled={readOnly} value={part(r.name, "en")} onChange={(x) => edit(rename(c, r.key, "en", x.target.value))} /></td>
              <td><Dropdown multiple allowCustom disabled={readOnly} placeholder="Choose roles" value={r.roles ?? []} options={orgRoles.map((x) => ({ value: x, label: x }))}
                onChange={(v) => edit({ ...c, roles: roles.map((x) => (x.key === r.key ? { ...x, roles: v } : x)) })} /></td>
              <td><Dropdown multiple disabled={!d.mayOwn} placeholder="Nobody by name" value={people} options={users.map((u) => ({ value: u.id, label: u.name || u.id }))} onChange={(v) => setPeople(r.key, v)} /></td>
              <td>{!readOnly && !used.length && <button className="link danger" onClick={() => edit({ ...c, roles: roles.filter((x) => x.key !== r.key),
                parts: c.parts?.map((p) => ({ ...p, rules: p.rules?.filter((x) => x.role !== r.key) })), menu: c.menu?.map((m) => ({ ...m, roles: m.roles?.filter((x) => x !== r.key) })), homes: c.homes?.map((h) => ({ ...h, roles: h.roles?.filter((x) => x !== r.key) })) })}>{t("Remove")}</button>}</td>
            </tr>
          );
        })}</tbody>
      </table></div>
      {!readOnly && <form className="ap-add" onSubmit={(x) => { x.preventDefault(); addRole(); }}>
        <input aria-label={t("Another role, for menus and first pages")} placeholder={t("Another role, for menus and first pages")} value={name} onChange={(x) => setName(x.target.value)} />
        <button className="btn-s" disabled={!name.trim()}>{t("Add")}</button></form>}
    </section>
  );
}

/** The privacy notice people find at the foot of every page of the app. */
export function NoticeTab({ c, edit, readOnly }: Shared) {
  const n: AppNotice = c.notice ?? { title: "", body: "" };
  const set = (x: Partial<AppNotice>) => edit({ ...c, notice: { ...n, ...x } });
  return (
    <section className="card">
      <p className="small muted">{t("What data the app keeps, what for, for how long, and whom to ask. People find it at the foot of every page. Without a notice the app cannot be published.")}</p>
      <div className="row2">{(["th", "en"] as const).map((l) => (
        <div key={l}>
          <Field label={`${t("Title")} (${l === "th" ? "ไทย" : "English"})`}><input disabled={readOnly} value={part(n.title, l)} placeholder={l === "th" ? "ประกาศความเป็นส่วนตัว" : "Privacy notice"} onChange={(x) => set({ title: withPart(n.title, l, x.target.value) })} /></Field>
          <Field label={`${t("Text")} (${l === "th" ? "ไทย" : "English"})`}><textarea rows={12} disabled={readOnly} value={part(n.body, l)} onChange={(x) => set({ body: withPart(n.body, l, x.target.value) })} /></Field>
        </div>))}</div>
      <Field label={t("Or the address of the notice")} hint={t("When the organisation keeps its notice on its own site")}><input type="url" disabled={readOnly} value={n.url ?? ""} placeholder="https://" onChange={(x) => set({ url: x.target.value || undefined })} /></Field>
    </section>
  );
}
