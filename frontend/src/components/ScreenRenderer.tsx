"use client";
// Renders a low-code screen layout (rows of widgets) for a task or case.
import CaseChain from "./CaseChain";
import SimilarBlock from "@lowcode/forms/Similar";
import { openedBy } from "@/lib/clock";
import { sentence, type Teller } from "@/lib/story";
import { roleWords } from "@/lib/words";
import { fiscal, t } from "@/lib/i18n";
import { useOrgNames } from "@lowcode/core/orgs";
import Link from "@/components/TLink";
import { useApp } from "@/lib/app";
import { Case, DataFieldDef, EventRec, Screen, Widget, Audit, Version } from "@/lib/api";
import { AmountBlock, FieldsBlock, LastBlock, PapersBlock, PartsBlock, SeriesBlock, type ToPart } from "./CaseBlocks";
import CaseData from "./CaseData";
import { stageLabel } from "@lowcode/core/tones";
import { dt, fieldValue } from "@lowcode/core/format";
import { Viewer } from "@lowcode/flow/Bpmn";
import { fileSize, openFile } from "@lowcode/forms/Files";
import { Status } from "./ui";
import Documents from "./Documents";
import NextActivities from "./NextActivities";
import { Contact, DashboardBlock, Faq, Heading, KPIs, Links, MyCases, MyWork, NewCase, NewsBlock, pick, PictureBlock } from "./PortalWidgets";
import RichText from "@lowcode/ui/RichText";
import { AroundPage } from "./blocks/around";
import { LinkedBlockView } from "./blocks/LinkedBlocks";
import { isSection, SectionRow } from "./blocks/Sections";
import { siteNow } from "@/lib/tenant";
import { Banner, ButtonBlock, Greeting, ListBlock, shows, Steps, Tile } from "./PageBlocks";
import Talk from "./Talk";
import { usePeriod } from "@/lib/period";
import { withYear } from "@/lib/tile";

export type Ctx = {
  form?: React.ReactNode;          // the rendered task form (or external screen)
  c?: Case;
  version?: Version;
  audit?: Audit[];
  children?: Case[];
  vars?: Record<string, unknown>;
  fields?: DataFieldDef[] | null;  // case data labels (model, or step forms without a model)
  people?: Record<string, string>; // user id -> name
  events?: EventRec[];
  toPart?: ToPart;                 // opens a part of a form where the data of the case is
};

export const DEFAULT_TASK: Screen = { key: "_default", name: "", kind: "task", layout: { rows: [
  { cols: [{ width: 12, widget: "form" }] },
  { cols: [{ width: 12, widget: "caseInfo" }] },
  { cols: [{ width: 12, widget: "talk" }] },
  { cols: [{ width: 12, widget: "history" }] },
] } };

/** The blocks a screen can hold; `for` says on which kind of page one makes sense. */
export const WIDGETS: { value: string; label: string; for?: "task" | "portal" }[] = [
  { value: "form", label: "Step form", for: "task" }, { value: "caseInfo", label: "Case details", for: "task" },
  { value: "history", label: "History", for: "task" }, { value: "flow", label: "Flow diagram with current position", for: "task" },
  { value: "fields", label: "Some answers", for: "task" }, { value: "parts", label: "Parts of a form", for: "task" }, { value: "amount", label: "An amount and what it is made of", for: "task" }, { value: "series", label: "Chart of a case", for: "task" },
  { value: "attachments", label: "Attachments", for: "task" }, { value: "subCases", label: "Sub-cases", for: "task" },
  { value: "relatedCases", label: "Related cases", for: "task" }, { value: "chain", label: "Year by year", for: "task" }, { value: "similar", label: "Cases that look alike", for: "task" }, { value: "talk", label: "Discussion", for: "task" },
  { value: "worklist", label: "My work", for: "portal" }, { value: "myCases", label: "My cases", for: "portal" },
  { value: "newCase", label: "New case", for: "portal" }, { value: "kpi", label: "Work figures", for: "portal" },
  { value: "dashboard", label: "Dashboard" }, { value: "news", label: "News", for: "portal" }, { value: "documents", label: "Documents of cases", for: "portal" }, { value: "activities", label: "Next activities", for: "portal" },
  { value: "heading", label: "Heading", for: "portal" }, { value: "markdown", label: "Text" }, { value: "image", label: "Picture" },
  { value: "greeting", label: "Greeting", for: "portal" }, { value: "tile", label: "Number tile" }, { value: "list", label: "List of cases", for: "portal" },
  { value: "banner", label: "Notice bar" }, { value: "button", label: "Button" }, { value: "steps", label: "Steps" },
  { value: "links", label: "Links as cards", for: "portal" }, { value: "faq", label: "Questions and answers", for: "portal" }, { value: "contact", label: "Contact", for: "portal" },
  { value: "iframe", label: "External page" },
  { value: "hero", label: "Beginning of the page", for: "portal" }, { value: "services", label: "Services", for: "portal" }, { value: "figures", label: "Live figures", for: "portal" },
  { value: "beside", label: "Words beside a picture", for: "portal" }, { value: "logos", label: "Logos", for: "portal" }, { value: "files", label: "Files to load", for: "portal" }, { value: "codebox", label: "Box for a code", for: "portal" },
  { value: "records", label: "List from another system", for: "portal" }, { value: "record", label: "Record of another system", for: "portal" }, { value: "action", label: "Action button", for: "portal" },
];
export const widgetLabel = (k: string) => t(WIDGETS.find((x) => x.value === k)?.label ?? k);

