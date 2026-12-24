"use client";
import { versionsOf } from "@/lib/pick";
import { useState } from "react";
import { part, rename, withPart } from "@/lib/appdraft";
import { AppNotice, tx } from "@/lib/app";
import { t } from "@/lib/i18n";
import { rolesIn } from "@/lib/linked";
import Dropdown from "@lowcode/ui/Dropdown";
import Nothing from "@/components/Nothing";
import { Field } from "@/components/ui";
import type { Shared } from "./page";
import { roleOptions } from "@/lib/rolenames";
import { modelNotice, openPlaces } from "@/lib/appnotice";
import { useTheme } from "@lowcode/look/theme";
import RichWrite from "@lowcode/ui/RichWrite";
import { personLabel } from "@lowcode/core/people";

/** Which roles of the organisation, and which people, have each role of the app. */
export function RolesTab({ d, c, edit, readOnly, users, orgRoles, needs, nameOf, access, save }: Shared) {
  const [name, setName] = useState(""), [en, setEn] = useState(false);
  const roles = c.roles ?? [];
  const usedBy = (k: string) => (c.parts ?? []).filter((p) => versionsOf(p).some((v) => needs[v]?.roles.includes(k))).map((p) => nameOf(p.process)).concat((c.linked ?? []).filter((x) => rolesIn(x).includes(k)).map((x) => tx(x.name) || x.key));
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
  const drop = (k: string) => edit({ ...c, roles: roles.filter((x) => x.key !== k),
    parts: c.parts?.map((p) => ({ ...p, rules: p.rules?.filter((x) => x.role !== k) })), menu: c.menu?.map((m) => ({ ...m, roles: m.roles?.filter((x) => x !== k) })), homes: c.homes?.map((h) => ({ ...h, roles: h.roles?.filter((x) => x !== k) })) });
  return (
    <section className="card">
      <div className="ro-h"><div><h3>{t("Who does what in this app")}</h3><p className="muted">{t("The steps of the micro apps ask for these roles. Give each one to roles of the organisation or to people by name. People by name count at once, the rest with the next release.")}</p></div>
        {roles.length > 0 && <button type="button" className="link" aria-expanded={en} onClick={() => setEn(!en)}>{t(en ? "Hide the English names" : "English names")}</button>}</div>
      {!roles.length && <Nothing small level={3} title={t("No role yet")}>{t("Add a micro app and the roles its steps ask for come here by themselves.")}</Nothing>}
      <ul className="ro-l">{roles.map((r) => {
        const used = usedBy(r.key), label = part(r.name, "th") || t("A role without a name");
        const people = members.filter((m) => m.roles?.includes(r.key)).map((m) => m.user), nobody = !people.length && !r.roles?.length;
        return (
          <li key={r.key}>
            <div className="ro-n"><input aria-label={t("Role in the app")} disabled={readOnly} value={part(r.name, "th")} placeholder={t("Name of the role")} onChange={(x) => edit(rename(c, r.key, "th", x.target.value))} />
              {en && <input lang="en" aria-label={`${t("English name")}: ${label}`} placeholder={t("English name")} disabled={readOnly} value={part(r.name, "en")} onChange={(x) => edit(rename(c, r.key, "en", x.target.value))} />}
              <div className="small muted">{used.length ? `${t("Used in")} ${used.join(", ")}` : t("Only for menus")}</div>
              {!readOnly && !used.length && <button type="button" className="link danger" aria-label={`${t("Remove")}: ${label}`} onClick={() => drop(r.key)}>{t("Remove")}</button>}</div>
            <div className="ro-w"><div role="group" aria-label={`${t("Roles of the organisation")}: ${label}`}><span className="fld-l">{t("Roles of the organisation")}</span>
                <Dropdown multiple allowCustom disabled={readOnly} placeholder="Choose roles" value={r.roles ?? []} options={roleOptions([...orgRoles, ...(r.roles ?? [])])} onChange={(v) => edit({ ...c, roles: roles.map((x) => (x.key === r.key ? { ...x, roles: v } : x)) })} /></div>
              <div role="group" aria-label={`${t("People by name")}: ${label}`}><span className="fld-l">{t("People by name")}</span>
                <Dropdown multiple disabled={!d.mayOwn} placeholder="Nobody by name" value={people} options={users.map((u) => ({ value: u.id, label: personLabel(u) }))} onChange={(v) => setPeople(r.key, v)} /></div>
              {nobody && used.length > 0 && <p className="ro-0">{t("Nobody has this role yet, so nobody can do its steps.")}</p>}</div>
          </li>);
      })}</ul>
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
  const org = useTheme().org, empty = !(["th", "en"] as const).some((l) => part(n.body, l).trim()), open = openPlaces(n.body);
  return (
    <section className="card">
      <p className="small muted">{t("What data the app keeps, what for, for how long, and whom to ask. People find it at the foot of every page. Without a notice the app cannot be published.")}</p>
      {!readOnly && empty && !n.url && <div className="bar"><button type="button" className="btn-s" onClick={() => set(modelNotice(c.name, org))}>{t("Begin with a model text")}</button><span className="small muted">{t("Places in square brackets are for you to fill in.")}</span></div>}
      {open.length > 0 && <div className="warn" role="status">{t("Still to be filled in")}: {open.join(", ")}</div>}
      <div className="row2">{(["th", "en"] as const).map((l) => (
        <div key={l}>
          <Field label={`${t("Title")} (${l === "th" ? "ไทย" : "English"})`}><input disabled={readOnly} value={part(n.title, l)} placeholder={l === "th" ? "ประกาศความเป็นส่วนตัว" : "Privacy notice"} onChange={(x) => set({ title: withPart(n.title, l, x.target.value) })} /></Field>
          {readOnly ? <Field label={`${t("Text")} (${l === "th" ? "ไทย" : "English"})`}><textarea rows={12} disabled value={part(n.body, l)} /></Field>
            : <div className="fld"><span className="fld-l">{t("Text")} ({l === "th" ? "ไทย" : "English"})</span><RichWrite rows={12} label={`${t("Text")} (${l === "th" ? "ไทย" : "English"})`} value={part(n.body, l)} onChange={(v) => set({ body: withPart(n.body, l, v) })} /></div>}
        </div>))}</div>
      <Field label={t("Or the address of the notice")} hint={t("When the organisation keeps its notice on its own site")}><input type="url" disabled={readOnly} value={n.url ?? ""} placeholder="https://" onChange={(x) => set({ url: x.target.value || undefined })} /></Field>
    </section>
  );
}
