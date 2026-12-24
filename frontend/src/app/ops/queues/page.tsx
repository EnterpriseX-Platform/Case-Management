"use client";
import { t } from "@/lib/i18n";
import Link from "@/components/TLink";
import { useState } from "react";
import { api, Queue, UserProfile, Work } from "@/lib/api";
import { dt, loopLabel, overdue } from "@lowcode/core/format";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import { dueWords } from "@/lib/when";
import { isPool } from "@/lib/extra";
import { nameWords, roleWords } from "@/lib/words";
import Nothing from "@/components/Nothing";
import { Err, Page } from "@/components/ui";
import { useOrgNames } from "@lowcode/core/orgs";
import { personLabel } from "@lowcode/core/people";

export default function Queues() {
  useOrgNames();
  const { data: work, error, reload } = useLoad(() => api.get<Work[]>("/api/work?all=1"));
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const [picked, setPicked] = useState<string[]>([]);
  const [target, setTarget] = useState("");
  const [dest, setDest] = useState("");
  const { data: users } = useLoad(() => api.get<UserProfile[]>("/api/users"));
  const { data: queues } = useLoad(() => api.get<Queue[]>("/api/queues"));
  const bulk = (op: string, amount = 0) => api.post<{ updated: number }>("/api/work/bulk", { ids: picked, op, target: op === "transfer" ? dest : target, amount })
    .then((r) => { setE(undefined); setMsg(`${r.updated} ${t("updated")}`); setPicked([]); reload(); }).catch((x) => setE(x.message));
  const who = (id?: string) => id && ((users ?? []).find((u) => u.id === id)?.name || id);
  const [only, setOnly] = useState("");
  const queueName = (k: string) => (queues ?? []).find((q) => q.key === k)?.name ?? nameWords(k);
  /** A queue or a role by its name; a role without one by the step it does. */
  const teamOf = (r: string) => {
    if (r.startsWith("queue:")) { const x = queueName(r.slice(6)); return x && `${t("Queue")} ${x}`; }
    const step = (work ?? []).find((w) => w.role === r)?.name;
    return roleWords(r) || (step ? `${t("Those who do")} “${step}”` : "");
  };
  const named = (work ?? []).some((w) => w.queue || roleWords(w.role));
  const roleOpts = Array.from(new Set((work ?? []).map((w) => w.role).filter((r): r is string => !!r && !isPool(r)))).map((r) => ({ value: r, label: teamOf(r) || t("without a name") }));
  const list = (work ?? []).filter((w) => !only || (only === "late" ? overdue(w.dueAt) : w.role === only));
  return (
    <Page title={t("Work queues")}>
      <div className="filters">
        <Dropdown placeholder={t("All queues")} value={only} onChange={setOnly}
          options={[{ value: "late", label: t("Overdue only") }, ...Array.from(new Set((work ?? []).map((w) => w.role).filter((r): r is string => !!r && !!teamOf(r)))).map((r) => ({ value: r, label: teamOf(r) }))]} />
      </div>
      <Err e={error ?? e} />{msg && <div className="ok">{msg}</div>}
      <section className="card">
        {picked.length > 0 && (
          <div className="bulkbar">
            <span>{picked.length} {t("selected")}</span>
            <div style={{ minWidth: 200 }}><Dropdown options={(users ?? []).map((u) => ({ value: u.id, label: personLabel(u) }))} value={target} onChange={setTarget} placeholder={t("User or queue")} allowCustom /></div>
            <button className="btn-s" disabled={!target} onClick={() => bulk("reassign")}>{t("Assign")}</button>
            <div style={{ minWidth: 200 }}><Dropdown options={[...(queues ?? []).map((q) => ({ value: q.key, label: `${t("Queue")}: ${q.name}` })), ...roleOpts]} value={dest} onChange={setDest} placeholder={t("Transfer to")} /></div>
            <button className="btn-s" disabled={!dest} onClick={() => bulk("transfer")}>{t("Transfer")}</button>
            <button className="btn-s" onClick={() => bulk("release")}>{t("Return to queue")}</button>
            <button className="btn-s" onClick={() => bulk("urgency", 20)}>{t("Urgency")} +20</button>
            <button className="btn-s" onClick={() => setPicked([])}>{t("Clear")}</button>
          </div>
        )}
        {work && !list.length ? <Nothing small title={t(only ? "Nothing fits this choice" : "No work is waiting")}>{t("Steps that wait for a person or a team stand here. Here one gives them to somebody else or to another queue.")}</Nothing> : <div className="tbl-fit"><table className="tbl st qu">
          <thead><tr>
            <th className="fl-tick"><input type="checkbox" aria-label={t("Choose all")} checked={!!picked.length && picked.length === list.length} onChange={() => setPicked(picked.length === list.length ? [] : list.map((w) => w.id))} /></th>
            <th>{t("Case")}</th><th>{t("Step")}</th>{named && <th>{t("Role")}</th>}<th>{t("Assignee")}</th><th>{t("Due")}</th>
          </tr></thead>
          <tbody>{list.map((w) => (
            <tr key={w.id} className={overdue(w.dueAt) ? "late" : ""}>
              <td className="fl-tick"><input type="checkbox" aria-label={`${t("Choose")} ${w.caseNumber} ${w.name}`} checked={picked.includes(w.id)} onChange={() => setPicked(picked.includes(w.id) ? picked.filter((x) => x !== w.id) : [...picked, w.id])} /></td>
              <td><Link href={`/cases/${w.caseId}`}>{w.caseTitle || w.caseNumber}</Link><div className="small muted">{w.caseNumber}{(w.urgency ?? 0) >= 60 && <span className="wq-urg">{t("Urgent")}</span>}</div></td>
              <td>{w.name}{loopLabel(w.input)}</td>{named && <td>{w.queue ? `${t("Queue")} ${queueName(w.queue)}` : roleWords(w.role) || "-"}</td>}<td>{who(w.assignee) || <span className="muted">{t("Nobody yet")}</span>}{w.delegatedFrom && <span className="small muted"> ({t("for")} {who(w.delegatedFrom)})</span>}</td><td className="nw">{w.dueAt ? <><span className={dueWords(w.dueAt).tone ? `due-${dueWords(w.dueAt).tone}` : ""}>{dueWords(w.dueAt).text}</span><div className="small muted">{dt(w.dueAt)}</div></> : "-"}</td>
            </tr>
          ))}</tbody>
        </table></div>}
      </section>
    </Page>
  );
}