// widgets that only inform; on a work page they wait folded below the form
const INFORMS = new Set(["caseInfo", "history", "flow", "subCases", "relatedCases", "attachments", "talk", "fields", "parts", "amount", "series"]);

/** Whether nothing but words about the case stands with the form: these wait folded when one decides, so that reading and answering have the page. */
export const formLeads = (screen?: Screen | null) => {
  const row = (screen ?? DEFAULT_TASK).layout.rows.find((r) => r.cols.some((c) => c.widget === "form"));
  return !!row && row.cols.every((c) => c.widget === "form" || INFORMS.has(c.widget));
};

/** Whether a widget has anything to show for this case. */
function hasContent(w: Widget, ctx: Ctx) {
  switch (w.widget) {
    case "subCases": return !!ctx.children?.length;
    case "relatedCases": return !!ctx.c?.parentId;
    case "history": return !!ctx.audit?.length;
    case "attachments": return !!w.fields?.length || caseFiles(ctx.c, ctx.vars).length > 0;
    default: return true;
  }
}

export default function ScreenRenderer({ screen, ctx, fold, lead, wide }: { screen?: Screen; ctx: Ctx; fold?: boolean; /** the form has the width of the page, whatever only informs is folded */ lead?: boolean; /** sections from edge to edge, as on a site */ wide?: boolean }) {
  useOrgNames();
  const { app } = useApp(), period = usePeriod(), year = period && (period.year ? fiscal(period.year) : t("Every year")), all = screen ?? DEFAULT_TASK;
  // the server leaves out what is not for the person; the builder's preview and that of an app do it here
  const sc = { ...all, layout: { ...all.layout, rows: all.layout.rows.map((r) => ({ ...r, cols: r.cols.filter((c) => shows(c, app)).map((c) => withYear(c, year)) })).filter((r) => r.cols.length) } };
  if (fold) {
    // a widget beside the form stays where its designer put it; the ones
    // under the form are folded, and left out when empty
    const at = sc.layout.rows.findIndex((r) => r.cols.some((c) => c.widget === "form"));
    const below = sc.layout.rows.slice(lead ? 0 : at + 1).flatMap((r) => r.cols).filter((c) => INFORMS.has(c.widget));
    const rows = sc.layout.rows.map((r, i) => (lead || i > at ? { cols: r.cols.filter((c) => !INFORMS.has(c.widget)).map((c) => (lead && c.widget === "form" ? { ...c, width: 12 } : c)) } : r)).filter((r) => r.cols.length);
    return (
      <div className="screen">
        {rows.map((r, i) => <Row key={i} cols={r.cols} ctx={ctx} />)}
        {below.filter((c) => hasContent(c, ctx)).map((c, i) => (
          <details key={i} className="more"><summary>{pick(c, "title") || widgetLabel(c.widget)}</summary><div className="more-b"><W w={c} ctx={ctx} /></div></details>
        ))}
      </div>
    );
  }
  // a page of sections; without any, a page looks as it always did
  if (sc.layout.rows.some(isSection)) return (
    <AroundPage><div className={"pgs" + (wide ?? siteNow() ? " wide" : "")}>{sc.layout.rows.map((r, i) => (isSection(r) ? <SectionRow key={i} row={r} draw={(w) => <W w={w} ctx={ctx} />} /> : <div key={i} className="ps-old"><Row cols={r.cols} ctx={ctx} /></div>))}</div></AroundPage>
  );
  return (
    <div className="screen">
      {sc.layout.rows.map((r, i) => <Row key={i} cols={r.cols} ctx={ctx} />)}
    </div>
  );
}

