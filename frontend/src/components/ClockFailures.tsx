"use client";
// Cases the clock could not open: why, and what to do about each.
import { useState } from "react";
import { Err } from "@/components/ui";
import { api, workChanged } from "@/lib/api";
import type { ClockRun } from "@/lib/clock";
import { t } from "@/lib/i18n";
import { why } from "@/lib/say";
import { dt } from "@lowcode/core/format";
import { said } from "@lowcode/core/said";
import { useDialog } from "@lowcode/ui/useDialog";

/** Those that failed; none for who may not look after them. */
export const clockRuns = () => api.get<ClockRun[] | null>("/api/clock-runs").then((x) => x ?? [], () => [] as ClockRun[]);

export default function ClockFailures({ runs, reload }: { runs: ClockRun[]; reload: () => void }) {
  const dlg = useDialog(), [e, setE] = useState<string>(), [busy, setBusy] = useState("");
  const act = (x: ClockRun, what: "again" | "leave", reason?: string) => {
    setBusy(x.id); setE(undefined);
    api.post(`/api/clock-runs/${x.id}/${what}`, reason ? { reason } : {}).then(workChanged).catch((y) => setE(said(y))).finally(() => { setBusy(""); reload(); });
  };
  const leave = async (x: ClockRun) => { const reason = await dlg.prompt(t("Leave it out"), t("Reason"), "", { ok: t("Leave it out") }); if (reason) act(x, "leave", reason); };
  if (!runs.length && !e) return null;
  return <section className="card mt">
    {dlg.node}
    <h2>{t("Cases that were not opened")}</h2>
    <Err e={e} />
    {runs.length > 0 && <div className="tbl-fit"><table className="tbl st">
      <thead><tr><th>{t("At")}</th><th>{t("Case type")}</th><th>{t("For")}</th><th>{t("Error")}</th><th /></tr></thead>
      <tbody>{runs.map((x) => <tr key={x.id}>
        <td className="nw">{dt(x.at)}</td><td>{x.name}{x.ruleName && <div className="small muted">{x.ruleName}</div>}</td><td>{x.target === "*" ? t("All") : x.targetName || (x.target === "-" ? t("One case") : x.target)}</td><td className="in-m">{why(x.error ?? "")}</td>
        <td className="nw"><button type="button" className="btn-s" disabled={busy === x.id} onClick={() => act(x, "again")}>{t("Try again")}</button> <button type="button" className="link" disabled={busy === x.id} onClick={() => leave(x)}>{t("Leave it out")}</button></td>
      </tr>)}</tbody>
    </table></div>}
  </section>;
}
