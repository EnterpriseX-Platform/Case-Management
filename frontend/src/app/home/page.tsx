"use client";
// Persona home: the portal screen designed for the user's roles.
import { useEffect, useState } from "react";
import { useRouter } from "@/lib/nav";
import { api, ProcessDef, Screen, Work } from "@/lib/api";
import { canCreate, useMyAccess } from "@/lib/access";
import { overdue } from "@/lib/format";
import { t } from "@/lib/i18n";
import { useLoad } from "@/lib/useLoad";
import { useSession } from "@/lib/useSession";
import { menuHref, MyApp, tx, useApp } from "@/lib/app";
import { withTenant } from "@/lib/tenant";
import ScreenRenderer from "@/components/ScreenRenderer";
import { Page } from "@/components/ui";

const DEFAULT_HOME: Screen = { key: "_home", name: "Home", kind: "portal", layout: { rows: [
  { cols: [{ width: 8, widget: "worklist" }, { width: 4, widget: "newCase" }] },
  { cols: [{ width: 12, widget: "myCases" }] },
] } };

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
  return portals.find((s) => (s.roles ?? []).some((r) => roles.includes(r))) ?? portals.find((s) => !s.roles?.length);
}

export default function Home() {
  const s = useSession();
  const r = useRouter();
  const { data } = useLoad(() => api.get<Screen[]>("/api/screens"), [s?.id]);
  const { data: work } = useLoad(() => api.get<Work[]>("/api/work"), [s?.id]);
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes").catch(() => [] as ProcessDef[]), [s?.id]);
  const acc = useMyAccess();
  const [flash, setFlash] = useState(""); // what was just finished
  useEffect(() => { try { setFlash(sessionStorage.getItem("cm.flash") ?? ""); sessionStorage.removeItem("cm.flash"); } catch { /* storage blocked */ } }, []);
  // an app says itself where people start; outside every app: the apps one can open
  const { inApp, app } = useApp(!!s);
  const { data: apps } = useLoad(() => (inApp ? Promise.resolve([] as MyApp[]) : api.get<MyApp[]>("/api/my/apps").catch(() => [] as MyApp[])), [s?.id, inApp]);
  const first = app?.home;
  const elsewhere = first && first.kind !== "page" ? menuHref({ key: "", label: "", kind: first.kind, ref: first.ref }) : "";
  useEffect(() => { if (elsewhere) r.replace(elsewhere); }, [elsewhere, r]);
  const { data: page } = useLoad(() => (first?.kind === "page" ? api.get<Screen>(`/api/screens/${encodeURIComponent(first.ref ?? "")}`) : Promise.resolve(null)), [first?.kind, first?.ref]);
  if (!s || data === undefined || procs === undefined || elsewhere || (inApp && !app) || (first?.kind === "page" && !page)) return null;
  const creatable = (procs ?? []).some((p) => canCreate(acc, p.key));
  const screen = withoutEmpty(page ?? (inApp ? undefined : portalFor(data ?? [], s.roles)) ?? DEFAULT_HOME, new Set(creatable ? [] : ["newCase"]));
  const w = work ?? [];
  const late = w.filter((x) => overdue(x.dueAt)).length;
  const next = () => api.post<Work>("/api/work/next").then((x) => r.push(`/work/${x.id}`)).catch(() => r.push("/work"));
  return (
    <Page title={!work ? `${t("Hello")} ${s.name}` : w.length ? `${t("Work waiting for you")} ${w.length} ${t("items")}` : t("No work right now")}
      actions={<>{late > 0 && <span className="late-t small">{t("Overdue")} {late}</span>}{w.length > 0 && <button className="btn" onClick={next}>{t("Get next work")}</button>}</>}>
      {flash && <div className="ok" role="status">{flash}</div>}
      {(apps ?? []).length > 0 && <nav className="tiles my-apps" aria-label={t("Apps")}>{apps!.map((a) => (
        <a key={a.key} className="tile" href={withTenant(`/a/${a.key}/home`)}><b>{tx(a.name)}</b>{a.work > 0 && <span className="small muted">{t("Work waiting for you")} {a.work}</span>}</a>))}</nav>}
      <ScreenRenderer screen={screen} ctx={{}} />
    </Page>
  );
}
