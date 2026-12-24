"use client";
import Link from "@/components/TLink";
import { api, Notification } from "@/lib/api";
import { dt } from "@lowcode/core/format";
import { currentLang, t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import { Fragment } from "react";
import Nothing from "@/components/Nothing";
import { dayHead, hour } from "@/lib/when";
import { Page } from "@/components/ui";

const KIND: Record<string, string> = { assigned: "Assigned to you", notice: "News about a case", result: "How your request ended", mention: "Somebody wrote to you", queue: "In your queue", escalated: "Escalated", "extra.done": "An added task is finished", "extra.back": "An added task was taken back", "extra.nobody": "Nobody can do an added task", reopened: "Your request is open again", clock: "Opened by the clock", taken: "A colleague took it over", round: "A round is about to close", "news-review": "News waits for your approval", "news-returned": "News returned for changes",
  "privacy-request": "A question about personal data", "privacy-breach": "A breach of personal data", "privacy-late": "Soon late: personal data", "privacy-answer": "Answer about your personal data", "consent-withdrawn": "A consent was taken back", destruction: "Destroying data waits for approval", "file-infected": "A file with a virus was removed", audit: "Audit trail", "dashboard-review": "An official dashboard: a change waits for approval", dashboard: "An official dashboard: your change was looked at" };

export default function Notifications() {
  const { data, reload } = useLoad(() => api.get<Notification[]>("/api/notifications"));
  const en = currentLang() === "en", said = (n: Notification) => (en && n.titleEn) || n.title;
  const fresh = (data ?? []).filter((n) => !n.read).length;
  return (
    <Page title={t("Notifications")} actions={fresh > 0 && <button type="button" className="btn-o" onClick={() => api.post("/api/notifications/read", {}).then(reload)}>{t("Mark all as read")}</button>}>
      {data?.length ? (
        <ol className="nf-l">{data.map((n, i) => {
          const day = dayHead(n.at), inner = <><b>{said(n)}</b>{n.body && <span className="fl-said">{en && n.bodyEn || n.body}</span>}</>;
          return <Fragment key={n.id}>
            {(i === 0 || dayHead(data[i - 1].at) !== day) && <li className="nf-day"><h2>{day}</h2></li>}
            <li className={n.read ? "" : "nf-new"}><div><small>{t(KIND[n.kind] ?? "News about a case")}{!n.read && <span className="sr"> ({t("not read yet")})</span>}</small>
              {n.link ? <Link href={n.link} onClick={() => api.post("/api/notifications/read", { ids: [n.id] })}>{inner}</Link> : <div>{inner}</div>}</div><time dateTime={n.at} title={dt(n.at)}>{hour(n.at)}</time></li></Fragment>;
        })}</ol>
      ) : data && <Nothing title={t("No notifications")}>{t("When a step is given to you, a case of yours moves on or somebody writes to you, it is told here.")}</Nothing>}
    </Page>
  );
}
