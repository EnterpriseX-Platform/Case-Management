"use client";
// Putting an app together, step by step: micro apps, roles, menu, people,
// privacy notice, publishing. Every change is kept at once in the draft;
// people see it when a release is approved.
import { useParams, usePathname, useSearchParams } from "@/lib/nav";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { api, ProcessDef, Screen, SESSION_BACK, UserProfile, Version } from "@/lib/api";
import { AppContent, tx } from "@/lib/app";
import { Access, AppDetail, Check, Duty, Needs } from "@/lib/appdraft";
import { Saver, SaveState } from "@/lib/appsave";
import { t } from "@/lib/i18n";
import { setDraft as setPreview, withTenant } from "@/lib/tenant";
import { useLoad } from "@lowcode/core/useLoad";
import { Err, Page } from "@/components/ui";
import Link from "@/components/TLink";
import { AccessTab } from "./AccessTab";
import { ApiTab } from "./ApiTab";
import { DataTab } from "./DataTab";
import { LinkedTab } from "./LinkedTab";
import { LookTab } from "./LookTab";
import { MenuTab } from "./MenuTab";
import { versionsOf } from "@/lib/pick";
import { PartsTab } from "./PartsTab";
import { PublishTab } from "./PublishTab";
import { NoticeTab, RolesTab } from "./RolesTab";
import { SiteAnswers, SiteTab } from "./SiteTab";

export type Shared = {
  d: AppDetail; c: AppContent; edit: (c: AppContent | ((c: AppContent) => AppContent)) => void; readOnly: boolean;
  /** Who may open the app and who looks after it, as shown now; save changes them at once. */
  access: Access; team: Duty[]; save: (b: { access?: Access; team?: Duty[] }) => void;
  /** Says that the list of who may use the app, as shown, was gone through. */
  review: () => void;
  procs: ProcessDef[]; users: UserProfile[]; orgRoles: string[]; screens: Screen[]; dashboards: { id: string; /** the name definitions use */ key?: string; name: string }[]; reports: { id: string; key?: string; name: string; kind?: string; live?: number }[];
  versions: Record<string, Version[]>; needs: Record<string, Needs>; nameOf: (process: string) => string;
};

const TABS = [
  { key: "parts", label: "Micro apps" }, { key: "roles", label: "Roles" }, { key: "linked", label: "Outside data" }, { key: "menu", label: "Menu and first page" },
  { key: "look", label: "Look" }, { key: "site", label: "Public site" }, { key: "access", label: "Who uses it" }, { key: "notice", label: "Privacy notice" }, { key: "data", label: "Data sets" }, { key: "api", label: "Connect other systems" }, { key: "publish", label: "Check and publish" },
];

