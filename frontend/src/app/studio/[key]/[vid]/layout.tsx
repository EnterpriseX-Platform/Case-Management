"use client";
// App Studio frame: one place for everything of an app version. Business
// mode shows the no-code designers; developer mode adds the BPMN editor,
// raw model and export.
import Link from "@/components/TLink";
import { usePagePath, useParams, usePathname, useRouter } from "@/lib/nav";
import { useEffect, useRef, useState } from "react";
import { api, fetchBlob, Lifecycle, ProcessDef, Step, Version } from "@/lib/api";
import { Problem, problemsOf, problemText, whyText } from "@lowcode/core/problems";
import { problemPage, readiness } from "@/lib/readiness";
import { t } from "@/lib/i18n";
import { has, useSession } from "@/lib/useSession";
import { Err, Status } from "@/components/ui";

const SECTIONS: { k: string; label: string; dev?: boolean }[] = [
  { k: "lifecycle", label: "Stages" }, { k: "data", label: "Data" }, { k: "screens", label: "Screens & routing" },
  { k: "decisions", label: "Rules" }, { k: "connectors", label: "Integrations" }, { k: "actions", label: "Actions" }, { k: "letters", label: "Letters" }, { k: "messages", label: "Messages" }, { k: "opening", label: "Opening cases" }, { k: "casepage", label: "Page of a case" },
  { k: "test", label: "Test run" }, { k: "flow", label: "BPMN flow", dev: true },
];
/** What stands in the way of a change of status; each leads to where it is put right. */
type Todo = { text: string; href?: string; bad?: boolean };
type Asked = { a: string; label: string; todo: Todo[]; refused?: boolean };

/** The tabs for the app's flow type: a diagram app is designed in the BPMN
 * editor (no stages tab); a simple app lists its steps. */
function sectionsFor(type: string | undefined, dev: boolean, drawn?: boolean) {
  if (type === "diagram") return [{ k: "flow", label: "Flow" }, ...SECTIONS.filter((x) => x.k !== "lifecycle" && x.k !== "flow")];
  return SECTIONS.filter((x) => !x.dev || dev || (drawn && x.k === "flow")).map((x) => (x.k === "lifecycle" && type === "simple" ? { ...x, label: "Steps" } : x));
}

const NEXT: Record<string, { a: string; label: string; role: string }[]> = {
  draft: [{ a: "submit", label: "Submit for review", role: "cm:designer" }],
  in_review: [{ a: "approve", label: "Approve", role: "cm:approver" }, { a: "reject", label: "Reject", role: "cm:approver" }],
  approved: [{ a: "publish", label: "Publish", role: "cm:approver" }],
};

