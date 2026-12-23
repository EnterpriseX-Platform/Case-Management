"use client";
// Renders a low-code screen layout (rows of widgets) for a task or case.
import { actionName } from "@/lib/audit";
import { fiscal, t } from "@/lib/i18n";
import { useOrgNames } from "@/lib/orgs";
import Link from "@/components/TLink";
import { Case, DataFieldDef, Screen, Widget, Audit, Version } from "@/lib/api";
import CaseData from "./CaseData";
import { dt, fieldValue, money, th } from "@/lib/format";
import { Viewer } from "./Bpmn";
import { fileSize, openFile } from "./Files";
import { Status } from "./ui";
import { Contact, DashboardBlock, Faq, Heading, KPIs, Links, MyCases, MyWork, NewCase, NewsBlock, pick, PictureBlock } from "./PortalWidgets";
import RichText from "./RichText";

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
  { cols: [{ width: 12, widget: "form" }] },
  { cols: [{ width: 12, widget: "caseInfo" }] },
  { cols: [{ width: 12, widget: "history" }] },
] } };

/** The blocks a screen can hold; `for` says on which kind of page one makes sense. */
export const WIDGETS: { value: string; label: string; for?: "task" | "portal" }[] = [
  { value: "form", label: "Step form", for: "task" }, { value: "caseInfo", label: "Case details", for: "task" },
  { value: "history", label: "History", for: "task" }, { value: "flow", label: "Flow diagram with current position", for: "task" },
  { value: "attachments", label: "Attachments", for: "task" }, { value: "subCases", label: "Sub-cases", for: "task" },
  { value: "relatedCases", label: "Related cases", for: "task" },
  { value: "worklist", label: "My work", for: "portal" }, { value: "myCases", label: "My cases", for: "portal" },
  { value: "newCase", label: "New case", for: "portal" }, { value: "kpi", label: "Work figures", for: "portal" },
  { value: "dashboard", label: "Dashboard" }, { value: "news", label: "News", for: "portal" },
  { value: "heading", label: "Heading", for: "portal" }, { value: "markdown", label: "Text" }, { value: "image", label: "Picture" },
  { value: "links", label: "Links as cards", for: "portal" }, { value: "faq", label: "Questions and answers", for: "portal" }, { value: "contact", label: "Contact", for: "portal" },
  { value: "iframe", label: "External page" },
];
export const widgetLabel = (k: string) => t(WIDGETS.find((x) => x.value === k)?.label ?? k);

// widgets that only inform; on a work page they wait folded below the form
const INFORMS = new Set(["caseInfo", "history", "flow", "subCases", "relatedCases", "attachments"]);

/** Whether a widget has anything to show for this case. */
function hasContent(w: Widget, ctx: Ctx) {
  switch (w.widget) {
    case "subCases": return !!ctx.children?.length;
    case "relatedCases": return !!ctx.c?.parentId;
    case "history": return !!ctx.audit?.length;
    case "attachments": return caseFiles(ctx.c, ctx.vars).length > 0;
    default: return true;
  }
}

export default function ScreenRenderer({ screen, ctx, fold }: { screen?: Screen; ctx: Ctx; fold?: boolean }) {
  useOrgNames();
  const sc = screen ?? DEFAULT_TASK;
  if (fold) {
    // a widget beside the form stays where its designer put it; the ones
    // under the form are folded, and left out when empty
    const at = sc.layout.rows.findIndex((r) => r.cols.some((c) => c.widget === "form"));
    const below = sc.layout.rows.slice(at + 1).flatMap((r) => r.cols).filter((c) => INFORMS.has(c.widget));
    const rows = sc.layout.rows.map((r, i) => (i > at ? { cols: r.cols.filter((c) => !INFORMS.has(c.widget)) } : r)).filter((r) => r.cols.length);
    return (
      <div className="screen">
        {rows.map((r, i) => <Row key={i} cols={r.cols} ctx={ctx} />)}
        {below.filter((c) => hasContent(c, ctx)).map((c, i) => (
          <details key={i} className="more"><summary>{widgetLabel(c.widget)}</summary><div className="more-b"><W w={c} ctx={ctx} /></div></details>
        ))}
      </div>
    );
  }
  return (
    <div className="screen">
      {sc.layout.rows.map((r, i) => <Row key={i} cols={r.cols} ctx={ctx} />)}
    </div>
  );
}

