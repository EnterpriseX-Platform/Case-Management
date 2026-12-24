"use client";
// People who made an account themselves and wait for approval: approved with
// what they get, or refused with a reason they are told.
import { useState } from "react";
import { api, RegistrationRec, Organization, UserType } from "@/lib/api";
import { dt } from "@lowcode/core/format";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import Nothing from "@/components/Nothing";
import { Err, Page, Status, Field } from "@/components/ui";
import { t } from "@/lib/i18n";
import { orgPath } from "@/lib/orgtree";
import { say } from "@/lib/say";
import DateInput from "@lowcode/ui/DateInput";
import Modal from "@lowcode/ui/Modal";
import { roleOptions } from "@/lib/rolenames";

const STATES = [{ value: "pending", label: "Waiting for approval" }, { value: "unverified", label: "E-mail not confirmed" }, { value: "approved", label: "Approved" }, { value: "rejected", label: "Rejected" }, { value: "all", label: "All" }];

export default function Registrations() {
  const [status, setStatus] = useState("pending");
  const { data, error, reload } = useLoad(() => api.get<RegistrationRec[]>(`/api/registrations?status=${status === "all" ? "" : status}`), [status]);
  const { data: orgs } = useLoad(() => api.get<Organization[]>("/api/organizations").catch(() => [] as Organization[]));
  const { data: types } = useLoad(() => api.get<{ userTypes?: UserType[] }>("/api/auth/signup-options").then((x) => x.userTypes ?? []).catch(() => [] as UserType[]));
  // administrators choose roles and the organisation; others only the kind of user
  const { data: roles } = useLoad(() => api.get<string[]>("/api/known-roles").catch(() => null as unknown as string[]));
  const [open, setOpen] = useState<{ r: RegistrationRec; yes: boolean }>();
  const [msg, setMsg] = useState<string>();
  const orgName = (c?: string) => (orgs ?? []).find((o) => o.code === c)?.name ?? c;
  const typeName = (k?: string) => (types ?? []).find((x) => x.key === k)?.label ?? k;
  return (
    <Page title={t("Registrations")}>
      <div className="filters"><Dropdown options={STATES.map((s) => ({ ...s, label: t(s.label) }))} value={status} onChange={(v) => setStatus(v)} /></div>
      <Err e={error} />{msg && <div className="ok" role="status">{msg}</div>}
      {data && !data.length ? <Nothing title={t(status === "pending" ? "Nobody is waiting for approval." : "Nobody here.")}>{t("People who ask for an account stand here until somebody lets them in.")}</Nothing> : <div className="tbl-fit"><table className="tbl">
        <thead><tr><th>{t("Name")}</th><th>{t("Organisation")}</th><th>{t("User type")}</th><th>{t("Position")}</th><th>{t("Phone")}</th><th>{t("Registered")}</th><th>{t("Status")}</th><th /></tr></thead>
        <tbody>{(data ?? []).map((r) => (
          <tr key={r.email}>
            <td>{r.name}<div className="small muted">{r.email}</div></td>
            <td className="small">{orgName(r.organization) || "-"}</td>
            <td className="small">{typeName(r.userType) || "-"}</td>
            <td className="small">{r.position || "-"}</td>
            <td className="small">{r.phone || "-"}</td>
            <td className="small nw">{dt(r.createdAt)}</td>
            <td><Status s={r.status} />{r.decidedBy && <div className="small muted">{r.decidedBy}</div>}{r.reason && <div className="small">{r.reason}</div>}</td>
            <td className="nw">{r.status === "pending" && <><button className="btn-s" onClick={() => setOpen({ r, yes: true })}>{t("Approve")}</button><button className="btn-s danger" onClick={() => setOpen({ r, yes: false })}>{t("Reject")}</button></>}</td>
          </tr>
        ))}</tbody>
      </table></div>}
      {open && <Decide {...open} admin={!!roles} roles={roles ?? []} orgs={orgs ?? []} types={types ?? []} onClose={() => setOpen(undefined)} onDone={(m) => { setOpen(undefined); setMsg(m); reload(); }} />}
    </Page>
  );
}

type Props = { r: RegistrationRec; yes: boolean; admin: boolean; roles: string[]; orgs: Organization[]; types: UserType[]; onClose: () => void; onDone: (m: string) => void };

function Decide({ r, yes, admin, roles, orgs, types, onClose, onDone }: Props) {
  const [reason, setReason] = useState("");
  const [userType, setUserType] = useState(r.userType ?? "");
  const [own, setOwn] = useState<string[]>([]);
  const [org, setOrg] = useState(r.organization ?? "");
  const [until, setUntil] = useState("");
  const [e, setE] = useState<string>();
  const send = () => api.post(`/api/registrations/${encodeURIComponent(r.id ?? r.email)}/${yes ? "approve" : "reject"}`, yes
    ? { until, ...(userType && userType !== r.userType ? { userType } : {}), ...(admin && own.length ? { roles: own } : {}), ...(admin && org !== (r.organization ?? "") ? { organization: org } : {}) } : { reason })
    .then(() => onDone(`${r.name}: ${yes ? t("approved") : t("rejected")}`)).catch((x) => setE(say(x.message)));
  return <Modal title={`${yes ? t("Approve") : t("Reject")}: ${r.name}`} onClose={onClose} footer={<>
    <button className="btn-s" onClick={onClose}>{t("Cancel")}</button><button className={yes ? "btn" : "btn danger"} disabled={!yes && !reason.trim()} onClick={send}>{yes ? t("Approve") : t("Reject")}</button></>}>
    <Err e={e} />
    <p className="small muted">{r.email}{r.position ? `, ${r.position}` : ""}</p>
    {!yes ? <Field label={t("Reason, sent to the person by e-mail")}><textarea rows={4} maxLength={1000} value={reason} onChange={(x) => setReason(x.target.value)} /></Field> : <>
      {!!types.length && <Field label={t("User type")} hint={t("The user type brings its roles.")}><Dropdown value={userType} onChange={setUserType} options={types.map((x) => ({ value: x.key, label: x.label }))} /></Field>}
      {admin && <Field label={t("Other roles instead of those")}><Dropdown multiple allowCustom value={own} onChange={(v: string[]) => setOwn(v)} options={roleOptions(roles)} placeholder={t("As the user type says")} /></Field>}
      {admin && !!orgs.length && <Field label={t("Organisation")}><Dropdown value={org} placeholder="—" onChange={setOrg} options={[{ value: "", label: t("Without an organisation") }, ...orgs.map((o) => ({ value: o.code, label: o.name, hint: orgPath(orgs, o.code) || o.code }))]} /></Field>}
      <Field label={t("Last day of the account")} hint={t("Empty = no end")}><DateInput value={until} onChange={setUntil} /></Field></>}
  </Modal>;
}
