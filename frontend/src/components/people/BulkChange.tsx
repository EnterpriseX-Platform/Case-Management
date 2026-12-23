"use client";
// One change for many people. Nothing but what is chosen here changes.
import { useState } from "react";
import { api, Organization } from "@/lib/api";
import { t } from "@/lib/i18n";
import { orgPath } from "@/lib/orgtree";
import { PeopleFilter } from "@/lib/persons";
import { say } from "@/lib/say";
import DateInput from "@lowcode/ui/DateInput";
import Dropdown from "@lowcode/ui/Dropdown";
import Modal from "@lowcode/ui/Modal";
import { Err, Field } from "@/components/ui";
import { roleOptions } from "@/lib/rolenames";

type Props = { count: number; who: { ids?: string[]; all?: PeopleFilter }; orgs: Organization[]; roles: string[]; onClose: () => void; onDone: (n: number) => void };

export default function BulkChange({ count, who, orgs, roles, onClose, onDone }: Props) {
  const [add, setAdd] = useState<string[]>([]);
  const [remove, setRemove] = useState<string[]>([]);
  const [org, setOrg] = useState("");
  const [active, setActive] = useState("");
  const [end, setEnd] = useState("");
  const [until, setUntil] = useState("");
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  const opts = roleOptions(roles);
  const some = add.length || remove.length || org || active || end === "none" || (end === "on" && until);
  const save = () => {
    setBusy(true);
    api.post<{ changed: number }>("/api/people-change", { ...who, addRoles: add, removeRoles: remove, organization: org ? (org === "-" ? "" : org) : undefined,
      active: active ? active === "on" : undefined, until: end ? (end === "on" ? until : "") : undefined })
      .then((r) => onDone(r.changed)).catch((x) => { setE(say(x.message)); setBusy(false); });
  };
  const leave = { value: "", label: t("Leave as it is") };
  return <Modal sheet title={`${t("Change")} ${count.toLocaleString()} ${t(count === 1 ? "person" : "people")}`} onClose={onClose} footer={<>
    <button className="btn-s" onClick={onClose}>{t("Cancel")}</button><button className="btn" disabled={!some || busy} onClick={save}>{t("Change them")}</button></>}>
    <Err e={e} />
    <Field label={t("Give these roles")}><Dropdown multiple allowCustom value={add} onChange={setAdd} options={opts} placeholder={t("Leave as it is")} /></Field>
    <Field label={t("Take these roles away")}><Dropdown multiple value={remove} onChange={setRemove} options={opts} placeholder={t("Leave as it is")} /></Field>
    {!!orgs.length && <Field label={t("Organisation")}><Dropdown value={org} placeholder={leave.label} onChange={setOrg} options={[leave, { value: "-", label: t("Without an organisation") }, ...orgs.map((o) => ({ value: o.code, label: o.name, hint: orgPath(orgs, o.code) || o.code }))]} /></Field>}
    <div className="row2">
      <Field label={t("Account")}><Dropdown value={active} placeholder={leave.label} onChange={setActive} options={[leave, { value: "on", label: t("Switch on") }, { value: "off", label: t("Switch off") }]} /></Field>
      <Field label={t("Last day of the account")}><Dropdown value={end} placeholder={leave.label} onChange={setEnd} options={[leave, { value: "on", label: t("On a date") }, { value: "none", label: t("Without an end") }]} /></Field>
      {end === "on" && <Field label={t("Last day")}><DateInput value={until} onChange={setUntil} /></Field>}
    </div>
    <p className="small muted">{t("Either everybody is changed or nobody. One administrator without an end date always stays.")}</p>
  </Modal>;
}
