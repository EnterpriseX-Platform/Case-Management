"use client";
import { t } from "@/lib/i18n";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { api, Case, ProcessDef, Version } from "@/lib/api";
import { useLoad } from "@/lib/useLoad";
import { canCreate as mayCreate, useMyAccess } from "@/lib/access";
import Dropdown from "@/components/Dropdown";
import { Err, Field, Page } from "@/components/ui";

export default function NewCase() {
  const r = useRouter();
  const acc = useMyAccess();
  const canCreate = (k: string) => mayCreate(acc, k);
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const [key, setKey] = useState("");
  // the case type chosen on a home tile (?type=), read after mount: the first render has no URL
  useEffect(() => { const k = new URLSearchParams(location.search).get("type"); if (k) setKey(k); }, []);
  const { data: vers } = useLoad(() => (key ? api.get<Version[]>(`/api/processes/${key}/versions`) : Promise.resolve([])), [key]);
  // fiscal years only matter for case types that publish one version per year
  const years = Array.from(new Set((vers ?? []).filter((v) => v.status === "published" && v.fiscalYear).map((v) => v.fiscalYear!))).sort();
  const byYear = years.length > 0;
  const [fy, setFy] = useState("");
  const [title, setTitle] = useState("");
  const [e, setE] = useState<string>();
  // one fiscal year to choose from: take it
  useEffect(() => { if (years.length === 1 && !fy) setFy(String(years[0])); }, [years.join(","), fy]); // eslint-disable-line react-hooks/exhaustive-deps
  const typeName = (procs ?? []).find((p) => p.key === key)?.name ?? "";
  const start = () =>
    api.post<Case>("/api/cases", { processKey: key, fiscalYear: byYear ? Number(fy) : 0, title: title.trim() })
      .then((c) => r.push(`/cases/${c.id}`)).catch((x) => setE(x.message));
  return (
    <Page title={t("New case")}>
      <div className="card narrow">
        <Field label={t("Case type")}>
          <Dropdown value={key} onChange={(v) => { setKey(v); setFy(""); }} options={(procs ?? []).filter((p) => canCreate(p.key)).map((p) => ({ value: p.key, label: p.name }))} />
        </Field>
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
