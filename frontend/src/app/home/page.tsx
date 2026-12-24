"use client";
// The first page: the page made for the person's roles or for the app, else the
// usual one (components/home/Start).
import { dueFirst } from "@/lib/worklist";
import { useEffect, useState } from "react";
import { useRouter } from "@/lib/nav";
import { api, ProcessDef, Screen, Work } from "@/lib/api";
import { canCreate, useMyAccess } from "@/lib/access";
import { recent, type Recent } from "@/lib/recent";
import { locale, t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import { useSession } from "@/lib/useSession";
import { menuHref, MyApp, useApp } from "@/lib/app";
import { opens } from "@/lib/opens";
import { tenant } from "@/lib/tenant";
import AppHome from "@/components/AppHome";
import Start from "@/components/home/Start";
import ScreenRenderer from "@/components/ScreenRenderer";
import { Page } from "@/components/ui";

// Drops widgets that would render an empty box (no case type to open) and
// lets the rest of the row take the space.
function withoutEmpty(sc: Screen, drop: Set<string>): Screen {
  const rows = sc.layout.rows.map((r) => {
    const cols = r.cols.filter((c) => !drop.has(c.widget));
    if (cols.length === r.cols.length || !cols.length) return { ...r, cols };
    const used = cols.reduce((n, c) => n + (c.width || 12), 0);
    return { ...r, cols: cols.map((c, i) => (i === cols.length - 1 ? { ...c, width: (c.width || 12) + Math.max(0, 12 - used) } : c)) };
  }).filter((r) => r.cols.length);
  return { ...sc, layout: { ...sc.layout, rows } };
}

function portalFor(screens: Screen[], roles: string[]) {
  const portals = screens.filter((s) => s.kind === "portal");
  return portals.find((s) => (s.roles ?? []).some((r) => roles.includes(r))) ?? portals.find((s) => !s.roles?.length && !s.inApp); // a page of the site of an app is no first page of the staff
}

export default function Home() {
  const s = useSession();
  const r = useRouter();
  const { data } = useLoad(() => api.get<Screen[]>("/api/screens"), [s?.id]);
  const { data: work, error: noWork, reload } = useLoad(async () => ({ mine: await dueFirst(20, "mine"), team: await dueFirst(20, "queue") }), [s?.id]);
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes").catch(() => [] as ProcessDef[]), [s?.id]);
  const acc = useMyAccess();
  const [flash, setFlash] = useState(""); // what was just finished
  useEffect(() => { try { setFlash(sessionStorage.getItem("cm.flash") ?? ""); sessionStorage.removeItem("cm.flash"); } catch { /* storage blocked */ } }, []);
  // an app says itself where people start; outside every app: the apps one can open
  const { inApp, app } = useApp(!!s);
  const { data: apps } = useLoad(() => (inApp ? Promise.resolve([] as MyApp[]) : api.get<MyApp[]>("/api/my/apps").catch(() => [] as MyApp[])), [s?.id, inApp]);
  const [last, setLast] = useState<Recent[]>([]);
  useEffect(() => { if (s) setLast(recent(tenant(), s.id).slice(0, 5)); }, [s?.id]); // eslint-disable-line react-hooks/exhaustive-deps
  const first = app?.home;
  const elsewhere = first && first.kind !== "page" ? menuHref({ key: "", label: "", kind: first.kind, ref: first.ref }) : "";
  useEffect(() => { if (elsewhere) r.replace(elsewhere); }, [elsewhere, r]);
  const { data: page } = useLoad(() => (first?.kind === "page" ? api.get<Screen>(`/api/screens/${encodeURIComponent(first.ref ?? "")}`) : Promise.resolve(null)), [first?.kind, first?.ref]);
  if (!s || data === undefined || procs === undefined || elsewhere || (inApp && !app) || (first?.kind === "page" && !page)) return null;
  if (inApp && app && !first) return <AppHome app={app} name={s.name} me={s.id} flash={flash} />; // nobody made one
  const creatable = (procs ?? []).some((p) => canCreate(acc, p.key));
  const made = page ?? (inApp ? undefined : portalFor(data ?? [], s.roles));
  const screen = made && withoutEmpty(made, new Set(creatable ? [] : ["newCase"]));
  const own = opens(screen);
  const n = work?.mine.counts, all = n?.all ?? 0, late = n?.late ?? 0;
  const next = () => api.post<Work>("/api/work/next").then((x) => r.push(`/work/${x.id}`)).catch(() => r.push("/work"));
  const count = `${t("Work waiting for you")} ${all.toLocaleString()} ${t("items")}`;
  const head = page?.name || (all ? count : t("Home"));
  const today = new Date().toLocaleDateString(locale(), { weekday: "long", day: "numeric", month: "long", year: "numeric" });
  return (
    <div className={own ? "hm-made" : ""}>
    <Page title={head} actions={all > 0 && !own && <button type="button" className="btn" onClick={next}>{t("Get next work")}</button>}>
      {flash && <div className="ok" role="status">{flash}</div>}
      {screen ? <ScreenRenderer screen={screen} ctx={{}} /> : <>
        <p className="hm-s">{today}{late > 0 && <span><b className="due-late">{t("Overdue")} {late}</b></span>}</p>
        <Start work={work} lost={!!noWork && !work} again={reload} apps={apps ?? []} last={last} /></>}
    </Page></div>
  );
}
