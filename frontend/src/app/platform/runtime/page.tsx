"use client";
// Where the system runs (k3s or Kubernetes), for platform administrators: is
// everything running, what was put in place last and does it work, the logs,
// the servers, and which releases of apps are in use. The address says what
// is open: ?view=logs&part=deployment/cm-api&pod=…
import { Suspense, useEffect, useRef, useState } from "react";
import PlatformFrame from "@/components/PlatformFrame";
import { Acted, Progress } from "@/components/runtime/Act";
import AppReleases from "@/components/runtime/AppReleases";
import Logs from "@/components/runtime/Logs";
import Part from "@/components/runtime/Part";
import Parts from "@/components/runtime/Parts";
import Servers from "@/components/runtime/Servers";
import TurnOn from "@/components/runtime/TurnOn";
import { Wrong } from "@/components/runtime/bits";
import { usePoll } from "@/components/runtime/usePoll";
import Nothing from "@/components/Nothing";
import { hour } from "@/lib/when";
import { t } from "@/lib/i18n";
import { useSearchParams } from "@/lib/nav";
import { how, idOf, put, Status, Workloads } from "@/lib/runtime";

const VIEWS = [["parts", "Parts of the system"], ["logs", "Logs"], ["servers", "Servers"], ["apps", "Releases of apps"]] as const;
type At = { view?: string; part?: string; pod?: string };

export default function RuntimePage() {
  return <PlatformFrame at="/platform/runtime">{(home) => <Suspense><Runtime home={home} /></Suspense>}</PlatformFrame>;
}

function Runtime({ home }: { home: string }) {
  const q = useSearchParams(), view = VIEWS.find(([k]) => k === q.get("view"))?.[0] ?? "parts", part = q.get("part") ?? undefined, pod = q.get("pod") ?? undefined;
  const go = (to: At) => { const v = new URLSearchParams(Object.entries(to).filter(([k, x]) => x && !(k === "view" && x === "parts")) as [string, string][]).toString(); window.history.pushState(null, "", location.pathname + (v && `?${v}`)); if (to.view !== "logs") window.scrollTo(0, 0); };
  const [act, setAct] = useState<Acted>(), [fast, setFast] = useState(false);
  const s = usePoll<Status>("/api/platform/runtime", 60_000), was = useRef(false);
  if (s.data?.ok) was.current = true;
  const on = !!s.data?.watch && was.current; // a cluster that is away for a moment does not take away what is on the screen
  const p = usePoll<Workloads>(on ? "/api/platform/runtime/workloads" : null, act || fast ? 2500 : 10_000), d = p.data;
  useEffect(() => { setFast(!!d?.items.some((w) => how(w, d.at).tone === "busy")); }, [d]); // something is on its way: look more often
  const w = d?.items.find((x) => idOf(x) === part);
  // the cluster is on, but the first answer of it failed: it is asked again by itself
  const stale = p.trouble && !act;
  return <div className="page">
    {!(view === "parts" && w) && <div className="page-head"><h1>{t("Runtime")}</h1></div>}
    <div className="tabs" role="group" aria-label={t("Runtime")}>{VIEWS.map(([k, label]) => <button key={k} className={k === view ? "on" : ""} aria-pressed={k === view} onClick={() => go({ view: k, part: k === "logs" ? part : undefined })}>{t(label)}</button>)}</div>
    {act && <Progress a={act} p={p} namespace={s.data?.namespace} onClose={() => { setAct(undefined); s.reload(); p.reload(); }} onOpen={(id) => go({ part: id })} />}
    {stale && (d ? <p className="ru-stale" role="status">{p.trouble!.text} {put(t("What you see is from {when}; the page keeps asking."), { when: hour(d.at) })}</p> : <Wrong e={p.trouble} />)}
    {view === "apps" ? <AppReleases /> : !s.data ? (s.trouble ? <Wrong e={s.trouble} /> : <p className="muted" role="status">{t("Loading…")}</p>)
      : !on ? <TurnOn s={s.data} reload={s.reload} />
      : view === "servers" ? <Servers s={s.data} />
      : !d ? !p.trouble && <p className="muted" role="status">{t("Loading…")}</p>
      : view === "logs" ? <Logs d={d} part={part} pod={pod} go={(x, y) => go({ view: "logs", part: x, pod: y })} />
      : w ? <Part key={idOf(w)} w={w} d={d} s={s.data} onBack={() => go({})} onLog={(x) => go({ view: "logs", part: idOf(w), pod: x })} onActed={(x) => { setAct(x); window.scrollTo(0, 0); }} reload={p.reload} />
      : part ? <Nothing title={t("This part is not in the cluster any more")} actions={<button className="btn-o" onClick={() => go({})}>{t("All parts")}</button>} />
      : <Parts d={d} home={home} open={(id) => go({ part: id })} />}
  </div>;
}
