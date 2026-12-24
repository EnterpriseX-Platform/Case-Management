"use client";
// One piece of work: what it is about, the form, and the answer. Everything
// that only informs (all case details, the history) is folded away below.
import { t } from "@/lib/i18n";
import Link from "@/components/TLink";
import { useParams, useRouter } from "@/lib/nav";
import { useEffect, useMemo, useState } from "react";
import { useAbout } from "@/lib/app";
import { api, ApiError, Audit, BackStep, Can, Case, DataFieldDef, DataRuleDef, Form, GroupState, Repeated, Screen, Version, Work, workChanged } from "@/lib/api";
import { useDialog } from "@lowcode/ui/useDialog";
import CaseData from "@/components/CaseData";
import { dt, loopLabel, overdue } from "@lowcode/core/format";
import { useLoad } from "@lowcode/core/useLoad";
import { useSession } from "@/lib/useSession";
import ScreenRenderer, { formLeads } from "@/components/ScreenRenderer";
import { ScoreResult } from "@/components/Scores";
import TaskForm from "@/components/TaskForm";
import { ExtraAnswer } from "@/components/case/Extra";
import Rounds from "@/components/case/Rounds";
import Request, { useHandedIn } from "@/components/case/Request";
import type { ExtraAsked, HeldBy } from "@/lib/extra";
import { shownHere } from "@/lib/request";
import { mayTake, useMyAccess } from "@/lib/access";
import { asksNothing, still } from "@lowcode/forms/formcalc";
import { Point, repeats } from "@lowcode/forms/differences";
import { readQueue, writeQueue } from "@/lib/workQueue";
import { Err, Page, Status } from "@/components/ui";

type WorkView = { work: Work; sendBy?: string; canTake?: boolean; form?: Form; screen?: Screen; vars?: Record<string, any>; callback?: string; fields?: DataFieldDef[] | null; rules?: DataRuleDef[] | null; sendBack?: BackStep[] | null; group?: GroupState | null; reasons?: string[]; points?: Point[]; corrected?: Point[]; others?: string[]; /** finished: what was written here, where the case holds later words */ own?: Record<string, unknown>; can?: Can; repeats?: Repeated[] | null; /** of a task somebody added */ extra?: ExtraAsked | null; /** added tasks this step waits for */ heldBy?: HeldBy[] | null };
type CaseView = { case: Case; audit: Audit[]; version: Version; children: Case[]; people?: Record<string, string> | null };

