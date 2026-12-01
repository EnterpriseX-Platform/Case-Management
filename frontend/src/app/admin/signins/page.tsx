"use client";
// Sign-in log: every attempt on the built-in sign-in.
import { t } from "@/lib/i18n";
import { tkey } from "@/lib/tenant";
import { useState } from "react";
import { api, SignInEvent } from "@/lib/api";
import { dt } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import Dropdown from "@/components/Dropdown";
import { Err, Page } from "@/components/ui";

const RESULTS = [{ value: "", label: "All results" }, { value: "success", label: "Success" }, { value: "failure", label: "Wrong password" }, { value: "locked", label: "Locked" },
  { value: "mfa_required", label: "Code requested" }, { value: "mfa_failed", label: "Wrong code" }, { value: "inactive", label: "Inactive account" }];
const label = (r: string) => t(RESULTS.find((x) => x.value === r)?.label ?? r);

export default function SignIns() {
  const [f, setF] = useState({ email: "", ip: "", result: "", from: "", to: "" });
  const qs = new URLSearchParams(Object.entries(f).filter(([, v]) => v)).toString();
  const { data, error } = useLoad(() => api.get<SignInEvent[]>(`/api/signins?${qs}`), [qs]);
  const [e, setE] = useState<string>();
  const exportCsv = async () => {
    try {
      const tok = JSON.parse(localStorage.getItem(tkey("cm.ltoken")) ?? "null")?.access;
      const r = await fetch(`/api/signins?${qs}&format=csv`, { headers: tok ? { Authorization: `Bearer ${tok}` } : {} });
      if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error ?? r.statusText);
      const a = document.createElement("a");
      a.href = URL.createObjectURL(await r.blob());
      a.download = "sign-in-log.csv";
      a.click();
      URL.revokeObjectURL(a.href);
    } catch (x) { setE((x as Error).message); }
  };
  return (
    <Page title={t("Sign-in log")} actions={<button className="btn-o" onClick={exportCsv}>{t("Export CSV")}</button>}>
      <div className="filters">
        <input placeholder={t("E-mail")} value={f.email} onChange={(x) => setF({ ...f, email: x.target.value })} />
        <input placeholder={t("IP address")} value={f.ip} onChange={(x) => setF({ ...f, ip: x.target.value })} />
        <Dropdown options={RESULTS.map((r) => ({ ...r, label: t(r.label) }))} value={f.result} onChange={(v) => setF({ ...f, result: v })} placeholder={t("All results")} />
        <input type="date" aria-label={t("From")} value={f.from} onChange={(x) => setF({ ...f, from: x.target.value })} />
        <input type="date" aria-label={t("To")} value={f.to} onChange={(x) => setF({ ...f, to: x.target.value })} />
      </div>
      <Err e={e ?? error} />
      <div className="tbl-fit"><table className="tbl">
        <thead><tr><th>{t("Time")}</th><th>{t("E-mail")}</th><th>{t("Result")}</th><th>{t("IP address")}</th><th>{t("Browser")}</th></tr></thead>
        <tbody>{(data ?? []).map((x) => (
          <tr key={x.id}>
            <td className="nw">{dt(x.at)}</td><td>{x.email}</td>
            <td style={x.result === "success" ? undefined : { color: "var(--cds-support-error)" }}>{label(x.result)}</td>
            <td className="mono small">{x.ip || "-"}</td><td className="small muted" title={x.agent}>{x.agent ? (x.agent.length > 60 ? x.agent.slice(0, 60) + "…" : x.agent) : "-"}</td>
          </tr>
        ))}</tbody>
      </table></div>
    </Page>
  );
}
