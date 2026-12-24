"use client";
// The look of the organisation, and looks for some days (mourning, a
// celebration) that come and go by themselves.
import More from "@/components/More";
import { t } from "@/lib/i18n";
import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import DateInput from "@lowcode/ui/DateInput";
import { LookStudio } from "@lowcode/look/LookStudio";
import { ColorField, ThemeForm } from "@/components/ThemeForm";
import { usePublicHome } from "@/lib/public";
import { useSession } from "@/lib/useSession";
import { tx } from "@lowcode/core/text";
import { Err, Page } from "@/components/ui";
import { setTheme, Theme, ThemeNow, TimedTheme } from "@lowcode/look/theme";

const reload = () => api.get<ThemeNow>("/api/theme").then((x) => { setTheme(x ?? {}); return x; });

export default function ThemePage() {
  const [d, setD] = useState<Theme>();
  const [times, setTimes] = useState<TimedTheme[]>();
  const [portal, setPortal] = useState<Theme>({});
  const [tab, setTab] = useState<"org" | "portal">("org");
  const me = useSession(), { data: open } = usePublicHome();
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  useEffect(() => {
    api.get<ThemeNow>("/api/theme").then(({ now: _, portal: p, ...x }) => { setD(x); setPortal(p ?? {}); }).catch((x) => setE(x.message));
    api.get<TimedTheme[]>("/api/theme/times").then(setTimes).catch(() => setTimes([]));
  }, []);
  if (!d || !times) return <Err e={e} />;
  const save = async () => {
    try {
      if (tab === "portal") await api.put("/api/theme/portal", Object.keys(portal).length ? portal : null);
      else { await api.put("/api/theme/times", times); await api.put("/api/theme", d); }
      await reload();
      setMsg(t("Theme published")); setE(undefined);
    } catch (x: any) { setE(x.message); }
  };
  const put = (i: number, p: Partial<TimedTheme>) => { setTimes(times.map((x, n) => (n === i ? { ...x, ...p } : x))); setMsg(undefined); };
  const today = new Date().toLocaleDateString("sv-SE");
  return (
    <Page title={t("Theme")} actions={<>
      {msg && <span className="small th-ok" role="status">{msg}</span>}
      <button className="btn" onClick={save}>{t("Publish theme")}</button><More><button className="btn-o" onClick={() => { if (tab === "org") setD({}); else setPortal({}); setMsg(undefined); }}>{t("Reset to default")}</button></More>
    </>}>
      <Err e={e} />
      <div className="tabs" role="tablist">{([["org", "The organisation"], ["portal", "Pages for everyone"]] as const).map(([k, l]) => <button key={k} role="tab" aria-selected={tab === k} className={tab === k ? "on" : ""} onClick={() => { setTab(k); setMsg(undefined); setE(undefined); }}>{t(l)}</button>)}</div>
      {tab === "portal" && <LookStudio value={portal} base={d} under={[]} frame="cm-draft:" footer me={me?.id} admin onChange={(x) => { setPortal(x); setMsg(undefined); }} onError={setE}
        pages={[{ value: "/public", label: t("Online services") }, ...(open?.services ?? []).map((o) => ({ value: `/public/s/${o.app}/${o.process}`, label: `${t("Service")}: ${tx(o.title)}` })), { value: "/public/track", label: t("Follow my request") }]} />}
      {tab === "org" && <ThemeForm d={d} onChange={(x) => { setD(x); setMsg(undefined); }} onError={setE}>
        <h3 className="mt2">{t("Looks for some days")}</h3>
        {times.map((x, i) => (
          <div key={i} className="th-time">
            <div className="th-time-h"><input aria-label={t("Name")} placeholder={t("e.g. Day of mourning")} value={x.name} onChange={(v) => put(i, { name: v.target.value })} />
              {x.from <= today && today <= x.to && <span className="tag">{t("In use today")}</span>}
              <button className="btn-s danger" onClick={() => { setTimes(times.filter((_, n) => n !== i)); setMsg(undefined); }}>{t("Remove")}</button></div>
            <div className="th-time-d"><DateInput value={x.from} onChange={(v) => put(i, { from: v ?? "" })} /><span>{t("to")}</span><DateInput value={x.to} onChange={(v) => put(i, { to: v ?? "" })} />
              <label className="chk"><input type="checkbox" checked={!!x.grey} onChange={(v) => put(i, { grey: v.target.checked || undefined })} /> {t("Everything in grey")}</label></div>
            {!x.grey && <div className="th-time-c">
              <ColorField label={t("Main colour")} value={x.theme.accent} fallback={d.accent || "#0f62fe"} onChange={(v) => put(i, { theme: { ...x.theme, accent: v } })} />
              <ColorField label={t("Header bar")} value={x.theme.header} fallback={d.header || "#161616"} onChange={(v) => put(i, { theme: { ...x.theme, header: v } })} /></div>}
          </div>))}
        <button className="btn-s" onClick={() => setTimes([...times, { name: "", from: today, to: today, theme: {}, grey: true }])}>{t("Add days")}</button>
      </ThemeForm>}
    </Page>
  );
}
