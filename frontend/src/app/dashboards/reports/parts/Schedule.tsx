"use client";
// When a report is sent by e-mail, to whom and as which files.
import { useState } from "react";
import { api } from "@/lib/api";
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import Dropdown from "@lowcode/ui/Dropdown";
import type { Report } from "@lowcode/dashboards/model";

const DAYS = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];

export default function Schedule({ r: r0, onChange, canSend, id, word }: { /** the report can also be a Word file */ word?: boolean;  r?: Report; onChange: (r: Report | undefined) => void; canSend: boolean; id: string }) {
  const r: Report = r0 ?? { enabled: false, every: "daily", at: "08:00", weekday: 1, emails: [], formats: ["pdf", "xlsx"] };
  const set = (p: Partial<Report>) => onChange({ ...r, ...p });
  const [msg, setMsg] = useState<string>();
  return (
    <>
      <h3>{t("Schedule")}</h3>
      <button type="button" className="fb-toggle" onClick={() => set({ enabled: !r.enabled })}><span>{t("E-mail this report")}</span><i className={r.enabled ? "on" : ""} /></button>
      {r.enabled && <div className="db-vared">
        <div className="pe-row">
          <Dropdown options={[{ value: "daily", label: t("Every day") }, { value: "weekly", label: t("Every week") }, { value: "monthly", label: t("Every month") }]} value={r.every} onChange={(v: string) => set({ every: v })} />
          {r.every === "weekly" && <Dropdown options={DAYS.map((x, i) => ({ value: String(i), label: t(x) }))} value={String(r.weekday ?? 1)} onChange={(v: string) => set({ weekday: Number(v) })} />}
          {r.every === "monthly" && <Dropdown options={Array.from({ length: 28 }, (_, i) => ({ value: String(i + 1), label: `${t("Day")} ${i + 1}` }))} value={String(r.day ?? 1)} onChange={(v: string) => set({ day: Number(v) })} />}
          <Dropdown allowCustom options={["06:00", "07:00", "08:00", "09:00", "12:00", "17:00", "18:00"].map((x) => ({ value: x, label: x }))} value={r.at ?? "08:00"} onChange={(v: string) => set({ at: v })} />
        </div>
        <input value={r.emails.join(", ")} placeholder="name@example.com, team@example.com" onChange={(x) => set({ emails: x.target.value.split(",").map((y) => y.trim()).filter(Boolean) })} aria-label={t("Send to")} />
        <Dropdown multiple placeholder={t("No attachments")} options={[{ value: "pdf", label: t("Attach PDF") }, ...(word ? [{ value: "docx", label: t("Attach Word") }] : []), { value: "xlsx", label: t("Attach Excel") }]} value={r.formats ?? []} onChange={(v: string[]) => set({ formats: v })} />
        <input value={r.subject ?? ""} placeholder={t("Subject")} onChange={(x) => set({ subject: x.target.value || undefined })} aria-label={t("Subject")} />
        <div className="pe-row">{r.lastSent && <span className="small muted">{t("Last sent")} {dt(r.lastSent)}</span>}<span className="fb-sp" />
          <button className="btn-s" disabled={!canSend || !r.emails.length} onClick={() => api.post(`/api/report-templates/${id}/send`).then(() => setMsg(t("Queued"))).catch((x) => setMsg(x.message))}>{t("Send now")}</button></div>
        {msg && <span className="small">{msg}</span>}
      </div>}
    </>
  );
}
