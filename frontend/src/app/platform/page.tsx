"use client";
// The platform page (/admin): tenants of this installation. For platform
// administrators, signed in to the home tenant.
import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { setTenantOverride } from "@/lib/tenant";
import { t } from "@/lib/i18n";
import { Err, Field } from "@/components/ui";

type Tenant = { key: string; name: string; active: boolean; adminEmail?: string; createdAt?: string };

export default function Platform() {
  const [home, setHome] = useState("");
  const [ok, setOk] = useState<boolean | null>(null);
  const [list, setList] = useState<Tenant[]>([]);
  const [n, setN] = useState({ key: "", name: "", adminEmail: "" });
  const [made, setMade] = useState<{ key: string; pw: string } | null>(null);
  const [e, setE] = useState<string>();
  const load = () => api.get<Tenant[]>("/api/platform/tenants").then(setList).catch((x) => setE(x.message));
  useEffect(() => {
    fetch("/api/auth/config").then((r) => r.json()).then(async (c) => {
      setHome(c.tenant); setTenantOverride(c.tenant);
      try { const me = await api.get<{ platformAdmin: boolean }>("/api/platform/me"); setOk(me.platformAdmin); if (me.platformAdmin) load(); }
      catch { setOk(false); }
    }).catch(() => setOk(false));
  }, []);
  const create = async (ev: React.FormEvent) => {
    ev.preventDefault(); setE(undefined);
    try {
      const r = await api.post<{ tenant: Tenant; adminPassword: string }>("/api/platform/tenants", n);
      setMade({ key: r.tenant.key, pw: r.adminPassword }); setN({ key: "", name: "", adminEmail: "" }); load();
    } catch (x) { setE((x as Error).message); }
  };
  const setActive = (k: string, active: boolean) => api.put(`/api/platform/tenants/${k}`, { active }).then(load).catch((x) => setE(x.message));
  if (ok === null) return <div className="platform" />;
  if (!ok) return (
    <div className="login"><div className="login-card"><h2>{t("Platform")}</h2>
      <p className="muted">{t("Sign in to the home organisation as a platform administrator, then open this page again.")}</p>
      {home && <a className="btn login-go" href={`/${home}/login`}>{t("Sign in")} · /{home}</a>}
    </div></div>
  );
  return (
    <div className="platform">
      <header className="platform-head"><b>Case Management</b><span className="muted">{t("Platform")}</span></header>
      <main className="platform-main">
        <h1>{t("Organisations")}</h1>
        <Err e={e} />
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
        <section className="card mt">
          <h3>{t("New organisation")}</h3>
          <form className="new-app" onSubmit={create}>
            <Field label={t("Name")}><input required value={n.name} onChange={(x) => setN({ ...n, name: x.target.value, key: n.key || x.target.value.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "").slice(0, 30) })} /></Field>
            <Field label={t("Address (first part of every URL)")}><input className="mono" required value={n.key} onChange={(x) => setN({ ...n, key: x.target.value.toLowerCase() })} /></Field>
            <Field label={t("First administrator's e-mail")}><input type="email" required value={n.adminEmail} onChange={(x) => setN({ ...n, adminEmail: x.target.value })} /></Field>
            <div className="bar"><button className="btn">{t("Create")}</button></div>
          </form>
          {made && <div className="ok mt">{t("Created")} /{made.key} · {t("One-time password for the first administrator (must be changed at first sign-in)")}: <span className="mono">{made.pw}</span></div>}
        </section>
      </main>
    </div>
  );
}
