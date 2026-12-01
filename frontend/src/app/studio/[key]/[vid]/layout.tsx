"use client";
// App Studio frame: one place for everything of an app version. Business
// mode shows the no-code designers; developer mode adds the BPMN editor,
// raw model and export.
import Link from "@/components/TLink";
import { tkey } from "@/lib/tenant";
import { useParams, usePathname, useRouter } from "@/lib/nav";
import { useEffect, useState } from "react";
import { api, Lifecycle, ProcessDef, Step, Version } from "@/lib/api";
import { readiness } from "@/lib/readiness";
import { useDialog } from "@/components/useDialog";
import { t } from "@/lib/i18n";
import { has, useSession } from "@/lib/useSession";
import { Err, Status } from "@/components/ui";

const SECTIONS: { k: string; label: string; dev?: boolean }[] = [
  { k: "lifecycle", label: "Stages" }, { k: "data", label: "Data" }, { k: "screens", label: "Screens & routing" },
  { k: "decisions", label: "Rules" }, { k: "connectors", label: "Integrations" }, { k: "actions", label: "Actions" },
  { k: "test", label: "Test run" }, { k: "flow", label: "BPMN flow", dev: true },
];
/** The tabs for the app's flow type: a diagram app is designed in the BPMN
 * editor (no stages tab); a simple app lists its steps. */
function sectionsFor(type: string | undefined, dev: boolean) {
  if (type === "diagram") return [{ k: "flow", label: "Flow" }, ...SECTIONS.filter((x) => x.k !== "lifecycle" && x.k !== "flow")];
  return SECTIONS.filter((x) => !x.dev || dev).map((x) => (x.k === "lifecycle" && type === "simple" ? { ...x, label: "Steps" } : x));
}

const NEXT: Record<string, { a: string; label: string; role: string }[]> = {
  draft: [{ a: "submit", label: "Submit for review", role: "cm:designer" }],
  in_review: [{ a: "approve", label: "Approve", role: "cm:approver" }, { a: "reject", label: "Reject", role: "cm:approver" }],
  approved: [{ a: "publish", label: "Publish", role: "cm:approver" }],
};

export default function StudioLayout({ children }: { children: React.ReactNode }) {
  const { key, vid } = useParams<{ key: string; vid: string }>();
  const path = usePathname();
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
  useEffect(load, [key, vid, path]);
  const toggle = () => { const d = !dev; setDev(d); try { localStorage.setItem("cm.studio.dev", d ? "1" : "0"); } catch {} };
  const section = path.split("/")[4];
  const dlg = useDialog();
  const transition = async (a: string, label: string) => {
    if (a !== "reject") {
      const [l, steps] = await Promise.all([
        api.get<Lifecycle>(`/api/versions/${vid}/lifecycle`).catch(() => undefined),
        api.get<Step[]>(`/api/versions/${vid}/steps`).catch(() => undefined),
      ]);
      // apps built in developer mode have no lifecycle to check
      const warn = l && !l.detached && (l.stages ?? []).length ? readiness(l, steps).filter((x) => !x.ok) : [];
      if (warn.length && !(await dlg.confirm(`${t(label)}: ${t("open warnings")}`, {
        ok: t(label), body: <ul className="checklist">{warn.map((w, i) => <li key={i} className="todo">{w.text}</li>)}</ul>,
      }))) return;
    }
    return doTransition(a);
  };
  const doTransition = (a: string) => api.post<Version>(`/api/versions/${vid}/${a}`).then((x) => { setV(x); setE(undefined); }).catch((x) => setE(x.message));
  const copy = () => api.post<Version>(`/api/versions/${vid}/clone`, { fiscalYear: v?.fiscalYear }).then((x) => r.push(`/studio/${key}/${x.id}/${section}`)).catch((x) => setE(x.message));

  return (
    <div className="studio">
      <div className="studio-head">
        <div>
          <div className="small muted"><Link href="/studio">{t("Apps")}</Link>{dev && <> / <span className="mono">{key}</span></>}</div>
          <h1>{p?.name ?? key} <span className="muted">v{v?.no}</span>{p && <span className="flow-kind">{t(({ diagram: "Diagram flow", simple: "Simple steps" } as Record<string, string>)[p.flowType ?? ""] ?? "Stages flow")}</span>}</h1>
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
            const sess = JSON.parse(localStorage.getItem(tkey("cm.session")) ?? "{}");
            const res = await fetch(`/api/processes/${key}/export?version=${vid}`, { headers: { "X-User": sess.id ?? "", "X-Roles": (sess.roles ?? []).join(",") } });
            const a = document.createElement("a"); a.href = URL.createObjectURL(await res.blob()); a.download = `${key}-v${v?.no}.cmpack`; a.click();
          }}>{t("Export")}</a>}
        </div>
      </div>
      <Err e={e} />
      <nav className="studio-tabs">
        {sectionsFor(p?.flowType, dev).map((x) => (
          <Link key={x.k} href={`/studio/${key}/${vid}/${x.k}`} className={section === x.k ? "on" : ""}>{t(x.label)}</Link>
        ))}
        <span className="hdr-sp" />
        <Link href={`/studio/${key}/${vid}/versions`} className={section === "versions" ? "on" : ""}>{t("Versions")}</Link>
      </nav>
      <div className="studio-main">{children}</div>
      {dlg.node}
    </div>
  );
}
