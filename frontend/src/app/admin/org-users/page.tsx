"use client";
// People of an organisation, managed by its organisation administrators.
import { t } from "@/lib/i18n";
import { useState } from "react";
import { api, UserProfile } from "@/lib/api";
import { dt } from "@lowcode/core/format";
import { useLoad } from "@lowcode/core/useLoad";
import { useDialog } from "@lowcode/ui/useDialog";
import Dropdown from "@lowcode/ui/Dropdown";
import Nothing from "@/components/Nothing";
import { Err, Page } from "@/components/ui";

export default function OrgUsers() {
  const { data, error, reload } = useLoad(() => api.get<UserProfile[]>("/api/org/users"));
  const { data: types } = useLoad<{ key: string; label: string }[]>(() => api.get<{ userTypes?: { key: string; label: string }[] }>("/api/auth/signup-options").then((x) => x.userTypes ?? []).catch(() => []));
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const dlg = useDialog();
  const change = (u: UserProfile, p: Record<string, unknown>) => api.put(`/api/org/users/${encodeURIComponent(u.uid ?? u.id)}`, p).then(() => { setMsg(t("Saved")); setE(undefined); reload(); }).catch((x) => setE(x.message));
  const byOrg = new Map<string, UserProfile[]>();
  (data ?? []).forEach((u) => byOrg.set(u.organization ?? "", [...(byOrg.get(u.organization ?? "") ?? []), u]));
  return (
    <Page title={t("Organisation users")}>
      {dlg.node}
      <Err e={e ?? error} />{msg && <div className="ok">{msg}</div>}
      {data?.length === 0 && <Nothing title={t("No people in the organisations you look after yet")}>{t("When somebody of these organisations gets an account, they stand here.")}</Nothing>}
      {Array.from(byOrg.entries()).map(([org, us]) => (
        <section key={org} className="card">
          <h3 className="mono">{org}</h3>
          <table className="tbl">
            <thead><tr><th>{t("User")}</th><th>{t("Position")}</th><th>{t("Phone")}</th><th>{t("User type")}</th><th>{t("Active")}</th><th>{t("Last seen")}</th><th /></tr></thead>
            <tbody>{us.map((u) => (
              <tr key={u.id}>
                <td>{u.name}<div className="small muted mono">{u.email || u.id}</div></td>
                <td className="small">{u.position || "-"}</td>
                <td className="small">{u.phone || "-"}</td>
                <td>{(types ?? []).length ? <Dropdown options={(types ?? []).map((x) => ({ value: x.key, label: x.label }))} value={u.userType ?? ""} onChange={(v) => change(u, { userType: v })} placeholder="—" /> : <span className="small">{u.userType || "-"}</span>}</td>
                <td><button className={"check" + (u.active ? " on" : "")} onClick={() => change(u, { active: !u.active })}>{u.active ? "✓" : ""}</button></td>
                <td className="small">{dt(u.lastSeen)}</td>
                <td className="nw"><button className="link small" onClick={async () => (await dlg.confirm(`${t("Reset the second factor of")} ${u.name || u.id}?`, { ok: t("Reset"), danger: true })) && api.post(`/api/users/${encodeURIComponent(u.uid ?? u.id)}/mfa-reset`).then(() => setMsg(t("Second factor reset"))).catch((x) => setE(x.message))}>{t("Reset second factor")}</button></td>
              </tr>
            ))}</tbody>
          </table>
        </section>
      ))}
    </Page>
  );
}