export default function AppPage() {
  const { key } = useParams<{ key: string }>();
  const path = usePathname();
  const q = useSearchParams();
  const [tab, setTab] = useState(q.get("tab") ?? "parts");
  const open = (k: string) => { setTab(k); history.replaceState(null, "", withTenant(`${path}?tab=${k}`)); };
  const { data: d, error, setData, reload } = useLoad(() => api.get<AppDetail>(`/api/apps/${key}`), [key]);
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const { data: users } = useLoad(() => api.get<UserProfile[]>("/api/users").catch(() => [] as UserProfile[]));
  const { data: orgRoles } = useLoad(() => api.get<string[]>("/api/role-names").catch(() => [] as string[]));
  const { data: screens, reload: readScreens } = useLoad(() => api.get<Screen[]>("/api/screens"));
  const { data: reports } = useLoad(() => api.get<Shared["reports"]>("/api/report-templates").catch(() => []));
  const { data: dashboards } = useLoad(() => api.get<Shared["dashboards"]>("/api/dashboards").catch(() => []));
  const [c, setC] = useState<AppContent>();
  const [access, setAccess] = useState<Access>({});
  const [team, setTeam] = useState<Duty[]>([]);
  const [st, setSt] = useState<SaveState>({ state: "" });
  const { data: versions } = useLoad(async () => Object.fromEntries(await Promise.all((procs ?? []).map(async (p) => [p.key, await api.get<Version[]>(`/api/processes/${p.key}/versions`) ?? []] as const))), [procs]);
  const pins = Array.from(new Set((c?.parts ?? []).flatMap(versionsOf))).join(",");
  const { data: needs } = useLoad(async () => Object.fromEntries(await Promise.all(pins.split(",").filter(Boolean).map(async (v) => [v, await api.get<Needs>(`/api/versions/${v}/needs`).catch(() => ({ roles: [], children: [] }))] as const))), [pins]);

  const saver = useMemo(() => new Saver<AppContent, Access, Duty[]>((body) => api.put<{ rev: number }>(`/api/apps/${key}`, body), setSt), [key]);
  const now = useRef<AppContent>(undefined); // the draft as shown, for changes that come after a request
  const show = useCallback((x: AppDetail) => {
    saver.loaded(x.rev);
    now.current = x.draft;
    setC(x.draft); setAccess(x.access); setTeam(x.team ?? []); setData(x);
  }, [saver, setData]);
  const first = useRef("");
  useEffect(() => { if (d && first.current !== d.key) { first.current = d.key; show(d); } }, [d, show]);
  // after a save: what the checks say now, and what a colleague changed meanwhile
  const refresh = useCallback(async () => {
    const x = await api.get<AppDetail>(`/api/apps/${key}`);
    if (saver.dirty) return; // typed on: the next save asks again
    if (x.rev !== saver.rev) show(x); else setData(x);
  }, [key, saver, setData, show]);
  useEffect(() => { if (st.state === "saved") refresh().catch(() => {}); }, [st, refresh]);
  const edit = useCallback((x: AppContent | ((c: AppContent) => AppContent)) => {
    const n = typeof x === "function" ? x(now.current!) : x;
    now.current = n; setC(n); saver.put({ draft: n });
  }, [saver]);
  const save = useCallback((b: { access?: Access; team?: Duty[] }) => {
    if (b.access) setAccess(b.access);
    if (b.team) setTeam(b.team);
    saver.put(b, 0);
  }, [saver]);
  useEffect(() => {
    const leave = (ev: BeforeUnloadEvent) => { if (saver.dirty) ev.preventDefault(); };
    const back = () => { if (saver.dirty) void saver.flush(); };
    window.addEventListener("beforeunload", leave);
    window.addEventListener(SESSION_BACK, back);
    return () => { window.removeEventListener("beforeunload", leave); window.removeEventListener(SESSION_BACK, back); void saver.flush(); };
  }, [saver]);
  // stops what builds on the draft when the draft could not be stored
  const flush = useCallback(async () => { if (!await saver.flush()) throw new Error(t("Your last changes are not stored yet: put right what the message above says")); }, [saver]);
  const review = () => { flush().then(() => api.post(`/api/apps/${key}/review`, { rev: saver.rev })).then(refresh).catch((x) => setSt({ state: "", error: x.message })); };
  const again = async () => { const x = await api.get<AppDetail>(`/api/apps/${key}`); show(x); };

  if (!d || !c || !procs || !users || !screens || !dashboards || !reports || !versions || !needs || !orgRoles) return <Err e={error} />;
  const shared: Shared = { d, c, edit, access, team, save, review, readOnly: !d.mayEdit, procs, users, orgRoles, screens, dashboards, reports, versions, needs, nameOf: (k) => procs.find((p) => p.key === k)?.name ?? k };
  const bad = (k: string) => d.checks.filter((x: Check) => x.level === "error" && x.tab === k).length;
  const at = TABS.findIndex((x) => x.key === tab);
  const preview = async () => { if (!await saver.flush()) return; setPreview({ app: d.key, id: d.id }); window.open(withTenant(`/a/${d.key}/home`), "_blank"); setPreview(null); };
  return (
    <Page title={tx(c.name)} crumb={{ href: "/designer/apps", label: t("Apps") }} actions={<>
      <span className="small muted" role="status">{st.state === "saving" ? t("Saving…") : st.error ? t("Not stored yet") : st.state === "saved" ? t("Saved in the draft") : d.live ? `${t("Release")} ${d.live} ${t("is in use")}` : t("Not published yet")}</span>
      {!!d.live && <a className="btn-s" href={withTenant(`/a/${d.key}/home`)}>{t("Open the app")}</a>}
      <button className="btn-s" onClick={preview}>{t("Preview")}</button></>}>
      <div className="steps-nav" role="tablist">{TABS.map((x, i) => (
        <button key={x.key} role="tab" aria-selected={x.key === tab} className={x.key === tab ? "on" : ""} onClick={() => open(x.key)}>
          <i className={bad(x.key) ? "todo" : ""}>{bad(x.key) ? "!" : i + 1}</i>{t(x.label)}</button>
      ))}</div>
      <Err e={error ?? st.error} />
      {st.conflict && <div className="bar"><button className="btn-s" onClick={again}>{t("Load it again")}</button><span className="small muted ap-side">{t("Your last change is not in it: make it again afterwards.")}</span></div>}
      {tab === "parts" && <PartsTab {...shared} />}
      {tab === "roles" && <RolesTab {...shared} />}
      {tab === "linked" && <LinkedTab {...shared} refresh={() => { refresh().catch(() => {}); readScreens(); }} />}
      {tab === "menu" && <MenuTab {...shared} />}
      {tab === "look" && <LookTab {...shared} />}
      {tab === "site" && <SiteTab {...shared} />}<SiteAnswers {...shared} />
      {tab === "access" && <AccessTab {...shared} />}
      {tab === "notice" && <NoticeTab {...shared} />}
      {tab === "data" && <DataTab {...shared} />}
      {tab === "api" && <ApiTab {...shared} open={open} />}
      {tab === "publish" && <PublishTab {...shared} open={open} flush={flush} reload={() => { if (saver.dirty) refresh().catch(() => {}); else again().catch(() => {}); }} />}
      {at < TABS.length - 1 && <div className="bar"><button className="btn-o" onClick={() => open(TABS[at + 1].key)}>{t("Next")}: {t(TABS[at + 1].label)} →</button>
        {tab === "parts" && <Link className="link" href="/studio">{t("Make a new micro app")}</Link>}</div>}
    </Page>
  );
}
