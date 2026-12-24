"use client";
// What can be done with a closed case: open it again at one of its steps, or
// begin a new one from it. Nothing stands here for who may do neither.
import { useState } from "react";
import Link from "@/components/TLink";
import { Err, Field } from "@/components/ui";
import { api, workChanged, type Case } from "@/lib/api";
import { t } from "@/lib/i18n";
import { said } from "@lowcode/core/said";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import Modal from "@lowcode/ui/Modal";

type View = { may: boolean; why?: string; until?: string; steps?: { node: string; name: string; stage?: string }[] | null; /** id: only of one the reader may see */ continuedBy?: { id?: string; number: string }[] | null; continue?: boolean };

export default function Reopen({ c, may, stage, onDone }: { c: Case; /** the right, from the page of the case */ may?: boolean; stage: (key?: string) => string; onDone: (ok: string) => void }) {
  const { data } = useLoad(() => api.get<View>(`/api/cases/${c.id}/reopen`).catch(() => undefined), [c.id, c.updatedAt]);
  const [open, setOpen] = useState(false);
  if (!data) return null;
  return <>
    {may && data.may && !!data.steps?.length && <button type="button" className="btn-o" onClick={() => setOpen(true)}>{t("Open the case again")}</button>}
    {data.continue && <Link className="btn-o" href={`/cases/new?type=${encodeURIComponent(c.processKey)}&from=${c.id}`}>{t("Open a new one from this")}</Link>}
    {open && <Again c={c} x={data} stage={stage} onClose={() => setOpen(false)} onDone={() => { setOpen(false); onDone(t("The case is open again")); }} />}
  </>;
}

function Again({ c, x, stage, onClose, onDone }: { c: Case; x: View; stage: (key?: string) => string; onClose: () => void; onDone: () => void }) {
  const steps = x.steps ?? [], later = x.continuedBy ?? [];
  const [to, setTo] = useState(steps.length === 1 ? steps[0].node : ""), [why, setWhy] = useState(""), [e, setE] = useState<string>(), [busy, setBusy] = useState(false);
  const go = () => { setBusy(true); setE(undefined);
    api.post(`/api/cases/${c.id}/reopen`, { to, reason: why.trim() }).then(() => { workChanged(); onDone(); }).catch((y) => { setE(said(y)); setBusy(false); }); };
  return <Modal title={t("Open the case again")} onClose={onClose} footer={<><button type="button" className="btn-s" onClick={onClose}>{t("Cancel")}</button><button type="button" className="btn" disabled={!to || !why.trim() || busy} onClick={go}>{t("Open again")}</button></>}>
    <Err e={e} />
    {later.map((y) => <p key={y.number}>{t("Continued by")} {y.id ? <Link href={`/cases/${y.id}`}>{y.number}</Link> : y.number}</p>)}
    <Field label={t("Goes on from")}><Dropdown required value={to} placeholder={t("Choose the step")} options={steps.map((s) => ({ value: s.node, label: s.name, hint: stage(s.stage) || undefined }))} onChange={(v: string) => setTo(v ?? "")} /></Field>
    <Field label={t("Reason")}><textarea rows={3} maxLength={2000} value={why} onChange={(v) => setWhy(v.target.value)} /></Field>
  </Modal>;
}
