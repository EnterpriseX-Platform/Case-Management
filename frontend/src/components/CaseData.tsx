"use client";
// Read-only case data with the labels of the case model (or of the step forms
// when the case type has no data model). Platform values are left out.
import { DataFieldDef } from "@/lib/api";
import { useOrgNames } from "@/lib/orgs";
import { fieldValue } from "@/lib/format";
import { t } from "@/lib/i18n";

const SYSTEM = new Set(["caseNumber", "number", "initiator", "fiscalYear", "loopCounter"]);
const filled = (v: unknown) => v !== undefined && v !== null && v !== "" && !(Array.isArray(v) && !v.length);

export default function CaseData({ fields, vars, skip, title, all }: {
  fields?: DataFieldDef[] | null; vars?: Record<string, unknown> | null; skip?: string[]; title?: string; all?: boolean;
}) {
  useOrgNames();
  const v = vars ?? {};
  const rows = (fields ?? []).filter((f) => !SYSTEM.has(f.key) && !(skip ?? []).includes(f.key) && (all || filled(v[f.key])));
  if (!rows.length) return null;
  return (
    <div className="case-data">
      {title && <h3>{t(title)}</h3>}
      <dl className="kv">
        {rows.map((f) => <span key={f.key} style={{ display: "contents" }}><dt>{f.label}{f.calc ? " ƒ" : ""}</dt><dd>{fieldValue(v[f.key], f)}</dd></span>)}
      </dl>
    </div>
  );
}
