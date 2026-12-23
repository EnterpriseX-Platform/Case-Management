"use client";
// Full-text search across the cases the person may view.
import DateInput from "@/components/DateInput";
import { t } from "@/lib/i18n";
import Link from "@/components/TLink";
import { useRouter, useSearchParams } from "@/lib/nav";
import { Suspense, useEffect, useState } from "react";
import { api, ProcessDef, SearchHit } from "@/lib/api";
import { dt } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import Dropdown from "@/components/Dropdown";
import { Empty, Err, Page, Status } from "@/components/ui";

const STATUSES = [["running", "In progress"], ["completed", "Completed"], ["cancelled", "Cancel"], ["failed", "Failed"]];

function Results() {
  const sp = useSearchParams();
  const router = useRouter();
  const [q, setQ] = useState(sp.get("q") ?? "");
  const f = { q: sp.get("q") ?? "", caseType: sp.get("caseType") ?? "", status: sp.get("status") ?? "", from: sp.get("from") ?? "", to: sp.get("to") ?? "" };
  useEffect(() => setQ(f.q), [f.q]);
  const go = (patch: Partial<typeof f>) => {
    const n = { ...f, ...patch };
    const p = new URLSearchParams(Object.entries(n).filter(([, v]) => v) as [string, string][]);
    router.push(`/search?${p}`);
  };
  const qs = new URLSearchParams(f).toString();
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const { data, error } = useLoad(() => api.get<SearchHit[]>(`/api/search?${qs}`), [qs]);
  const any = f.q || f.caseType || f.status || f.from || f.to;
  return (
    <Page title={t("Search")}>
      <form className="search-row" onSubmit={(e) => { e.preventDefault(); go({ q: q.trim() }); }}>
        <input type="search" value={q} onChange={(e) => setQ(e.target.value)} placeholder={t("Search cases")} aria-label={t("Search cases")} />
        <button className="btn">{t("Search")}</button>
      </form>
      <div className="filters">
        <Dropdown placeholder={t("All case types")} value={f.caseType} onChange={(v) => go({ caseType: v })} options={(procs ?? []).map((p) => ({ value: p.key, label: p.name }))} />
        <Dropdown placeholder={t("All statuses")} value={f.status} onChange={(v) => go({ status: v })} options={STATUSES.map(([v, l]) => ({ value: v, label: t(l) }))} />
        <label className="fld-inline"><span>{t("From")}</span><DateInput value={f.from} onChange={(v) => go({ from: v })} /></label>
        <label className="fld-inline"><span>{t("To")}</span><DateInput value={f.to} onChange={(v) => go({ to: v })} /></label>
      </div>
      <Err e={error} />
      {data?.length ? (
        <ol className="hits">
          {data.map((h) => (
            <li key={h.id}>
              <div className="hit-h">
                <Link href={`/cases/${h.id}`}>{h.number}</Link> <span>{h.title}</span>
                <span className="hit-sp" /><Status s={h.status} />
              </div>
              <div className="small muted">{h.caseTypeName} · {t("Updated")} {dt(h.updatedAt)}</div>
              <div className="hit-snip">{h.snippet.map((p, i) => p.hit ? <mark key={i}>{p.text}</mark> : <span key={i}>{p.text}</span>)}</div>
            </li>
          ))}
        </ol>
      ) : data && any ? <Empty>{t("No matching cases")}</Empty> : null}
    </Page>
  );
}

export default function SearchPage() {
  return <Suspense><Results /></Suspense>;
}
