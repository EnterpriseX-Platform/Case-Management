"use client";
// A report written as a document: whoever reads it answers its questions and
// takes it along as a file; whoever owns it also changes it.
import { useEffect, useState } from "react";
import Link from "@/components/TLink";
import ReportPaper from "@/components/ReportPaper";
import { Err } from "@/components/ui";
import { api } from "@/lib/api";
import { useMyAccess } from "@/lib/access";
import { t } from "@/lib/i18n";
import { useRouter } from "@/lib/nav";
import { has, useSession } from "@/lib/useSession";
import type { ReportDoc } from "../doc";
import type { ReportTemplate } from "../model";
import DocBuilder from "./DocBuilder";
import Questions from "./Questions";

export const FORMATS = [["pdf", "PDF"], ["docx", "Word"], ["xlsx", "Excel"]] as const;

export function DocReport({ first }: { first: ReportTemplate }) {
  const [r, setR] = useState(first);
  const s = useSession(), acc = useMyAccess(), go = useRouter();
  const [edit, setEdit] = useState(false);
  const builds = has(s, "cm:admin") || acc?.areas.dashboards === "work" || acc?.areas.dashboards === "manage";
  const mine = !!s && builds && (r.owner === s.id || has(s, "cm:admin"));
  useEffect(() => { if (new URLSearchParams(location.search).get("edit") === "1") setEdit(true); }, []);
  const copy = () => api.post<ReportTemplate>(`/api/report-templates/${r.id}/copy`, { name: `${r.name} (${t("copy")})` }).then((x) => go.push(`/dashboards/reports/${x.id}?edit=1`));
  if (edit && mine) return <DocBuilder r={r} onChange={setR} onClose={() => setEdit(false)} onCopy={copy} />;
  return <Reader r={r} actions={<>{builds && <button className="btn-s" onClick={() => void copy()}>{t("Duplicate")}</button>}{mine && <button className="btn" onClick={() => setEdit(true)}>{t("Edit")}</button>}</>} />;
}

function Reader({ r, actions }: { r: ReportTemplate; actions: React.ReactNode }) {
  const [answers, setAnswers] = useState<Record<string, string>>({});
  const [doc, setDoc] = useState<ReportDoc>();
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState("");
  const live = (r.live ?? 0) > 0, key = JSON.stringify(answers);
  useEffect(() => {
    if (!live) return;
    let dead = false;
    api.post<ReportDoc>(`/api/report-templates/${r.id}/doc`, { answers }).then((x) => { if (!dead) { setDoc(x); setE(undefined); } }).catch((x) => !dead && setE(x.message));
    return () => { dead = true; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [r.id, r.rev, key]);
  const download = (f: string) => { setBusy(f); api.download(`/api/report-templates/${r.id}/doc?format=${f}`, { answers: doc?.answers ?? answers }).catch((x) => setE(x.message)).finally(() => setBusy("")); };
  return (
    <div className="page">
      <div className="crumb"><Link href="/dashboards/reports">{t("Reports")}</Link></div>
      <div className="page-head"><h1>{r.name}</h1><div className="actions">
        {live && <div className="rp-act" role="group" aria-label={t("Download")}>{FORMATS.map(([f, l]) => <button key={f} className="btn-s" disabled={!doc || !!busy} onClick={() => download(f)}>{busy === f ? t("Preparing…") : t(l)}</button>)}</div>}
        {actions}</div></div>
      {r.description && <p className="muted">{r.description}</p>}
      <Err e={e} />
      {!live ? <div className="wq-empty">{t("This report is a draft. People see it after you publish it.")}</div> : <>
        <Questions ask={r.ask} value={doc && !Object.keys(answers).length ? doc.answers : { ...doc?.answers, ...answers }} onChange={setAnswers} />
        {doc && <ReportPaper doc={doc} />}</>}
    </div>
  );
}
