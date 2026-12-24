"use client";
// The first thing on the page of a case: what is happening now, who has it,
// until when, and what the reader can do. The stages stand under it.
import Link from "@/components/TLink";
import Face from "@/components/Person";
import StageBar from "@/components/StageBar";
import type { ActionView, Case, CaseWait, Repeated, StageView, Work } from "@/lib/api";
import { useQueueNames } from "@/lib/queues";
import { waitWords } from "@/lib/waits";
import { dueWords } from "@/lib/when";
import { dt, loopLabel } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import Icon from "@lowcode/ui/Icon";

export function Due({ at }: { at?: string }) {
  if (!at) return <><b>{t("No due date")}</b></>;
  const w = dueWords(at);
  return <><b className={w.tone ? `due-${w.tone}` : ""}>{w.text}</b><span className="small muted">{dt(at)}</span></>;
}

type P = {
  c: Case; open: Work[]; /** the steps of these that the reader does */ mine: Work[]; who: (u?: string) => string; /** a role in words, "" when it has none */ role: (r?: string) => string; stages: StageView[]; actions: ActionView[];
  /** what goes on by itself, and when */ waits: CaseWait[]; /** steps that come back by the calendar */ rounds?: Repeated[]; /** sub-cases still running */ kids: number; why?: string; ended?: string;
  onAct: (a: ActionView) => void; /** not there when the case type has no discussion */ onTalk?: () => void; /** what can be done with a closed case */ closed?: React.ReactNode;
};

export default function Lead({ c, open, mine, who, role, stages, actions, waits, rounds, kids, why, ended, onAct, onTalk, closed }: P) {
  // a task somebody added never stands before a step
  const steps = open.filter((w) => !w.extra), own = mine.filter((w) => !w.extra);
  const running = c.status === "running", first = own[0] ?? steps[0] ?? mine[0] ?? open[0], rest = open.filter((w) => w !== first), me = !!first && mine.includes(first);
  const go = (w: Work) => t(w.extra ? "Do this task" : "Do this step");
  const queueName = useQueueNames();
  const holder = (w: Work) => who(w.assignee) || role(w.role) || queueName(w.queue);
  const all = waitWords(waits, rounds, kids), lead = first ? undefined : all[0], beside = first ? all : all.slice(1);
  const acts = actions.filter((a) => a.allowed);
  const state = !running ? c.status : me ? "me" : first ? "wait" : "auto";
  const END: Record<string, [string, string]> = { completed: ["check", "This case is finished"], cancelled: ["close", "This case was cancelled"], failed: ["close", "This case stopped with an error"] };
  return (
    <section className={`card cl cl-${state}`} aria-label={t("What happens now")}>
      <div className="cl-now">
        {first && running ? <>
          <div className="cl-step">
            <p>{t(me ? "It is your turn" : first.extra ? "Extra task" : "Now at the step")}</p>
            <h2>{first.name}{loopLabel(first.input, first.assignee)}</h2>
          </div>
          <dl className="cl-who">
            {!(me && first.assignee) && <div><dt>{t(first.assignee ? "Who has it" : "Who may take it")}</dt><dd className="cl-p"><Face name={who(first.assignee)} /><b>{holder(first) || t("Those responsible for this step")}</b></dd></div>}
            <div><dt>{t("Due")}</dt><dd><Due at={first.dueAt} /></dd></div>
          </dl>
        </> : running ? <div className="cl-step">
          <p>{t("Nobody has to do anything now")}</p>
          <h2>{lead?.text ?? (kids ? `${t("Waiting for its sub-cases")} (${kids})` : t("The system goes on by itself"))}</h2>
          {lead?.until && <p className="cl-until">{t("Goes on by itself on")} <b>{dt(lead.until)}</b></p>}
        </div> : <div className="cl-step cl-end">
          <span className="cl-mark" aria-hidden><Icon name={END[c.status]?.[0] ?? "flag"} size={22} /></span>
          <div><h2>{t(END[c.status]?.[1] ?? "This case is closed")}</h2><p>{ended && dt(ended)}{why && <span className="cl-why">{why}</span>}</p></div>
        </div>}
        <div className="cl-do">
          {me && <Link className="btn" href={`/work/${first.id}`}>{go(first)}</Link>}
          {acts.map((a) => <button key={a.key} type="button" className="btn-o" onClick={() => onAct(a)}>{a.label}</button>)}
          {running && first && !me && onTalk && <button type="button" className={acts.length ? "btn-s" : "btn-o"} onClick={onTalk}>{t("Write to those who work on it")}</button>}
          {!running && closed}
        </div>
      </div>
      {running && rest.length > 0 && <ul className="cl-more" aria-label={t("Going on at the same time")}>
        {rest.slice(0, 5).map((w) => { const my = mine.includes(w), d = w.dueAt ? dueWords(w.dueAt) : undefined; return (
          <li key={w.id}><Face name={who(w.assignee)} size={24} /><span><b>{w.name}</b>{loopLabel(w.input, w.assignee)}{w.extra && <span className="muted">{t("Extra task")}</span>}<span className="muted">{holder(w) || t("Those responsible for this step")}</span></span>
            {d && <span className={"small " + (d.tone ? `due-${d.tone}` : "muted")} title={dt(w.dueAt)}>{d.text}</span>}{my && <Link className="btn-s" href={`/work/${w.id}`}>{go(w)}</Link>}</li>); })}
        {rest.length > 5 && <li className="small muted">{t("and")} {rest.length - 5} {t("more")}</li>}
      </ul>}
      {running && beside.length > 0 && <ul className="cl-more" aria-label={t("The case also waits for")}>{beside.slice(0, 5).map((x, i) => <li key={i}><Icon name="clock" size={20} /><span><b>{x.text}</b>{x.until && <span className="muted">{t("Goes on by itself on")} {dt(x.until)}</span>}</span></li>)}</ul>}
      <StageBar stages={stages} />
    </section>
  );
}
