"use client";
import { t } from "@/lib/i18n";
import { useRouter } from "@/lib/nav";
import { useEffect, useState } from "react";
import { api, Case, ProcessDef, Version, Work } from "@/lib/api";
import { useLoad } from "@/lib/useLoad";
import { canCreate as mayCreate, useMyAccess } from "@/lib/access";
import { useMenuLabel } from "@/lib/app";
import { withTenant } from "@/lib/tenant";
import Dropdown from "@/components/Dropdown";
import { Err, Field, Page } from "@/components/ui";

export default function NewCase() {
  const r = useRouter();
  const acc = useMyAccess();
  const canCreate = (k: string) => mayCreate(acc, k);
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const [key, setKey] = useState("");
  const [asked, setAsked] = useState("");
  // the case type chosen on a home tile (?type=), read after mount: the first render has no URL
  useEffect(() => { const k = new URLSearchParams(location.search).get("type"); if (k) { setKey(k); setAsked(k); } }, []);
  const { data: vers } = useLoad(() => (key ? api.get<Version[]>(`/api/processes/${key}/versions`) : Promise.resolve([])), [key]);
  // fiscal years only matter for case types that publish one version per year
  const years = Array.from(new Set((vers ?? []).filter((v) => v.status === "published" && v.fiscalYear).map((v) => v.fiscalYear!))).sort();
  const byYear = years.length > 0;
  const [fy, setFy] = useState("");
  const [title, setTitle] = useState("");
  const [e, setE] = useState<string>();
  // one fiscal year to choose from: take it
  useEffect(() => { if (years.length === 1 && !fy) setFy(String(years[0])); }, [years.join(","), fy]); // eslint-disable-line react-hooks/exhaustive-deps
  // an old link to a case type that now belongs to an app
  const apps = acc?.caseTypes[key]?.apps;
  useEffect(() => { if (apps?.length === 1) location.replace(withTenant(`/a/${apps[0]}/cases/new?type=${encodeURIComponent(key)}`)); }, [apps, key]);
  const fixed = !!asked && asked === key && canCreate(key); // chosen on the menu or a tile: not asked again
  const typeName = (procs ?? []).find((p) => p.key === key)?.name ?? "";
  const heading = useMenuLabel("new", key || "-", fixed && typeName ? typeName : t("New case"));
  const start = () =>
    api.post<Case>("/api/cases", { processKey: key, fiscalYear: byYear ? Number(fy) : 0, title: title.trim() })
      // the first step is the person's own most of the time: open it at once
      .then(async (c) => {
        const mine = (await api.get<Work[]>("/api/work").catch(() => [] as Work[]) ?? []).find((w) => w.caseId === c.id);
        r.push(mine ? `/work/${mine.id}` : `/cases/${c.id}`);
      }).catch((x) => setE(x.message));
  return (
    <Page title={heading}>
      <div className="card narrow">
        {!fixed && <Field label={t("Case type")}>
          <Dropdown value={key} onChange={(v) => { setKey(v); setFy(""); }} options={(procs ?? []).filter((p) => canCreate(p.key)).map((p) => ({ value: p.key, label: p.name }))} />
        </Field>}
        {byYear && (
          <Field label={t("Fiscal year")}>
            <Dropdown value={fy} onChange={setFy} options={years.map((y) => ({ value: String(y), label: String(y) }))} />
          </Field>
        )}
        <Field label={`${t("Title")} (${t("optional")})`}><input value={title} placeholder={typeName ? `${typeName} ${new Date().toISOString().slice(0, 10)}` : ""} onChange={(e) => setTitle(e.target.value)} /></Field>
        <Err e={e} />
        <div className="bar"><button className="btn" disabled={!key || (byYear && !fy)} onClick={start}>{t("Create case")}</button></div>
      </div>
    </Page>
  );
}
