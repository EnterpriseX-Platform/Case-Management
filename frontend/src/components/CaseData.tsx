"use client";
// Read-only case data with the labels of the case model (or of the step forms
// when the case type has no data model). Platform values are left out.
import { DataFieldDef, Field as F } from "@/lib/api";
import { useOrgNames } from "@lowcode/core/orgs";
import { t } from "@/lib/i18n";
import { shown } from "@lowcode/ui/Tone";
import { usePeople } from "@lowcode/core/people";
import { isPerson, RoTable } from "@lowcode/forms/ReadOnlyForm";

const SYSTEM = new Set(["caseNumber", "number", "initiator", "fiscalYear", "loopCounter"]);
const filled = (v: unknown) => v !== undefined && v !== null && v !== "" && !(Array.isArray(v) && !v.length);

export default function CaseData({ fields, vars, skip, title, all }: {
  fields?: DataFieldDef[] | null; vars?: Record<string, unknown> | null; skip?: string[]; title?: string; all?: boolean;
}) {
  useOrgNames();
  const v = vars ?? {};
  const rows = (fields ?? []).filter((f) => !SYSTEM.has(f.key) && !(skip ?? []).includes(f.key) && (all || filled(v[f.key])));
  usePeople(rows.some(isPerson));
  if (!rows.length) return null;
  return (
    <div className="case-data">
      {title && <h3>{t(title)}</h3>}
      <dl className="kv">
        {rows.map((f) => <span key={f.key} style={{ display: "contents" }}><dt>{f.label}{f.calc ? " ƒ" : ""}</dt><dd>{f.columns?.length && Array.isArray(v[f.key]) ? <RoTable f={f as { columns: F[] }} rows={v[f.key] as Record<string, unknown>[]} /> : shown(v[f.key], f)}</dd></span>)}
      </dl>
    </div>
  );
}