function Row({ cols, ctx }: { cols: Widget[]; ctx: Ctx }) {
  return (
    <div className="srow">
      {cols.map((c, j) => (
        <section key={j} className={"scol sw-" + c.widget} style={{ gridColumn: `span ${c.width || 12}` }}>
          <W w={c} ctx={ctx} />
        </section>
      ))}
    </div>
  );
}

type FileVal = { id?: string; name: string; size?: number };
/** Files in the case values, with the label of their field. */
function caseFiles(c?: Case, vars?: Record<string, unknown>): FileVal[] {
  const out: FileVal[] = [];
  for (const v of Object.values(vars ?? c?.instance.vars ?? {})) {
    if (!Array.isArray(v)) continue;
    for (const x of v) {
      if (typeof x === "string" && /\.\w{2,5}$/.test(x)) out.push({ name: x });
      else if (x && typeof x === "object" && "id" in x && "name" in x && "size" in x) out.push(x as FileVal);
    }
  }
  return out;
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
            {c.fiscalYear ? <><dt>{t("Fiscal year")}</dt><dd>{fiscal(c.fiscalYear)}</dd></> : null}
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
      const files = caseFiles(c, ctx.vars);
      return <div><h3>{t("Attachments")}</h3>{files.length ? <ul className="file-refs">{files.map((f, i) => (
        <li key={(f.id ?? "") + i}>{f.id ? <button type="button" className="link" onClick={() => openFile({ id: f.id!, name: f.name }, c?.id).catch(() => {})}>{f.name}</button> : f.name}{f.size ? <span className="muted small"> {fileSize(f.size)}</span> : null}</li>
      ))}</ul> : <div className="muted">-</div>}</div>;
    }
    case "iframe":
      return w.url ? <iframe className="ext" src={w.url} title={pick(w, "title") || t("External page")} /> : null;
    case "markdown":
      return <RichText text={pick(w, "text")} />;
    case "heading":
      return <Heading w={w} />;
    case "image":
      return <PictureBlock w={w} />;
    case "links":
      return <Links w={w} />;
    case "faq":
      return <Faq w={w} />;
    case "contact":
      return <Contact w={w} />;
    case "news":
      return <NewsBlock w={w} />;
    case "dashboard":
      return <DashboardBlock w={w} c={c} vars={ctx.vars} />;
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
    case "case.start": return `${t("Opened case")} ${d.number ?? ""}`;
    case "work.complete": return (d.approved === true ? `${step(d.node)}: ${t("Approved")}` : d.approved === false ? `${step(d.node)}: ${t("Rejected")}` : `${step(d.node)}: ${t("Submitted")}`) + (d.confirmed ? ` · ${t("confirmed who they are")}` : "");
    case "work.sendback": return `${step(d.node)}: ${t("Sent back to")} ${d.toName ?? names[String(d.to)] ?? d.to}${d.reason ? " — " + d.reason : ""}`;
    case "work.release": return t("Gave the work back");
    case "work.take": return t("Took the work over from a colleague");
    case "work.claim": return t("Took the work");
    case "work.reassign": return `${t("Assigned to")} ${d.to || d.role || t("Queue")}`;
    case "case.move": return `${t("Moved to")} ${names[String(d.to)] ?? d.to}${d.reason ? " — " + d.reason : ""}`;
    case "case.cancel": return `${t("Cancelled case")}${d.reason ? " — " + d.reason : ""}`;
    case "case.migrate": return t("Moved to a new version of the flow");
    case "step.skip": return `${t("Skipped")} ${step(d.node)} (${t("not used in this version")})`;
    case "file.upload": case "file.delete": case "file.preview": case "file.download": case "file.class": return `${actionName(a.action)}${d.name ? ` “${d.name}”` : ""}`;
    default: return a.action.startsWith("action.") ? String(d.label ?? actionName(a.action)) : `${actionName(a.action)} ${d.status ? th(String(d.status)) : ""}`.trim();
  }
}

/** Free-text remarks entered when a step was completed (e.g. an approver's comment). */
export function auditComment(a: Audit, fields?: DataFieldDef[] | null): string {
  if (a.action !== "work.complete") return "";
  const data = (a.data?.data ?? {}) as Record<string, unknown>;
  const long = new Set((fields ?? []).filter((f) => f.type === "longtext" || f.type === "textarea").map((f) => f.key));
  return Object.entries(data).filter(([k, v]) => long.has(k) && typeof v === "string" && v.trim()).map(([, v]) => String(v)).join(" · ");
}
