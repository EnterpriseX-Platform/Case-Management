"use client";
// Widgets for persona home pages (portal screens).
import Link from "@/components/TLink";
import { useEffect } from "react";
import { api, Case, ProcessDef, Work, WORK_CHANGED } from "@/lib/api";
import { canCreate, useMyAccess } from "@/lib/access";
import { useSession } from "@/lib/useSession";
import { dt, loopLabel, overdue } from "@/lib/format";
import { t } from "@/lib/i18n";
import { useLoad } from "@/lib/useLoad";
import { Status } from "./ui";

export function MyWork() {
  const s = useSession();
  const { data, reload } = useLoad(() => api.get<Work[]>("/api/work"), [s?.id]);
  useEffect(() => { window.addEventListener(WORK_CHANGED, reload); return () => window.removeEventListener(WORK_CHANGED, reload); }, [reload]);
  // same split as the work list: assigned to me, and waiting in my role queues
  const mine = (data ?? []).filter((w) => w.assignee === s?.id);
  const queued = (data ?? []).filter((w) => !w.assignee);
  return (
    <div>
      <h3>{t("My work")} <span className="muted small">({mine.length})</span></h3>
      {mine.length ? (
        <table className="tbl"><tbody>{mine.slice(0, 8).map((w) => (
          <tr key={w.id} className={overdue(w.dueAt) ? "late" : ""}>
            <td><Link href={`/work/${w.id}`}>{w.name}</Link>{loopLabel(w.input)}<div className="small muted">{w.caseNumber}</div></td>
            <td className="nw small">{w.dueAt ? dt(w.dueAt) : ""}</td>
          </tr>
        ))}</tbody></table>
      ) : data && <div className="muted small">{t("No work assigned to you")}</div>}
      <div className="bar">
        <Link href="/work" className="link">{t("Inbox")} →</Link>
        {queued.length > 0 && <Link href="/work?view=queue" className="link">{t("Role queue")} ({queued.length}) →</Link>}
      </div>
    </div>
  );
}

export function MyCases() {
  const { data } = useLoad(() => api.get<Case[]>("/api/cases?mine=1&limit=50"));
  return (
    <div>
      <h3>{t("My cases")}</h3>
      {(data ?? []).length ? (
        <table className="tbl"><tbody>{(data ?? []).slice(0, 8).map((c) => (
          <tr key={c.id}><td><Link href={`/cases/${c.id}`}>{c.number}</Link><div className="small muted">{c.title}</div></td><td>{c.stage ?? ""}</td><td><Status s={c.status} /></td></tr>
        ))}</tbody></table>
      ) : data && <div className="muted small">{t("No cases yet")}</div>}
    </div>
  );
}

export function NewCase() {
  const { data } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const acc = useMyAccess();
  const types = (data ?? []).filter((p) => canCreate(acc, p.key));
  if (!types.length) return null;
  return (
    <div>
      <h3>{t("New case")}</h3>
      <div className="tiles">{types.map((p) => (
        <Link key={p.key} className="tile" href={`/cases/new?type=${encodeURIComponent(p.key)}`}>{p.name}</Link>
      ))}</div>
    </div>
  );
}

export function KPIs() {
  const { data } = useLoad(() => api.get<Work[]>("/api/work"));
  const w = data ?? [];
  const late = w.filter((x) => overdue(x.dueAt)).length;
  const today = w.filter((x) => x.dueAt && new Date(x.dueAt).toDateString() === new Date().toDateString()).length;
  return (
    <table className="tbl"><tbody>
      <tr><td>{t("Open work")}</td><td className="r">{w.length}</td></tr>
      <tr><td>{t("Due today")}</td><td className="r">{today}</td></tr>
      <tr><td>{t("Overdue")}</td><td className={"r" + (late ? " late-t" : "")}>{late}</td></tr>
    </tbody></table>
  );
}
