"use client";
// Renders a low-code screen layout (rows of widgets) for a task or case.
import { t } from "@/lib/i18n";
import { useOrgNames } from "@/lib/orgs";
import Link from "@/components/TLink";
import { Case, DataFieldDef, Screen, Widget, Audit, Version } from "@/lib/api";
import CaseData from "./CaseData";
import { dt, fieldValue, money, th } from "@/lib/format";
import { Viewer } from "./Bpmn";
import { Status } from "./ui";
import { KPIs, MyCases, MyWork, NewCase } from "./PortalWidgets";

export type Ctx = {
  form?: React.ReactNode;          // the rendered task form (or external screen)
  c?: Case;
  version?: Version;
  audit?: Audit[];
  children?: Case[];
  vars?: Record<string, unknown>;
  fields?: DataFieldDef[] | null;  // case data labels (model, or step forms without a model)
  people?: Record<string, string>; // user id -> name
};

export const DEFAULT_TASK: Screen = { key: "_default", name: "", kind: "task", layout: { rows: [
  { cols: [{ width: 8, widget: "form" }, { width: 4, widget: "caseInfo" }] },
  { cols: [{ width: 12, widget: "history" }] },
] } };

export const WIDGETS: { value: string; label: string }[] = [
  { value: "form", label: "Step form" }, { value: "caseInfo", label: t("Case details") },
  { value: "history", label: t("History") }, { value: "flow", label: "Flow diagram with current position" },
  { value: "subCases", label: t("Sub-cases") }, { value: "relatedCases", label: t("Related cases") },
  { value: "attachments", label: t("Attachments") }, { value: "comments", label: t("Comments") },
  { value: "iframe", label: "External page (iframe)" }, { value: "markdown", label: "Text" },
  { value: "worklist", label: "My work" }, { value: "myCases", label: "My cases" }, { value: "newCase", label: "New case" }, { value: "kpi", label: "Work figures" },
];

export default function ScreenRenderer({ screen, ctx }: { screen?: Screen; ctx: Ctx }) {
  useOrgNames();
  const sc = screen ?? DEFAULT_TASK;
  return (
    <div className="screen">
      {sc.layout.rows.map((r, i) => (
        <div key={i} className="srow">
          {r.cols.map((c, j) => (
            <section key={j} className="scol" style={{ gridColumn: `span ${c.width || 12}` }}>
              <W w={c} ctx={ctx} />
            </section>
          ))}
        </div>
      ))}
    </div>
  );
}

function W({ w, ctx }: { w: Widget; ctx: Ctx }) {
  const c = ctx.c;
  switch (w.widget) {
    case "form":
      return <>{ctx.form}</>;
    case "caseInfo":
      return c ? (
        <div>
          <h3>{t("Case details")}</h3>
          <dl className="kv">
            <dt>{t("No.")}</dt><dd><Link href={`/cases/${c.id}`}>{c.number}</Link></dd>
            <dt>{t("Case")}</dt><dd>{c.title}</dd>
            {c.fiscalYear ? <><dt>{t("Fiscal year")}</dt><dd>{c.fiscalYear}</dd></> : null}
            <dt>{t("Status")}</dt><dd><Status s={c.status} /></dd>
            <dt className="dev-only">flow</dt><dd className="dev-only">{c.processKey} v{ctx.version?.no ?? "?"}</dd>
            <dt>{t("Initiator")}</dt><dd>{ctx.people?.[c.createdBy] ?? c.createdBy}</dd>
            <dt>{t("Created")}</dt><dd>{dt(c.createdAt)}</dd>
          </dl>
          <Vars vars={ctx.vars ?? c.instance.vars} model={ctx.version?.model} fields={ctx.fields} />
        </div>
      ) : null;
    case "history":
      return (
        <div>
          <h3>{t("History")}</h3>
          <table className="tbl">
            <thead><tr><th>{t("Time")}</th><th>{t("By")}</th><th>{t("Event")}</th></tr></thead>
            <tbody>
              {(ctx.audit ?? []).map((a, i) => (
                <tr key={i}><td className="nw">{dt(a.at)}</td><td>{ctx.people?.[a.actor] ?? a.actor}</td><td>{auditText(a, ctx.version?.bpmn)}</td></tr>
              ))}
            </tbody>
          </table>
        </div>
      );
    case "flow":
      if (!c || !ctx.version) return null;
      return (
        <div>
          <h3>{t("Flow diagram")}</h3>
          <Viewer xml={ctx.version.bpmn}
            active={(c.instance.tokens ?? []).map((t) => t.node)}
            done={Array.from(new Set(c.instance.history.filter((h) => h.event === "leave").map((h) => h.node)))} />
        </div>
      );
    case "subCases":
      return (
        <div>
          <h3>{t("Sub-cases")}</h3>
          {(ctx.children ?? []).length ? (
            <table className="tbl"><tbody>
              {ctx.children!.map((k) => (
                <tr key={k.id}><td><Link href={`/cases/${k.id}`}>{k.number}</Link></td><td>{k.title}</td><td><Status s={k.status} /></td></tr>
              ))}
            </tbody></table>
          ) : <div className="muted">-</div>}
        </div>
      );
    case "relatedCases":
      return <div><h3>{t("Related cases")}</h3><div className="muted">{c?.parentId ? <Link href={`/cases/${c.parentId}`}>{t("Parent case")}</Link> : "-"}</div></div>;
    case "attachments": {
      const files = Object.entries(c?.instance.vars ?? {}).filter(([, v]) => Array.isArray(v) && v.every((x) => typeof x === "string" && /\.\w{2,5}$/.test(x)));
      return <div><h3>{t("Attachments")}</h3>{files.length ? <ul>{files.flatMap(([k, v]) => (v as string[]).map((f) => <li key={k + f}>{f}</li>))}</ul> : <div className="muted">-</div>}</div>;
    }
    case "comments":
      return <div><h3>{t("Comments")}</h3><div className="muted">{String(c?.instance.vars?.opinion ?? "-")}</div></div>;
    case "iframe":
      return w.url ? <iframe className="ext" src={w.url} /> : null;
    case "markdown":
      return <div className="md">{w.text}</div>;
    case "worklist":
      return <MyWork />;
    case "myCases":
      return <MyCases />;
    case "newCase":
      return <NewCase />;
    case "kpi":
      return <KPIs />;
    default:
      return null;
  }
}

