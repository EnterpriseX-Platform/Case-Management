"use client";
// Deciding what is ticked in the work list: approve or send back with one
// reason and, where a step asks for it, one proof of who it is. Afterwards the
// list says how it went for each.
import { useState } from "react";
import { api, workChanged } from "@/lib/api";
import { t } from "@/lib/i18n";
import Link from "./TLink";
import Modal from "@lowcode/ui/Modal";
import { useConfirmWho } from "./ConfirmWho";
import { Err } from "./ui";

export type Pick = { id: string; case: string; title?: string; step: string; back?: boolean };
type Went = { id: string; case?: string; title?: string; error?: string; to?: string };

export default function DecideMany({ picked, clear, onDone }: { picked: Pick[]; clear: () => void; onDone: () => void }) {
  const [how, setHow] = useState<"approve" | "back">();
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [e, setE] = useState<string>();
  const [went, setWent] = useState<Went[]>();
  const who = useConfirmWho();
  // what cannot be sent back stays out, and the person is told
  const these = how === "back" ? picked.filter((x) => x.back) : picked, left = picked.length - these.length;
  const shut = () => { setHow(undefined); setE(undefined); setReason(""); };
  const go = async () => {
    setBusy(true); setE(undefined);
    try {
      const r = await who.send((proof) => api.post<Went[]>("/api/work/decide", { ids: these.map((x) => x.id), back: how === "back", reason }, proof ? { "X-Confirm": proof } : undefined));
      if (r) { setWent(r); shut(); clear(); onDone(); workChanged(); }
    } catch (x) { setE((x as Error).message); } finally { setBusy(false); }
  };
  const bad = (went ?? []).filter((x) => x.error);
  return <>
    {who.node}
    {picked.length > 0 && <div className="fl-many" role="region" aria-label={t("Chosen work")}>
      <b aria-live="polite">{t("Chosen")} {picked.length}</b>
      <button className="btn" onClick={() => setHow("approve")}>{t("Approve selected")}</button>
      {picked.some((x) => x.back) && <button className="btn-o" onClick={() => setHow("back")}>{t("Send back selected")}</button>}
      <button className="link" onClick={clear}>{t("Choose none")}</button>
    </div>}
    {how && <Modal title={`${t(how === "back" ? "Send back selected" : "Approve selected")} (${these.length})`} onClose={shut} footer={<>
      <button className="btn-o" onClick={shut}>{t("Cancel")}</button>
      <button className={how === "back" ? "btn danger-fill" : "btn"} disabled={busy || (how === "back" && !reason.trim())} onClick={go}>{t(how === "back" ? "Send back" : "Approve")}</button></>}>
      <div className="fl-many-l"><table className="tbl"><thead><tr><th>{t("Case no.")}</th><th>{t("Case")}</th><th>{t("Step")}</th></tr></thead>
        <tbody>{these.map((x) => <tr key={x.id}><td className="nw">{x.case}</td><td>{x.title}</td><td>{x.step}</td></tr>)}</tbody></table></div>
      {left > 0 && <p className="small muted">{t("Cannot be sent back and stay as they are")}: {left}</p>}
      <label className="fld"><span className="fld-l">{t(how === "back" ? "What must be changed, the same for all" : "Remark, the same for all (if any)")}{how === "back" && " *"}</span>
        <textarea rows={3} maxLength={5000} value={reason} onChange={(x) => setReason(x.target.value)} /></label>
      <Err e={e} />
    </Modal>}
    {went && <Modal title={t("How it went")} onClose={() => setWent(undefined)} footer={<button className="btn" onClick={() => setWent(undefined)}>{t("Close")}</button>}>
      <p role="status">{t("Done")}: {went.length - bad.length}, {t("Not done")}: {bad.length}</p>
      <div className="fl-many-l"><table className="tbl"><thead><tr><th>{t("Case")}</th><th>{t("Result")}</th></tr></thead>
        <tbody>{[...bad, ...went.filter((x) => !x.error)].map((x) => <tr key={x.id}><td>{x.case ?? "—"}<div className="small muted">{x.title}</div></td>
          <td>{x.error ? <><span className="ferr">{t(x.error.replace(/^[a-z ]+: /, ""))}</span> <Link className="small" href={`/work/${x.id}`}>{t("Open")}</Link></> : x.to ? `${t("Sent back to")} ${x.to}` : t("Approved")}</td></tr>)}</tbody></table></div>
    </Modal>}
  </>;
}
