"use client";
// Above an answer stands what is being decided: the amount and the leading
// facts, then the request as it was filled in, to read, folded by section.
import { useState } from "react";
import { api, DataFieldDef, Work } from "@/lib/api";
import { t } from "@/lib/i18n";
import { HandedIn, leading, valuesOf } from "@/lib/request";
import { dt } from "@lowcode/core/format";
import { useOrgNames } from "@lowcode/core/orgs";
import { useLoad } from "@lowcode/core/useLoad";
import { waitFor } from "@lowcode/core/waiting";
import { activePages } from "@lowcode/forms/FormRenderer";
import ReadOnlyForm, { partsOf } from "@lowcode/forms/ReadOnlyForm";
import { shown } from "@lowcode/ui/Tone";

const filled = (v: unknown) => v !== undefined && v !== null && v !== "" && !(Array.isArray(v) && !v.length);

/**
 * The forms sent in before a step; undefined while they are read. That they
 * could not be read is told apart from "nothing was handed in": nobody decides
 * on what did not arrive.
 */
export function useHandedIn(work?: Work): { sent?: HandedIn; error?: string; again: () => void } {
  const id = work?.id;
  const x = useLoad(() => (id ? waitFor(api.get<HandedIn>(`/api/work/${id}/handed-in`)).then((y) => {
    if (!Array.isArray(y?.forms)) throw new Error("not a request"); // something between here and the server answered
    return { id, forms: y.forms, vars: y.vars ?? {} };
  }) : Promise.resolve(undefined)), [id]);
  return { sent: x.data?.id === id ? x.data : undefined, error: x.error, again: x.reload };
}

/** Wide enough to read on one side and answer on the other. */
export const BESIDE = "(min-width: 1001px)";

export default function Request({ title, fields, vars, sent, skip, asked, deciding, beside, children }: {
  title?: string; fields?: DataFieldDef[] | null; vars?: Record<string, unknown>; sent?: HandedIn; /** shown on the form of this step */ skip: Set<string>; /** to be answered here: no fact of the case yet */ asked: Set<string>; /** this step decides: the request is open */ deciding: boolean; /** the answer stands beside it: everything is open, to be read through */ beside?: boolean; /** what stands between the facts and the request */ children?: React.ReactNode;
}) {
  useOrgNames();
  const { amount, facts } = leading(fields, vars, sent?.forms, asked);
  const parts = (sent?.forms ?? []).filter((f) => !f.lost).map((f) => {
    const all = valuesOf(f, sent!.vars), pages = activePages(f.schema.pages, all), own = f.schema.fields.filter((x) => !skip.has(x.key));
    return { f, all, parts: partsOf(pages.length ? pages : [{ key: "", title: f.name }], own, all, f.schema.pages?.[0]?.key ?? "").filter((p) => p.fields.some((x) => filled(all[x.key]))) };
  }).filter((x) => x.parts.length);
  const keys = parts.flatMap((x) => x.parts.map((p) => `${x.f.key}/${p.key}`));
  const [open, setOpen] = useState<string[]>();
  // on a phone the names of the parts come first: one opens what one needs
  const wide = (q: string) => window.matchMedia(q).matches;
  const now = open ?? (!deciding || !keys.length ? [] : beside && wide(BESIDE) ? keys : wide("(min-width: 672px)") ? [keys[0]] : []);
  const every = keys.length > 0 && keys.every((k) => now.includes(k));
  if (!title && !amount && !facts.length && !parts.length) return <>{children}</>;
  const list = parts.map(({ f, all, parts }) => (
    <section key={f.key} className="rq-form">
      <h3>{f.step && f.step !== f.name ? f.step : f.name}<span className="small muted">{[f.sentBy, f.sentAt && dt(f.sentAt)].filter(Boolean).join(", ")}</span></h3>
      {parts.map((p) => { const k = `${f.key}/${p.key}`, on = now.includes(k); return (
        <details key={k} className="rq-part" open={on} onToggle={(x) => { const is = x.currentTarget.open; if (is !== on) setOpen(is ? [...now, k] : now.filter((y) => y !== k)); }}>
          <summary>{p.title || f.name}</summary>
          {on && <ReadOnlyForm parts={[{ ...p, title: "" }]} data={all} />}
        </details>); })}
    </section>));
  return (
    <div className="rq">
      {(title || amount || facts.length > 0) && <div className="tf-facts rq-head">
        {title && <b className="tf-title">{title}</b>}
        {amount && <p className="rq-sum"><span>{amount.label}</span><b>{shown(vars![amount.key], amount as DataFieldDef)}</b></p>}
        {facts.length > 0 && <dl>{facts.filter((f) => String(vars![f.key]) !== title).map((f) => <div key={f.key}><dt>{f.label}</dt><dd className={f.type === "money" ? "tf-money" : ""}>{shown(vars![f.key], f as DataFieldDef)}</dd></div>)}</dl>}
      </div>}
      {children}
      {parts.length > 0 && (deciding ? <div className="rq-all">
        <div className="rq-bar"><h2>{t("What was handed in")}</h2>{keys.length > 1 && <button type="button" className="link" onClick={() => setOpen(every ? [] : keys)}>{t(every ? "Close all parts" : "Open all parts")}</button>}</div>
        {list}
      </div> : <details className="rq-all rq-fold"><summary>{t("What was handed in before")} ({parts.length})</summary>{list}</details>)}
    </div>
  );
}
