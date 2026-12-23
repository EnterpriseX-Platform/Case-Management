"use client";
// Letters of a case: what was issued, and what can be issued now.
import { useState } from "react";
import { api } from "@/lib/api";
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { CaseLetters as All, Issued } from "@/lib/letters";
import { useLoad } from "@lowcode/core/useLoad";
import Link from "./TLink";
import { Err } from "./ui";
import { useDialog } from "@lowcode/ui/useDialog";

export default function CaseLetters({ caseId }: { caseId: string }) {
  const { data, error, reload } = useLoad(() => api.get<All>(`/api/cases/${caseId}/letters`), [caseId]);
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  const dlg = useDialog();
  if (!data?.issued.length && !data?.offer.length) return error ? <Err e={error} /> : null;
  const run = (p: Promise<unknown>) => { setBusy(true); setE(undefined); p.then(reload).catch((x) => setE(x.message)).finally(() => setBusy(false)); };
  const end = async (x: Issued) => {
    const reason = await dlg.prompt(`${t("Withdraw letter")}: ${x.name} ${x.no}`, t("Reason"), "", { ok: t("Withdraw letter"), danger: true });
    if (reason) run(api.post(`/api/cases/${caseId}/letters/${x.id}/end`, { reason }));
  };
  // a second one of the same letter is issued with a reason only
  const issue = async (key: string, name: string, again?: boolean): Promise<void> => {
    const reason = again ? await dlg.prompt(`${t("Issue again")}: ${name}`, t("Why another one is needed. The one issued before still counts until it is withdrawn."), "", { ok: t("Issue again") }) : undefined;
    if (again && !reason) return;
    setBusy(true); setE(undefined);
    try { await api.post(`/api/cases/${caseId}/letters/${key}`, again ? { again, reason } : {}); reload(); }
    catch (x: any) { if (!again && x.body?.again) { setBusy(false); return issue(key, name, true); } setE(x.message); } // somebody else issued one a moment ago
    setBusy(false);
  };
  return (
    <section className="card">
      {dlg.node}<h3>{t("Letters")}</h3><Err e={e} />
      {data.issued.length > 0 && <ul className="lt-list">{data.issued.map((x) => (
        <li key={x.id} className={x.ended ? "muted" : ""}><div>{data.sealed ? <span title={t("your role may not print these cases")}>{x.name}</span> : <Link href={`/cases/${caseId}/letters/${x.id}`}>{x.name}</Link>}<div className="small muted">{[x.no, dt(x.at), x.byName, x.auto && t("issued by itself")].filter(Boolean).join(", ")}</div>
          {x.reason && !x.ended && <div className="small">{t("Issued again")}: {x.reason}</div>}
          {x.ended ? <div className="small">{t("Withdrawn")}: {x.why}</div> : x.public && <div className="small muted">{t("Also shown to who sent the case in")}</div>}</div>
          {x.mayEnd && <button className="link danger nw" disabled={busy} onClick={() => end(x)}>{t("Withdraw letter")}</button>}</li>))}</ul>}
      {data.offer.length > 0 && <ul className="lt-offer">{data.offer.map((o) => <li key={o.key}>
        <button className="btn-o" disabled={busy || !!o.missing?.length} onClick={() => issue(o.key, o.name, o.again)}>{t(o.again ? "Issue again" : "Issue")}: {o.name}</button>
        {!!o.missing?.length && <span className="small muted">{t("Not filled in yet")}: {o.missing.join(", ")}</span>}</li>)}</ul>}
    </section>
  );
}
