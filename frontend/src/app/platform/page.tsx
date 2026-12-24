"use client";
// The platform page (/admin): tenants of this installation. For platform
// administrators, signed in to the home tenant.
import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { setTenantOverride } from "@/lib/tenant";
import { t } from "@/lib/i18n";
import { tx } from "@lowcode/core/text";
import type { Module, ModuleMade } from "@/lib/modules";
import Modules from "@/components/Modules";
import { PlatformShell } from "@/components/PlatformFrame";
import { Err, Field } from "@/components/ui";

type Tenant = { key: string; name: string; active: boolean; adminEmail?: string; createdAt?: string };

export default function Platform() {
  const [home, setHome] = useState("");
  const [ok, setOk] = useState<boolean | null>(null);
  const [list, setList] = useState<Tenant[]>([]);
  const [n, setN] = useState({ key: "", name: "", adminEmail: "" });
  const [made, setMade] = useState<{ key: string; name: string; pw: string; modules: ModuleMade[] } | null>(null);
  const [shelf, setShelf] = useState<Module[]>([]);
  const [mods, setMods] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [raw, setRaw] = useState("");
  const [e, setE] = useState<string>();
  const load = () => api.get<Tenant[]>("/api/platform/tenants").then(setList).catch((x) => setE(x.message));
  useEffect(() => {
    fetch("/api/auth/config").then((r) => r.json()).then(async (c) => {
      setHome(c.tenant); setTenantOverride(c.tenant);
      try { const me = await api.get<{ platformAdmin: boolean }>("/api/platform/me"); setOk(me.platformAdmin); if (me.platformAdmin) { load(); api.get<Module[]>("/api/starters").then(setShelf).catch((x) => setE(x.message)); } }
      catch { setOk(false); }
    }).catch(() => setOk(false));
  }, []);
  const create = async (ev: React.FormEvent) => {
    ev.preventDefault(); setE(undefined); setRaw(""); setMade(null); setBusy(true);
    try {
      const r = await api.post<{ tenant: Tenant; adminPassword: string; modules?: ModuleMade[] }>("/api/platform/tenants", { ...n, modules: mods });
      setMade({ key: r.tenant.key, name: r.tenant.name, pw: r.adminPassword, modules: r.modules ?? [] }); setN({ key: "", name: "", adminEmail: "" }); setMods([]); load();
    } catch (x) { setE((x as Error).message); setRaw((x as { raw?: string }).raw ?? ""); window.scrollTo({ top: 0 }); } finally { setBusy(false); }
  };
  const setActive = (k: string, active: boolean) => api.put(`/api/platform/tenants/${k}`, { active }).then(load).catch((x) => setE(x.message));
  if (ok === null) return <div className="platform" />;
  if (!ok) return (
    <div className="login"><div className="login-card"><h2>{t("Platform")}</h2>
      <p className="muted">{t("Sign in to the home organisation as a platform administrator, then open this page again.")}</p>
      {home && <a className="btn login-go" href={`/${home}/login`}>{t("Sign in")}, /{home}</a>}
    </div></div>
  );
  return (
    <PlatformShell at="/platform">
        <h1>{t("Organisations of the platform")}</h1>
        <Err e={e} />
        {e && raw && raw !== e && <details className="small muted"><summary>{t("What the system wrote")}</summary><p>{raw}</p></details>}
        <div className="tbl-wrap"><table className="tbl">
          <thead><tr><th>{t("Organisation")}</th><th>{t("Address")}</th><th>{t("First administrator")}</th><th>{t("Status")}</th><th /></tr></thead>
          <tbody>{list.map((x) => (
            <tr key={x.key}>
              <td>{x.name}</td><td className="mono"><a href={`/${x.key}/home`}>/{x.key}</a></td><td>{x.adminEmail ?? "-"}</td>
              <td>{x.active ? t("Active") : t("Suspended")}</td>
              <td className="r">{x.key !== home && <button className="link" onClick={() => setActive(x.key, !x.active)}>{x.active ? t("Suspend") : t("Resume")}</button>}</td>
            </tr>
          ))}</tbody>
        </table></div>
        {made && <section className="card mt" role="status">
          <h2>{made.name}</h2>
          <p>{t("The organisation is ready at")} <a className="mono" href={`/${made.key}/home`}>/{made.key}</a></p>
          <p>{t("One-time password for the first administrator (must be changed at first sign-in)")}: <span className="mono">{made.pw}</span><br /><span className="muted">{t("It is shown only here. Write it down before you leave this page.")}</span></p>
          {made.modules.length > 0 && <>
            <div className="tbl-wrap"><table className="tbl">
              <thead><tr><th>{t("Module")}</th><th>{t("Case types")}</th><th>{t("Who can open it")}</th></tr></thead>
              <tbody>{made.modules.map((m) => (
                <tr key={m.key}>
                  <td>{m.app ? <a href={`/${made.key}/${m.waits?.length ? "designer/apps" : "a"}/${m.appId ?? m.app}`}>{tx(m.title)}</a> : tx(m.title)}
                    {m.site && <div className="small">{t("Its pages for the public are still a draft: put in your own names and privacy notice, then publish them.")}</div>}
                    {!!m.waits?.length && <div className="small">{t("Its app is still a draft: choose the outside systems it uses here, then publish it.")} {m.waits.map((x) => tx(x)).join(", ")}</div>}</td><td>{m.caseTypes.join(", ")}</td>
                  <td>{[m.everyone && t("Everyone in the organisation"), ...(m.roles ?? []).map((r) => tx(r.name))].filter(Boolean).join(", ") || "-"}</td>
                </tr>))}</tbody>
            </table></div>
            <p>{t(made.modules.some((m) => m.waits?.length) ? "Nobody has the roles of the modules yet. The first administrator gives them to people under" : "The modules are in use already, but nobody has their roles yet. The first administrator gives them to people under")} <a href={`/${made.key}/admin/users`}>{t("Users")}</a>. {t("Forms, steps, pages and dashboards are changed under")} <a href={`/${made.key}/designer/apps`}>{t("Apps")}</a>.</p>
          </>}
        </section>}
        <section className="card mt">
          <h2>{t("New organisation")}</h2>
          <form onSubmit={create}>
            <div className="new-app">
              <Field label={t("Name")}><input required value={n.name} onChange={(x) => setN({ ...n, name: x.target.value, key: n.key || x.target.value.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "").slice(0, 30) })} /></Field>
              <Field label={t("Address (first part of every URL)")}><input className="mono" required value={n.key} onChange={(x) => setN({ ...n, key: x.target.value.toLowerCase() })} /></Field>
              <Field label={t("First administrator's e-mail")}><input type="email" required value={n.adminEmail} onChange={(x) => setN({ ...n, adminEmail: x.target.value })} /></Field>
            </div>
            {shelf.length > 0 && <fieldset className="mo-f">
              <legend>{t("Base modules to begin with")}</legend>
              <p className="muted">{t("Each is an app that works at once and can be changed like any other. More can be added later. Without one the organisation begins empty.")}</p>
              <Modules list={shelf} chosen={mods} onChoose={setMods} />
            </fieldset>}
            <div className="bar"><button className="btn" disabled={busy}>{busy ? t("Creating…") : t("Create")}</button></div>
          </form>
        </section>
    </PlatformShell>
  );
}
