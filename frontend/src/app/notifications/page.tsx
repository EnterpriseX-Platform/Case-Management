"use client";
import Link from "@/components/TLink";
import { api, Notification } from "@/lib/api";
import { dt } from "@/lib/format";
import { t } from "@/lib/i18n";
import { useLoad } from "@/lib/useLoad";
import { Empty, Page } from "@/components/ui";

const KIND: Record<string, string> = { assigned: "Assigned to you", queue: "In your queue", escalated: "Escalated", taken: "A colleague took it over", "news-review": "News waits for your approval", "news-returned": "News returned for changes",
  "privacy-request": "A question about personal data", "privacy-breach": "A breach of personal data", "privacy-late": "Soon late: personal data", "privacy-answer": "Answer about your personal data", "consent-withdrawn": "A consent was taken back", destruction: "Destroying data waits for approval", "file-infected": "A file with a virus was removed", audit: "Audit trail", "dashboard-review": "An official dashboard: a change waits for approval", dashboard: "An official dashboard: your change was looked at" };

export default function Notifications() {
  const { data, reload } = useLoad(() => api.get<Notification[]>("/api/notifications"));
  return (
    <Page title={t("Notifications")} actions={<button className="btn-o" onClick={() => api.post("/api/notifications/read", {}).then(reload)}>{t("Mark all as read")}</button>}>
      {data?.length ? (
        <table className="tbl"><tbody>{data.map((n) => (
          <tr key={n.id} className={n.read ? "" : "unread"}>
            <td className="nw small">{dt(n.at)}</td><td className="small">{t(KIND[n.kind] ?? n.kind)}</td>
            <td>{n.link ? <Link href={n.link} onClick={() => api.post("/api/notifications/read", { ids: [n.id] })}>{n.title}</Link> : n.title}</td>
          </tr>
        ))}</tbody></table>
      ) : data && <Empty>-</Empty>}
    </Page>
  );
}
