"use client";
// Changing the cluster: a dialog with the reason and the proof of who it is,
// and how far it is until it is done, also while the program that answers is
// replaced itself.
import { useState } from "react";
import { Command, State, Wrong } from "./bits";
import type { Polled } from "./usePoll";
import { useConfirmWho } from "@/components/ConfirmWho";
import { Field } from "@/components/ui";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import { Goal, howFar, partName, put, RollStep, trouble, Trouble, Workloads } from "@/lib/runtime";
import Modal from "@lowcode/ui/Modal";

/** Something that was started. sure: the server said so; start: the clock of this browser then. */
export type Acted = { title: string; goals: Goal[]; sure: boolean; start: number };

export function ActDialog({ title, ok, path, body, ready = true, blocked, children, onClose, onStarted, onRefused }: {
  title: string; ok: string; path: string; body: Record<string, unknown>; ready?: boolean; /** it cannot be done: only to read */ blocked?: boolean;
  children?: React.ReactNode; onClose: () => void; onStarted: (sure: boolean, steps?: RollStep[]) => void; /** the state on the screen may be old */ onRefused?: () => void;
}) {
  const [reason, setReason] = useState(""), [busy, setBusy] = useState(false), [e, setE] = useState<Trouble>(), who = useConfirmWho();
  const full = reason.trim().length >= 3;
  const go = async () => {
    setBusy(true); setE(undefined);
    try {
      const r = await who.send((proof) => api.post<{ started: boolean; steps?: RollStep[] }>(path, { ...body, reason: reason.trim() }, proof ? { "X-Confirm": proof } : undefined));
      if (r) onStarted(true, r.steps);
    } catch (x) {
      const w = trouble(x as Error);
      // no answer is no refusal: the cluster may have begun, so the page looks
      if (w.kind === "away") onStarted(false); else { setE(w); onRefused?.(); }
    } finally { setBusy(false); }
  };
  return <><Modal title={title} onClose={onClose} footer={<><button className="btn-o" onClick={onClose}>{t(blocked ? "Close" : "Cancel")}</button>
    {!blocked && <button className="btn" disabled={busy || !ready || !full} onClick={go}>{ok}</button>}</>}>
    {children}
    {!blocked && <Field label={t("Why")} hint={t("At least 3 letters. The reason and your name are kept in the audit log and in the cluster.")}><textarea rows={2} maxLength={500} required value={reason} onChange={(x) => setReason(x.target.value)} /></Field>}
    <Wrong e={e} />
  </Modal>{who.node}</>;
}

export function Progress({ a, p, namespace, onClose, onOpen }: { a: Acted; p: Polled<Workloads>; namespace?: string; onClose: () => void; onOpen: (id: string) => void }) {
  // an answer to a question sent before the start still tells the old state
  const d = p.data && p.asked >= a.start ? p.data : undefined, far = d && howFar(d.items, a.goals, d.at), self = a.goals.some((g) => g.self), done = far?.state === "done", failed = far?.state === "failed";
  const lost = !done && p.trouble && (p.trouble.kind === "gone" || p.trouble.kind === "other"), away = !done && !lost && !!p.trouble;
  const undo = a.goals.find((g) => g.self);
  return <section className="ru-act" aria-live="polite">
    <h2>{a.title}</h2>
    {!a.sure && !done && <p>{t("The answer to your request did not arrive, so it is not certain that the change began. The page looks in the cluster.")}</p>}
    <table className="tbl ru-t"><tbody>{(far?.parts ?? a.goals.map((g) => ({ id: `${g.kind}/${g.name}`, name: partName(g.name), state: "going" as const, text: t("Just started") }))).map((x) => <tr key={x.id}>
      <td><button className="link" onClick={() => onOpen(x.id)}>{x.name}</button></td>
      <td><State h={x.state === "done" ? { tone: "ok", word: t("Done") } : x.state === "failed" ? { tone: "bad", word: t("Did not work") } : { tone: "busy", word: t("In progress") }} /></td><td>{x.text}</td></tr>)}</tbody></table>
    {away && <p>{t(self ? "The program that gives these answers is being replaced itself, so for a moment there are none. This is expected; the page keeps asking." : "The system does not answer just now.")}{!self && ` ${t("The page keeps asking.")}`}</p>}
    {lost && (undo ? <><p>{t("The version in use now does not have this page, or it is not turned on there. Whether the change is complete can only be seen in the cluster. This brings the version from before back:")}</p>
      <Command text={`kubectl -n ${namespace ?? "<namespace>"} rollout undo deployment/${undo.name}`} /></> : <Wrong e={p.trouble} />)}
    {failed && <p>{t("Copies that ran before go on as long as they can. Look at the log of the new copy, or go back to a version that worked.")}</p>}
    {(done || failed || lost) && <button className="btn-o" onClick={onClose}>{t("Close")}</button>}
  </section>;
}

export function RestartDialog({ kind, name, from, onClose, onStarted, onRefused }: { kind: string; name: string; from: number; onClose: () => void; onStarted: (sure: boolean) => void; onRefused: () => void }) {
  return <ActDialog title={put(t("Restart {part}"), { part: partName(name) })} ok={t("Restart")} path={`/api/platform/runtime/workloads/${kind}/${name}/restart`} body={{ from }} onClose={onClose} onStarted={onStarted} onRefused={onRefused}>
    <p>{t("The copies are replaced one after the other. The version stays the same. A part with a single copy can be away for a moment.")}</p></ActDialog>;
}