export default function TaskPage() {
  const { id } = useParams<{ id: string }>();
  const r = useRouter();
  const s = useSession();
  const { data, error, reload } = useLoad(() => api.get<WorkView>(`/api/work/${id}`), [id]);
  const [flash, setFlash] = useState("");
  const [e, setE] = useState<string>();
  const dlg = useDialog();
  useEffect(() => { try { setFlash(sessionStorage.getItem("cm.flash") ?? ""); sessionStorage.removeItem("cm.flash"); } catch { /* storage blocked */ } }, [id]);
  const caseId = data?.work.caseId;
  const { data: readCv, error: noCase, reload: readCase } = useLoad(() => (caseId ? api.get<CaseView>(`/api/cases/${caseId}`).catch((x) => { if (x instanceof ApiError && (x.status === 403 || x.status === 404)) return undefined; throw x; }) : Promise.resolve(undefined)), [caseId]);
  const cv = readCv?.case.id === caseId ? readCv : undefined, lostCase = !!noCase && !cv; // not that of the work before
  useAbout(cv?.case.processKey);
  const { sent, error: unsent, again: readSent } = useHandedIn(data?.work), take = useMyAccess();
  // a form that was sent and is gone counts as not read: nobody decides on half a request
  const unread = unsent || (sent?.forms.some((f) => f.lost) ? "lost" : ""), again = () => { readSent(); reload(); };
  // what the case holds under the same name is no answer to an added task
  const others = useMemo(() => (data?.work.extra ? (data.form?.schema.fields ?? []).filter((f) => !still(f)).map((f) => f.key) : data?.others), [data?.work, data?.form, data?.others]);
  const here = useMemo(() => shownHere(data?.form?.schema.fields, others), [data?.form, others]);
  // the form shows these itself
  const asked = useMemo(() => new Set((data?.form?.schema.fields ?? []).filter((f) => !f.readOnly).map((f) => f.key)), [data?.form]);

  if (!data) return <Page title={t("Work")}><Err e={error} /></Page>;
  const w = data.work;
  const done = w.status === "done" || w.status === "cancelled";

  // somebody else is on it: say who before anything is typed
  const taken = !done && !!w.assignee && w.assignee !== s?.id;
  // the list this was opened from: finishing one piece of work opens the next
  const queue = readQueue();
  const at = queue ? queue.indexOf(w.id) : -1;
  const near = (step: number) => (queue && at >= 0 ? queue[at + step] : undefined);
  const finished = (m: string) => {
    try { sessionStorage.setItem("cm.flash", m); } catch { /* storage blocked */ }
    const next = near(1) ?? near(-1);
    writeQueue((queue ?? []).filter((x) => x !== w.id));
    r.push(next ? `/work/${next}` : "/home");
  };

  const holder = cv?.people?.[w.assignee ?? ""] ?? w.assignee ?? "";
  const takeOver = async () => {
    if (!(await dlg.confirm(t("Take over this work?"), { ok: t("Take over"), body: <p>{t("It moves from {name} to you, with what was filled in so far. {name} is told.").replaceAll("{name}", holder)}</p> }))) return;
    api.post(`/api/work/${w.id}/take`).then(() => { setE(undefined); workChanged(); reload(); }).catch((x) => setE(x.message));
  };

  const mine = data.form?.schema?.fields ?? [], short = !w.note && mine.filter((x) => !still(x)).length <= 4;
  // the form brings along pages to read: they are what is decided on, earlier forms stay folded
  const at0 = data.form?.schema?.pages ?? [], on = (k: string) => mine.filter((x) => (x.page ?? at0[0]?.key) === k && !asksNothing(x));
  const ownRead = at0.some((p) => on(p.key).length > 0 && on(p.key).every(still)) && at0.some((p) => on(p.key).some((x) => !still(x)));
  // a step without fields to read still needs the case in front of the person
  const x = w.extra, bare = (!mine.length || !!x) && !!sent && !sent.forms.length;
  const voting = !!data.group && !data.group.done; // a step after a group is an ordinary one
  const deciding = !!w.decision || voting || ownRead || (short && (!!sent?.forms.length || !!unread));
  // read on the left and answer on the right, unless the designer put a figure or an outside page beside the form
  const may = !done && !taken && w.ui !== "external" && formLeads(data.screen), waits = may && (!!w.decision || voting || ownRead || short) && !sent && !unread;
  // a table of marks needs the whole width: what is decided on stands above it
  const wide = data.group?.score?.look === "table" && !data.group.done && !data.group.score.chairs;
  const beside = may && !wide && deciding && (bare || ownRead || !!unread || !!sent?.forms.length);
  const request = (
    <>
      <Request title={w.caseTitle} fields={data.fields} vars={data.vars} sent={sent} skip={here} asked={asked} deciding={deciding && !(beside && ownRead)} beside={beside}>
        {data.group && (!done || data.group.score?.after) && <GroupLine g={data.group} at={Number((w.input as any)?.loopCounter ?? 0)} />}
      </Request>
      {unread && <div className="err tf-lost" role="alert"><span>{t("What was handed in could not be read")}</span><button type="button" className="btn-o" onClick={again}>{t("Try again")}</button></div>}
      {lostCase && <div className="err tf-lost" role="alert"><span>{t("The case could not be read")}</span><button type="button" className="btn-o" onClick={readCase}>{t("Try again")}</button></div>}
      {bare && w.ui !== "external" && <CaseData fields={data.fields} vars={data.vars} />}
    </>
  );

  let body: React.ReactNode;
  if (w.ui === "external") {
    const src = w.url ? `${w.url}${w.url.includes("?") ? "&" : "?"}callback=${encodeURIComponent(data.callback ?? "")}&case=${w.caseNumber}` : "";
    body = (
      <div>
        {w.embed ? <iframe className="ext" src={src} title={w.name} />
          : <a className="btn" href={src} target="_blank" rel="noreferrer">{t("Open external screen")}</a>}
        <div className="muted small">{t("This step completes when the external system calls back")}</div>
        {!done && <div className="bar"><button className="btn-s" onClick={reload}>{t("Refresh status")}</button></div>}
      </div>
    );
  } else if (x && done) {
    body = w.status === "done" ? <ExtraAnswer x={{ ...data.extra, form: data.form }} caseId={w.caseId} />
      : <div className="warn">{t(x.backBy && !x.backBy.startsWith("system:") ? "The task was taken back" : "It ended with the case")}{x.backWhy && `: ${x.backWhy}`}</div>;
  } else {
    body = (
        <TaskForm key={w.id + (taken ? ":read" : "")} work={w} form={data.form} vars={data.own ? { ...data.vars, ...data.own } : data.vars} rules={x ? undefined : data.rules ?? undefined} me={s?.id ?? ""} readOnly={done || taken} back={data.sendBack ?? undefined} reasons={data.reasons} points={data.points} corrected={data.corrected} group={data.group ?? undefined} others={others} heldBy={data.heldBy ?? undefined} mayPrint={!x && (data.can?.print ?? mayTake(take, "print", cv?.case.processKey))} read={beside ? request : undefined} unread={(!!unread || lostCase) && deciding}
          onHeld={(mine) => { if (!mine) r.push(queue ? "/work" : "/home"); }} onDone={(m) => finished(`${w.caseTitle || w.caseNumber}, ${m}`)} />
    );
  }

  return (
    <Page kind="task" over={x ? t("Extra task") : undefined} title={w.name + (w.input?.round ? loopLabel(w.input, w.assignee) : "")} crumb={{ href: queue ? "/work" : "/home", label: `← ${t("Back to my work")}` }}
      actions={<>{queue && at >= 0 && queue.length > 1 && <span className="tf-nth small">
          <button className="link" disabled={!near(-1)} onClick={() => r.push(`/work/${near(-1)}`)} aria-label={t("Previous work")}>‹</button>
          {at + 1}/{queue.length}
          <button className="link" disabled={!near(1)} onClick={() => r.push(`/work/${near(1)}`)} aria-label={t("Next work")}>›</button></span>}
        {w.dueAt && !done && <span className={"small" + (overdue(w.dueAt) ? " late-t" : " muted")}>{t("Due")} {dt(w.dueAt)}</span>}{data.sendBy && !done && <span className={"small" + (overdue(data.sendBy) ? " late-t" : "")}>{t(overdue(data.sendBy) ? "Could be sent in until" : "Send in by")} {dt(data.sendBy)}</span>}{(done || taken) && <Status s={w.status} />}</>}>
      {flash && <div className="ok" role="status">{flash}</div>}
      {dlg.node}<Err e={e} />
      {taken && <div className="warn tf-taken"><span>{holder} {t("is working on this")}</span>{data.canTake && <button className="btn-o" onClick={takeOver}>{t("Take over")}</button>}</div>}
      {w.note && !done && <div className="tf-asked"><b>{cv?.people?.[w.noteBy ?? ""] ?? w.noteBy} {t("sent this back to be changed")}</b>{!repeats(w.note, data.points ?? []) && <p>{w.note}</p>}
        <span className="small muted">{t("When you submit, it returns straight to them.")}</span></div>}
      {data.extra && <div className="tf-asked"><b>{t("Added by")} {data.extra.byName}</b>{data.extra.ask && <p>{data.extra.ask}</p>}
        <span className="small muted">{dt(data.extra.at)}{data.extra.beforeName && !done && `, ${t("“{step}” waits for this").replace("{step}", data.extra.beforeName)}`}</span></div>}
      {!!w.input?.round && <Rounds list={(data.repeats ?? []).filter((x) => x.node === w.node)} mine={[]} />}
      {!beside && !waits && request}
      {!waits && <ScreenRenderer screen={data.screen ?? undefined} fold lead={beside}
        ctx={{ form: body, c: cv?.case, version: cv?.version, audit: cv?.audit ?? [], children: cv?.children ?? [], vars: data.vars, fields: data.fields, people: cv?.people ?? {} }} />}
      <div className="small"><Link href={`/cases/${w.caseId}`}>{t("Open the whole case")} {w.caseNumber}</Link></div>
    </Page>
  );
}

