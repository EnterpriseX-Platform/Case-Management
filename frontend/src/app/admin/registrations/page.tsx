"use client";
// Self-registered accounts waiting for approval.
import { t } from "@/lib/i18n";
import { useState } from "react";
import { api, RegistrationRec } from "@/lib/api";
import { dt } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import Dropdown from "@/components/Dropdown";
import { Err, Page, Status } from "@/components/ui";

const STATES = [{ value: "pending", label: "Waiting for approval" }, { value: "unverified", label: "E-mail not confirmed" }, { value: "approved", label: "Approved" }, { value: "rejected", label: "Rejected" }, { value: "", label: "All" }];

export default function Registrations() {
  const [status, setStatus] = useState("pending");
  const { data, error, reload } = useLoad(() => api.get<RegistrationRec[]>(`/api/registrations?status=${status}`), [status]);
  const [e, setE] = useState<string>();
  const decide = (r: RegistrationRec, d: "approve" | "reject") => api.post(`/api/registrations/${encodeURIComponent(r.email)}/${d}`).then(() => { setE(undefined); reload(); }).catch((x) => setE(x.message));
  return (
    <Page title={t("Registrations")}>
      <div className="filters"><Dropdown options={STATES.map((s) => ({ ...s, label: t(s.label) }))} value={status} onChange={(v) => setStatus(v)} /></div>
      <Err e={e ?? error} />
      <div className="tbl-fit"><table className="tbl">
        <thead><tr><th>{t("Name")}</th><th>{t("Organisation")}</th><th>{t("User type")}</th><th>{t("Position")}</th><th>{t("Phone")}</th><th>{t("Registered")}</th><th>{t("Status")}</th><th /></tr></thead>
        <tbody>{(data ?? []).map((r) => (
          <tr key={r.email}>
            <td>{r.name}<div className="small muted mono">{r.email}</div></td>
            <td className="mono small">{r.organization || "-"}</td>
            <td className="small">{r.userType || "-"}</td>
            <td className="small">{r.position || "-"}</td>
            <td className="small">{r.phone || "-"}</td>
            <td className="small nw">{dt(r.createdAt)}</td>
            <td><Status s={r.status} />{r.decidedBy && <div className="small muted">{r.decidedBy}</div>}</td>
            <td className="nw">{r.status === "pending" && <><button className="btn-s" onClick={() => decide(r, "approve")}>{t("Approve")}</button><button className="btn-s danger" onClick={() => decide(r, "reject")}>{t("Reject")}</button></>}</td>
          </tr>
        ))}</tbody>
      </table></div>
    </Page>
  );
}
