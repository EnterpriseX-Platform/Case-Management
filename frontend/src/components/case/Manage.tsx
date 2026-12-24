"use client";
// What whoever manages a case can do with it: give a step to somebody else,
// move the case to another step, cancel it.
import { useState } from "react";
import { api, Work, workChanged } from "@/lib/api";
import { t } from "@/lib/i18n";
import { loopLabel } from "@lowcode/core/format";
import { peopleOptions, usePeople } from "@lowcode/core/people";
import { said } from "@lowcode/core/said";
import Dropdown from "@lowcode/ui/Dropdown";
import Modal from "@lowcode/ui/Modal";
import { useDialog } from "@lowcode/ui/useDialog";
import { Err, Field } from "@/components/ui";

type P = { caseId: string; open: Work[]; nodes: { value: string; label: string }[]; who: (u?: string) => string; role: (r?: string) => string; onDone: (ok: string) => void };

function Reassign({ open, who, role, onDone, onClose }: Omit<P, "caseId" | "nodes"> & { onClose: () => void }) {
  usePeople();
  const [id, setId] = useState(open[0].id), [to, setTo] = useState(""), [e, setE] = useState<string>(), [busy, setBusy] = useState(false);
  const w = open.find((x) => x.id === id) ?? open[0], now = who(w.assignee) || role(w.role);
  // back to everybody who may take it, unless it lies there already
  const all = w.role && w.assignee ? [{ value: "role", label: `${t("Everyone with the role")} ${role(w.role) || t("Those responsible for this step")}` }] : [];
  const give = () => { setBusy(true); setE(undefined);
    api.post(`/api/work/${w.id}/reassign`, to === "role" ? { assignee: "", role: "" } : { assignee: to }).then(() => { workChanged(); onDone(t("The step was given on")); onClose(); }).catch((x) => { setE(said(x)); setBusy(false); }); };
  return <Modal title={t("Give the step to somebody else")} onClose={onClose} footer={<><button type="button" className="btn-s" onClick={onClose}>{t("Cancel")}</button><button type="button" className="btn" disabled={!to || busy} onClick={give}>{t("Give it to them")}</button></>}>
    <Err e={e} />
    {open.length > 1 && <Field label={t("Which step")}><Dropdown value={id} onChange={(x) => { if (x) { setId(x); setTo(""); } }} options={open.map((x) => ({ value: x.id, label: x.name + loopLabel(x.input, x.assignee), hint: [x.extra && t("Extra task"), who(x.assignee) || role(x.role)].filter(Boolean).join(", ") }))} /></Field>}
    <p className="small muted">{open.length === 1 && <><b>{w.name}{loopLabel(w.input, w.assignee)}</b><br /></>}{now && <>{t(w.assignee ? "Who has it" : "Who may take it")}: {now}. </>}{t("What was filled in so far stays with the step.")}</p>
    <Field label={t("Give it to")}><Dropdown placeholder={t("Choose a person")} value={to} onChange={(x) => setTo(x ?? "")} options={[...all, ...peopleOptions().filter((p) => p.value !== w.assignee)]} /></Field>
  </Modal>;
}

function Move({ caseId, open, nodes, onDone, onClose }: Pick<P, "caseId" | "open" | "nodes" | "onDone"> & { onClose: () => void }) {
  const [tok, setTok] = useState(open[0].tokenId), [to, setTo] = useState(""), [why, setWhy] = useState(""), [e, setE] = useState<string>(), [busy, setBusy] = useState(false);
  const move = () => { setBusy(true); setE(undefined);
    api.post(`/api/cases/${caseId}/move`, { token: tok, node: open.find((w) => w.tokenId === tok)?.node, to, reason: why.trim() }).then(() => { workChanged(); onDone(t("The case was moved")); onClose(); }).catch((x) => { setE(said(x)); setBusy(false); }); };
  return <Modal title={t("Move to another step")} onClose={onClose} footer={<><button type="button" className="btn-s" onClick={onClose}>{t("Cancel")}</button><button type="button" className="btn" disabled={!to || busy} onClick={move}>{t("Move")}</button></>}>
    <Err e={e} />
    <p className="small muted">{t("Whoever has the step now loses it, and what they wrote and did not send is lost.")}</p>
    {open.length > 1 && <Field label={t("Which step")}><Dropdown value={tok} onChange={(x) => x && setTok(x)} options={open.map((w) => ({ value: w.tokenId, label: w.name + loopLabel(w.input, w.assignee) }))} /></Field>}
    <Field label={t("Target step")}><Dropdown placeholder={t("Choose the step")} value={to} onChange={(x) => setTo(x ?? "")} options={nodes} /></Field>
    <Field label={`${t("Reason")} (${t("optional")})`}><input value={why} onChange={(x) => setWhy(x.target.value)} /></Field>
  </Modal>;
}

/** The links; only for who may, the server checks the same. */
export default function Manage(p: P) {
  const steps = p.open.filter((w) => !w.extra); // an added task stands at no step: there is nothing to move
  const [on, setOn] = useState<"" | "give" | "move">(""), [e, setE] = useState<string>(), dlg = useDialog(), shut = () => setOn("");
  const cancel = async () => {
    const reason = await dlg.prompt(t("Cancel case"), t("Reason for cancelling"), "", { ok: t("Cancel case"), danger: true });
    if (reason) api.post(`/api/cases/${p.caseId}/cancel`, { reason }).then(() => { workChanged(); p.onDone(t("The case was cancelled")); }).catch((x) => setE(said(x)));
  };
  return <>{dlg.node}<Err e={e} />
    {p.open.length > 0 && <><button type="button" className="link" onClick={() => setOn("give")}>{t(steps.length ? "Give the step to somebody else" : "Give the task to somebody else")}</button>
      {steps.length > 0 && <button type="button" className="link" onClick={() => setOn("move")}>{t("Move to another step")}</button>}</>}
    <button type="button" className="link danger" onClick={cancel}>{t("Cancel case")}</button>
    {on === "give" && <Reassign {...p} onClose={shut} />}{on === "move" && <Move {...p} open={steps} onClose={shut} />}
  </>;
}