/** Where a group step stands: a vote says how many answered, levels show who said what before. */
function GroupLine({ g, at }: { g: GroupState; at: number }) {
  const said = (g.before ?? []).map((a, i) => <div key={i} className="small"><b>{a.level ?? a.who}</b> {a.level && a.level !== a.who ? a.who : ""}, {t(a.approved === false ? "Rejected" : "Approved")}{a.text ? `, “${a.text}”` : ""}{a.at ? <span className="muted">, {dt(a.at)}</span> : null}</div>);
  if (g.score && g.done) return <div className="tf-group"><b>{g.step}</b><ScoreResult s={g.score} /></div>;
  if (g.score?.tally && !g.score.chairs) return <div className="tf-group"><b>{g.step ?? t("Committee")}</b> {t("Answered")} {g.answered}/{g.total}<ScoreResult s={g.score} going /></div>;
  if (g.score?.after && !g.score.chairs) return <div className="tf-group"><b>{t("Committee")}</b> {t("Answered")} {g.answered}/{g.total}</div>;
  if (g.kind === "score") return g.score?.chairs ? null : <div className="tf-group"><b>{t("Committee")}</b> {t("Answered")} {g.answered}/{g.total}<span className="small muted">{t("Nobody sees your points until the scoring is over.")}</span></div>;
  if (g.done) return <div className="tf-group"><b>{g.step}</b> {t("Approved")} {(g.before ?? []).filter((a) => a.approved !== false).length}/{g.total}{said}</div>;
  if (g.kind === "vote") return <div className="tf-group"><b>{t("Committee")}</b> {t("Answered")} {g.answered}/{g.total}<span className="small muted">{t("Nobody sees your answer until the vote is over.")}</span></div>;
  return (
    <div className="tf-group">
      {(g.levels?.length ?? 0) > 1 && <ol className="tf-levels">{g.levels!.map((l, i) => <li key={i} className={i < at ? "done" : i === at ? "on" : ""} aria-current={i === at ? "step" : undefined}>{l}</li>)}</ol>}
      {said}
    </div>
  );
}