// Case data with the field labels of the case model; values the model does
// not describe are technical and only shown in developer view.
function Vars({ vars, model, fields }: { vars: Record<string, unknown>; model?: Version["model"]; fields?: DataFieldDef[] | null }) {
  const defs = fields ?? model?.data ?? [];
  const known = new Set(defs.map((f) => f.key));
  const skip = new Set(["caseNumber", "number", "initiator", "fiscalYear", "loopCounter"]);
  const extra = Object.entries(vars).filter(([k, v]) => !skip.has(k) && !known.has(k) && (typeof v !== "object" || Array.isArray(v)));
  return (
    <>
      <div className="kv-vars"><CaseData fields={defs} vars={vars} /></div>
      {extra.length > 0 && <dl className="kv kv-vars">
        {extra.map(([k, v]) => <span key={k} className="dev-only" style={{ display: "contents" }}><dt className="mono">{k}</dt><dd>{fieldValue(v)}</dd></span>)}
      </dl>}
    </>
  );
}

/** Step names of a flow, by step id. */
export function stepNames(bpmn?: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const m of (bpmn ?? "").matchAll(/<(?:\w+:)?\w+\s[^>]*?\bid="([^"]+)"[^>]*?\bname="([^"]*)"/g)) if (m[2]) out[m[1]] = m[2];
  for (const m of (bpmn ?? "").matchAll(/<(?:\w+:)?\w+\s[^>]*?\bname="([^"]*)"[^>]*?\bid="([^"]+)"/g)) if (m[1] && !out[m[2]]) out[m[2]] = m[1];
  return out;
}

export function auditText(a: Audit, bpmn?: string) {
  const d = a.data ?? {};
  const names = stepNames(bpmn);
  const step = (n: unknown) => String(d.name ?? names[String(n ?? "")] ?? n ?? "");
  switch (a.action) {
    case "case.start": return `Opened case ${d.number ?? ""}`;
    case "work.complete": return d.approved === true ? `${step(d.node)}: Approved` : d.approved === false ? `${step(d.node)}: Rejected` : `Completed ${step(d.node)}`;
    case "work.claim": return "Claimed";
    case "work.reassign": return `Assigned to ${d.to || d.role || "queue"}`;
    case "case.move": return `Moved to ${names[String(d.to)] ?? d.to}${d.reason ? " — " + d.reason : ""}`;
    case "case.cancel": return `Cancelled case${d.reason ? " — " + d.reason : ""}`;
    case "case.migrate": return "Migrated to a new flow version";
    case "step.skip": return `Skipped ${step(d.node)} (disabled in this version)`;
    default: return `${a.action} ${th(String(d.status ?? ""))}`.trim();
  }
}

/** Free-text remarks entered when a step was completed (e.g. an approver's comment). */
export function auditComment(a: Audit, fields?: DataFieldDef[] | null): string {
  if (a.action !== "work.complete") return "";
  const data = (a.data?.data ?? {}) as Record<string, unknown>;
  const long = new Set((fields ?? []).filter((f) => f.type === "longtext" || f.type === "textarea").map((f) => f.key));
  return Object.entries(data).filter(([k, v]) => long.has(k) && typeof v === "string" && v.trim()).map(([, v]) => String(v)).join(" · ");
}
