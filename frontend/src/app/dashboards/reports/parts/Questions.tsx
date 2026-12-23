"use client";
// What is asked before a report is run: the budget year, the organisation and
// the status. The answers count at once.
import { useEffect, useState } from "react";
import Dropdown from "@lowcode/ui/Dropdown";
import { fiscal, t } from "@/lib/i18n";
import { orgOptions } from "@lowcode/core/orgs";
import { STATUS } from "@lowcode/dashboards/model";
import { Ask, budgetYear } from "../doc";

export default function Questions({ ask, value, onChange }: { ask?: Ask[]; value: Record<string, string>; onChange: (v: Record<string, string>) => void }) {
  const [orgs, setOrgs] = useState<{ value: string; label: string }[]>([]);
  const wantsOrg = !!ask?.some((a) => a.kind === "org");
  useEffect(() => { if (wantsOrg) orgOptions().then(setOrgs).catch(() => {}); }, [wantsOrg]);
  if (!ask?.length) return null;
  const now = budgetYear(new Date());
  const years = Array.from({ length: 12 }, (_, i) => ({ value: String(now + 1 - i), label: fiscal(now + 1 - i) }));
  const put = (k: string, v: string) => onChange({ ...value, [k]: v });
  return (
    <div className="rp-ask" role="group" aria-label={t("Questions of the report")}>
      {ask.map((a) => a.kind === "year" ? <div key="year"><span>{t("Budget year")}</span><Dropdown options={years} value={value.year ?? ""} onChange={(v) => v && put("year", v)} /></div>
        : a.kind === "org" ? <div key="org"><span>{t("Organisation")}</span><Dropdown options={orgs} value={value.org ?? ""} placeholder="All organisations" onChange={(v) => put("org", v)} /></div>
        : <div key="status"><span>{t("Status")}</span><Dropdown options={STATUS.slice(0, 3).map((x) => ({ value: x.value, label: t(x.label) }))} value={value.status ?? ""} placeholder="All" onChange={(v) => put("status", v)} /></div>)}
    </div>
  );
}