export default function StudioLayout({ children }: { children: React.ReactNode }) {
  const { key, vid } = useParams<{ key: string; vid: string }>();
  const path = usePathname(), page = usePagePath(); // one page stays one page when its address turns to ids: asked for once
  const r = useRouter();
  const s = useSession();
  const [p, setP] = useState<ProcessDef>();
  const [v, setV] = useState<Version>();
  const [e, setE] = useState<string>();
  const [dev, setDev] = useState(false);
  useEffect(() => { try { setDev(localStorage.getItem("cm.studio.dev") === "1"); } catch {} }, []);
  // technical details (keys, ids, raw data) only show in developer mode
  useEffect(() => { document.body.classList.toggle("dev", dev); return () => document.body.classList.remove("dev"); }, [dev]);
  const load = () => {
    api.get<ProcessDef>(`/api/processes/${key}`).then(setP).catch(() => {});
    api.get<Version>(`/api/versions/${vid}`).then(setV).catch((x) => setE(x.message));
  };
  useEffect(load, [key, vid, page]);
  // the list of versions under this frame changes the status too
  useEffect(() => { const f = () => { api.get<Version>(`/api/versions/${vid}`).then(setV).catch(() => {}); }; window.addEventListener("cm-version", f); return () => window.removeEventListener("cm-version", f); }, [vid]);
  const toggle = () => { const d = !dev; setDev(d); try { localStorage.setItem("cm.studio.dev", d ? "1" : "0"); } catch {} };
  const section = path.split("/")[4];
  // stages that were taken over by a drawing are put right in the drawing
  // on a narrow screen the chosen tab may stand outside the row
  const tabs = useRef<HTMLElement>(null);
  useEffect(() => { const n = tabs.current, a = n?.querySelector<HTMLElement>("a.on"); if (n && a) n.scrollLeft = a.offsetLeft - n.offsetLeft - 16; }, [section, p, v?.id]);
  const drawn = !!v?.model?.lifecycle?.detached;
  const [asked, setAsked] = useState<Asked>();
  useEffect(() => setAsked(undefined), [vid]);
  const onStages = p?.flowType !== "diagram" && !drawn;
  const at = (node?: string) => (node ? `/studio/${key}/${vid}/${onStages ? "lifecycle" : "flow"}?step=${encodeURIComponent(node)}` : undefined);
  const todoOf = (x: Problem): Todo => ({ text: problemText(x), href: problemPage(x, `/studio/${key}/${vid}`) ?? at(x.node), bad: x.level === "error" });
  const transition = async (a: string, label: string) => {
    if (a !== "reject") {
      const [l, steps, found] = await Promise.all([
        api.get<Lifecycle>(`/api/versions/${vid}/lifecycle`).catch(() => undefined),
        api.get<Step[]>(`/api/versions/${vid}/steps`).catch(() => undefined),
        api.get<Problem[]>(`/api/versions/${vid}/problems`).catch(() => []), // an older server does not know the question
      ]);
      // apps built as a drawing have no stages to check
      const staged = !!l && !l.detached && (l.stages ?? []).length > 0;
      const server = found ?? [];
      // both sides look at who does a step: what the server already says is not said twice
      const here = staged ? readiness(l, steps).filter((x) => !x.ok).flatMap((x): Todo[] => x.steps?.filter((y) => !server.some((z) => z.code === x.code && z.node === y.node))
        .map((y) => ({ text: `${y.name}: ${x.fix}`, href: at(y.node) })) ?? [{ text: x.text }]) : [];
      const todo = [...server.map(todoOf), ...here];
      if (todo.length) { setAsked({ a, label, todo }); return; }
    }
    return doTransition(a, label);
  };
  const doTransition = (a: string, label: string) => api.post<Version>(`/api/versions/${vid}/${a}`).then((x) => { setV(x); setE(undefined); setAsked(undefined); window.dispatchEvent(new Event("cm-version")); }).catch((x) => {
    const todo = problemsOf(x).map(todoOf);
    if (todo.length) { setE(undefined); setAsked({ a, label, todo, refused: true }); } else setE(whyText(x.message));
  });
  const copy = () => api.post<Version>(`/api/versions/${vid}/clone`, { fiscalYear: v?.fiscalYear }).then((x) => r.push(`/studio/${key}/${x.id}/${section}`)).catch((x) => setE(x.message));

  return (
    <div className="studio">
      <div className="studio-head">
        <div className="studio-name">
          <span className="small"><Link href="/studio">{t("Apps")}</Link>{dev && <> / <span className="mono">{p?.key}</span></>} /</span>
          <h1>{p?.name} <Link className="studio-ver" href={`/studio/${key}/${vid}/versions`} title={t("Versions")}>v{v?.no}</Link>{p && <span className="flow-kind">{t(({ diagram: "Diagram flow", simple: "Simple steps" } as Record<string, string>)[p.flowType ?? ""] ?? "Stages flow")}</span>}</h1>
        </div>
        <div className="actions">
          {v && <Status s={v.status} />}
          <button className={"toggle" + (dev ? " on" : "")} onClick={toggle} title={t("Developer mode")}>
            <span className="toggle-track"><span className="toggle-knob" /></span>{dev ? t("Developer") : t("Business")}
          </button>
          {(NEXT[v?.status ?? ""] ?? []).filter((x) => has(s, x.role)).map((x) => (
            <button key={x.a} className={x.a === "publish" ? "btn" : "btn-o"} onClick={() => transition(x.a, x.label)}>{t(x.label)}</button>
          ))}
          {v && v.status !== "draft" && has(s, "cm:designer") && <button className="btn-o" onClick={copy}>{t("New version")}</button>}
          {dev && <a className="btn-o" href={`/api/processes/${key}/export?version=${vid}`} onClick={async (ev) => {
            ev.preventDefault();
            try {
              const a = document.createElement("a"); a.href = URL.createObjectURL(await fetchBlob(`/api/processes/${key}/export?version=${vid}`)); a.download = `${p?.key ?? key}-v${v?.no}.cmpack`; a.click();
            } catch (x) { setE((x as Error).message); }
          }}>{t("Export")}</a>}
        </div>
      </div>
      <Err e={e} />
      <nav className="studio-tabs" ref={tabs}>
        {sectionsFor(p?.flowType, dev, drawn).map((x) => (
          <Link key={x.k} href={`/studio/${key}/${vid}/${x.k}`} className={section === x.k ? "on" : ""}>{t(x.label)}</Link>
        ))}
        <Link href={`/studio/${key}/${vid}/versions`} className={section === "versions" ? "on" : ""}>{t("Versions")}</Link>
      </nav>
      {asked && <section className="todo-panel" aria-label={t("To put right")}>
        <h3>{t("To put right")}: {asked.todo.length}</h3>
        <ul className="checklist">{asked.todo.map((x, i) => <li key={i} className={x.bad ? "todo" : "todo soft"}>{x.href ? <Link href={x.href}>{x.text}</Link> : <span>{x.text}</span>}</li>)}</ul>
        <div className="bar">
          {!asked.refused && !asked.todo.some((x) => x.bad) && <button className="btn-o" onClick={() => doTransition(asked.a, asked.label)}>{t(asked.label)} {t("anyway")}</button>}
          <button className="btn-o" onClick={() => setAsked(undefined)}>{t("Close")}</button>
        </div>
      </section>}
      <div className="studio-main">{children}</div>
    </div>
  );
}
