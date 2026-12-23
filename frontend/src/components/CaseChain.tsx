"use client";
// The cases that continue one another, one row a year.
import Link from "@/components/TLink";
import { Status } from "@/components/ui";
import { api, DataFieldDef } from "@/lib/api";
import { fieldValue } from "@lowcode/core/format";
import { fiscal, t } from "@/lib/i18n";
import { orgNames, useOrgNames } from "@lowcode/core/orgs";
import { useLoad } from "@lowcode/core/useLoad";

type Row = { id?: string; number: string; title?: string; organization?: string; year: number; status?: string; here?: boolean; from?: string; values?: Record<string, unknown> };
const NUM = ["number", "money"];

/** quiet: nothing at all for a case that stands alone. */
export default function CaseChain({ caseId, quiet }: { caseId?: string; quiet?: boolean }) {
  useOrgNames();
  const { data, error } = useLoad(() => (caseId ? api.get<{ columns: DataFieldDef[]; cases: Row[] }>(`/api/cases/${caseId}/chain`) : Promise.resolve(undefined)), [caseId]);
  if (quiet && !data?.cases.length) return null;
  return <div className="cc"><h3>{t("Year by year")}</h3>
    {error ? <div className="muted">{error}</div> : !data?.cases.length ? <div className="muted">{t("This case does not continue another one.")}</div>
      : <div className="cc-t" tabIndex={0} role="region" aria-label={t("Year by year")}><table className="tbl"><thead><tr><th>{t("Year")}</th><th>{t("Case no.")}</th><th>{t("Organisation")}</th>{data.columns.map((c) => <th key={c.key} className={NUM.includes(c.type) ? "r" : ""}>{c.label || c.key}</th>)}<th>{t("Status")}</th></tr></thead>
        <tbody>{data.cases.map((x) => <tr key={x.number} aria-current={x.here || undefined}>
          <td>{fiscal(x.year)}</td><td>{x.here ? <b>{x.number}</b> : x.id ? <Link href={`/cases/${x.id}`}>{x.number}</Link> : x.number}{x.title && <div className="small muted">{x.title}</div>}{x.from && <div className="small muted">{t("continues")} {x.from}</div>}</td>
          <td>{x.organization ? orgNames[x.organization] ?? x.organization : "-"}</td>
          {data.columns.map((c) => <td key={c.key} className={NUM.includes(c.type) ? "r" : ""}>{x.values?.[c.key] === undefined ? "-" : fieldValue(x.values[c.key], c)}</td>)}
          <td>{x.status ? <Status s={x.status} /> : "-"}</td></tr>)}</tbody></table></div>}
  </div>;
}
