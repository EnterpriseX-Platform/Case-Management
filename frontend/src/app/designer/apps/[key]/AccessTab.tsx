"use client";
import { tx, roleText } from "@/lib/app";
import type { Access } from "@/lib/appdraft";
import { roleOptions } from "@/lib/rolenames";
import { t } from "@/lib/i18n";
import { date, toLocal } from "@lowcode/core/format";
import Dropdown from "@lowcode/ui/Dropdown";
import Face from "@/components/Person";
import type { Shared } from "./page";
import { Systems } from "./Systems";
import { personLabel } from "@lowcode/core/people";

const DUTIES = [
  { value: "owner", label: "Owner: everything, also who may open it" }, { value: "designer", label: "Designer: changes the draft" },
  { value: "approver", label: "Approver: approves releases" }, { value: "editor", label: "Editor: pages and news" },
  { value: "dpo", label: "Data protection officer" }, { value: "auditor", label: "Auditor: reads everything, changes nothing" },
];

export function AccessTab({ d, c, users, orgRoles, save, access: a, team, review }: Shared) {
  const members = a.members ?? [];
  const people = users.map((u) => ({ value: u.id, label: personLabel(u) }));
  const nameOf = (id: string) => users.find((u) => u.id === id)?.name || id;
  const roles = (c.roles ?? []).map((r) => ({ value: r.key, label: tx(r.name) || r.key }));
  const access = (x: Partial<Access>) => save({ access: { ...a, ...x } });
  const no = !d.mayOwn;
  // roles of the organisation that have a role in the app but may not open it yet
  const missing = a.everyone ? [] : [...new Set((c.roles ?? []).flatMap((r) => r.roles ?? []))].filter((r) => !a.roles?.includes(r));
  return (<>
    <p className="small muted">{t("What is set here counts at once, without a release.")}{no && ` ${t("Only the owner of the app changes it.")}`}</p>
    <Reviewed d={d} by={d.review && nameOf(d.review.by)} review={no ? undefined : review} />
    <section className="card">
      <h3>{t("Who may open the app")}</h3>
      <label className="chk"><input type="checkbox" disabled={no} checked={!!a.everyone} onChange={(x) => access({ everyone: x.target.checked })} /> {t("Everyone who can sign in")}</label>
      {!a.everyone && <div className="fld"><span className="fld-l">{t("Everyone with one of these roles of the organisation")}</span>
        <Dropdown multiple allowCustom disabled={no} placeholder="Choose roles" value={a.roles ?? []} options={roleOptions([...orgRoles, ...(a.roles ?? [])])} onChange={(v) => access({ roles: v })} />
        {!no && missing.length > 0 && <button className="link" onClick={() => access({ roles: [...(a.roles ?? []), ...missing] })}>+ {t("Let in the roles used in the app")}: {missing.map(roleText).join(", ")}</button>}</div>}
      {!a.everyone && !a.roles?.length && !members.length && <p className="ro-0">{t("Nobody can open the app yet, only those who look after it.")}</p>}
      <h4 className="pw-h">{t("People by name")}</h4>
      {members.length > 0 && <div className="tbl-wrap"><table className="tbl"><tbody>{members.map((m) => (
        <tr key={m.user}><td><div className="ac-p"><Face name={nameOf(m.user)} /><div>{nameOf(m.user)}<Seen id={m.user} users={users} /></div></div></td>
          <td><Dropdown multiple disabled={no} placeholder="No role: only sees common pages" value={m.roles ?? []} options={roles} onChange={(v) => access({ members: members.map((x) => (x.user === m.user ? { ...x, roles: v } : x)) })} /></td>
          <td className="nw">{no ? <span className="small">{m.until ? `${t("Access until")} ${date(m.until)}` : ""}</span> : <label className="ap-until small"><span>{t("Access until")}</span><input type="date" value={toLocal(m.until).slice(0, 10)} min={toLocal(new Date().toISOString()).slice(0, 10)}
            onChange={(v) => access({ members: members.map((x) => (x.user === m.user ? { ...x, until: v.target.value ? new Date(`${v.target.value}T23:59:59`).toISOString() : undefined } : x)) })} /></label>}</td>
          <td className="r">{!no && <button className="link danger" onClick={() => access({ members: members.filter((x) => x.user !== m.user) })}>{t("Remove")}</button>}</td></tr>))}</tbody></table></div>}
      {!no && <div className="ap-add"><Dropdown placeholder="+ Add a person" value={undefined} options={people.filter((p) => !members.some((m) => m.user === p.value))} onChange={(v) => v && access({ members: [...members, { user: v, roles: [] }] })} /></div>}
    </section>
    <section className="card">
      <h3>{t("Who looks after the app")}</h3>
      <div className="tbl-wrap"><table className="tbl"><tbody>{team.map((m, i) => (
        <tr key={i}><td><div className="ac-p"><Face name={nameOf(m.user)} /><div>{nameOf(m.user)}<Seen id={m.user} users={users} /></div></div></td>
          <td><Dropdown disabled={no} value={m.duty} options={DUTIES.map((x) => ({ value: x.value, label: t(x.label) }))} onChange={(v) => v && save({ team: team.map((x, j) => (j === i ? { ...x, duty: v } : x)) })} /></td>
          <td className="r">{!no && <button className="link danger" onClick={() => save({ team: team.filter((_, j) => j !== i) })}>{t("Remove")}</button>}</td></tr>))}</tbody></table></div>
      {!no && <div className="ap-add"><Dropdown placeholder="+ Add a person" value={undefined} options={people} onChange={(v) => v && save({ team: [...team, { user: v, duty: "designer" }] })} /></div>}
    </section>
    {!no && <Systems app={d.key} roles={roles} />}
  </>);
}

/** When somebody last used the system: who never comes may not need the right. */
function Seen({ id, users }: { id: string; users: Shared["users"] }) {
  const u = users.find((x) => x.id === id);
  if (!u) return null;
  return <div className="small muted">{u.active === false ? t("Switched off") : u.lastSeen && !u.lastSeen.startsWith("0001") ? `${t("Last here")} ${date(u.lastSeen)}` : t("Never here yet")}</div>;
}

const HALF_YEAR = 182 * 864e5;
function Reviewed({ d, by, review }: { d: Shared["d"]; by?: string; review?: () => void }) {
  if (d.status === "draft") return null;
  const old = !d.review || Date.now() - +new Date(d.review.at) > HALF_YEAR;
  return <div className={(old ? "warn" : "ap-rev") + " bar"}>
    <span>{d.review ? `${t("Rights last reviewed")} ${date(d.review.at)} (${by})` : t("Nobody has gone through these rights yet.")}{old && d.review ? ` ${t("Go through them at least every six months.")}` : ""}</span>
    {review && <button className="btn-s" onClick={review}>{t("I have checked who is listed here")}</button>}</div>;
}