export function Row({ cols, ctx }: { cols: Widget[]; ctx: Ctx }) {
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

/** What the history needs to say things in words, as on the page of a case (lib/story.ts). */
const teller = (ctx: Ctx): Teller => ({ fields: ctx.fields ?? ctx.version?.model?.data ?? [], people: ctx.people ?? {}, steps: stepNames(ctx.version?.bpmn), work: {}, role: roleWords, stage: (k) => { const x = ctx.version?.model?.stages?.find((y) => y.key === k); return x ? stageLabel(x) : ""; }, value: fieldValue });

/** One block, as it was drawn before there were sections. */
export function W({ w, ctx }: { w: Widget; ctx: Ctx }) {
  const c = ctx.c, own = { w, fields: ctx.fields ?? ctx.version?.model?.data ?? [], vars: ctx.vars ?? c?.instance.vars ?? {}, caseId: c?.id };
  switch (w.widget) {
    case "fields":
      return <FieldsBlock {...own} />;
    case "parts":
      return <PartsBlock {...own} toPart={ctx.toPart} />;
    case "amount":
      return <AmountBlock {...own} />;
    case "series":
      return <SeriesBlock {...own} />;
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
            <dt>{t("Initiator")}</dt><dd>{openedBy(c.createdBy, ctx.people?.[c.createdBy] ?? c.createdBy, ctx.audit)}</dd>
            <dt>{t("Created")}</dt><dd>{dt(c.createdAt)}</dd>
          </dl>
          <Vars vars={ctx.vars ?? c.instance.vars} model={ctx.version?.model} fields={ctx.fields} />
        </div>
      ) : null;
    case "history":
      if (w.count) return <LastBlock w={w} audit={ctx.audit ?? []} events={ctx.events ?? []} tell={teller(ctx)} who={(u) => ctx.people?.[u] ?? ""} />;
      return (
        <div>
          <h3>{pick(w, "title") || t("History")}</h3>
          <table className="tbl">
            <thead><tr><th>{t("Time")}</th><th>{t("By")}</th><th>{t("Event")}</th></tr></thead>
            <tbody>
              {(ctx.audit ?? []).filter((a) => a.action !== "case.view").map((a, i) => { const s = sentence(a, teller(ctx)); return (
                <tr key={i}><td className="nw">{dt(a.at)}</td><td>{ctx.people?.[a.actor] ?? a.actor}</td><td>{s.text}{s.note && <div className="small muted pre">{s.note}</div>}</td></tr>); })}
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
    case "chain":
      return <CaseChain caseId={c?.id} />;
    case "similar":
      return <SimilarBlock caseId={c?.id} table={w.look === "table"} title={pick(w, "title")} />;
    case "relatedCases":
      return <div><h3>{t("Related cases")}</h3><div className="muted">{c?.parentId ? <Link href={`/cases/${c.parentId}`}>{t("Parent case")}</Link> : "-"}</div></div>;
    case "attachments": {
      if (w.fields?.length) return <PapersBlock {...own} />;
      const files = caseFiles(c, ctx.vars);
      return <div><h3>{pick(w, "title") || t("Attachments")}</h3>{files.length ? <ul className="file-refs">{files.map((f, i) => (
        <li key={(f.id ?? "") + i}>{f.id ? <button type="button" className="link" onClick={() => openFile({ id: f.id!, name: f.name }, c?.id).catch(() => {})}>{f.name}</button> : f.name}{f.size ? <span className="muted small"> {fileSize(f.size)}</span> : null}</li>
      ))}</ul> : <div className="muted">-</div>}</div>;
    }
    case "talk":
      return c ? <div><h3>{t("Discussion")}</h3><Talk caseId={c.id} /></div> : null;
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
    case "greeting":
      return <Greeting w={w} />;
    case "tile":
      return <Tile w={w} />;
    case "list":
      return <ListBlock w={w} />;
    case "banner":
      return <Banner w={w} />;
    case "button":
      return <ButtonBlock w={w} />;
    case "steps":
      return <Steps w={w} />;
    case "faq":
      return <Faq w={w} />;
    case "contact":
      return <Contact w={w} />;
    case "news":
      return <NewsBlock w={w} />;
    case "dashboard":
      return <DashboardBlock w={w} c={c} vars={ctx.vars} />;
    case "documents":
      return <div>{pick(w, "title") && <h3>{pick(w, "title")}</h3>}<Documents view={w.docs ?? {}} /></div>;
    case "activities":
      return <NextActivities w={w} />;
    case "worklist":
      return <MyWork />;
    case "myCases":
      return <MyCases />;
    case "newCase":
      return <NewCase />;
    case "kpi":
      return <KPIs />;
    case "records":
    case "record":
    case "action":
      return <LinkedBlockView w={w} />;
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
