"use client";
// Everything around opening a case of this type: its numbers, the rounds in
// which it takes new cases, and starting from an earlier case.
import ContinueSettings from "@/components/ContinueSettings";
import OfferSettings from "@/components/OfferSettings";
import NumberFormat from "@/components/NumberFormat";
import TitleFrom from "@/components/TitleFrom";
import ReopenSettings from "@/components/ReopenSettings";
import RoundLine, { useRounds } from "@/components/RoundLine";
import Link from "@/components/TLink";
import { api, AskedField, CaseModel, ProcessDef, Step, Version } from "@/lib/api";
import { sightOf, type ClockRow } from "@/lib/clock";
import { t } from "@/lib/i18n";
import { useParams } from "@/lib/nav";
import { roleOptions } from "@/lib/rolenames";
import { dt } from "@lowcode/core/format";
import { useLoad } from "@lowcode/core/useLoad";
import { has, useSession } from "@/lib/useSession";

const SHORT = ["text", "enum", "select", "radio", "org", "number"];

export default function Opening() {
  const { key, vid } = useParams<{ key: string; vid: string }>();
  const s = useSession();
  const { data: p, reload } = useLoad(() => api.get<ProcessDef>(`/api/processes/${key}`), [key]);
  const { data: asked } = useLoad(() => api.get<AskedField[]>(`/api/versions/${vid}/asked`), [vid]);
  const { data: model, reload: again } = useLoad(() => api.get<CaseModel>(`/api/versions/${vid}/model`), [vid]);
  const { data: v } = useLoad(() => api.get<Version>(`/api/versions/${vid}`), [vid]);
  const { data: types } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const { data: roles } = useLoad(() => api.get<string[]>("/api/role-names").catch(() => [] as string[]));
  const { data: steps } = useLoad(() => api.get<Step[]>(`/api/versions/${vid}/steps`).catch(() => [] as Step[]), [vid]);
  const { data: plans } = useLoad(() => api.get<ClockRow[]>("/api/clock-plans").catch(() => [] as ClockRow[]));
  const rounds = useRounds(), round = p ? rounds?.[p.key] : undefined; // kept by the name, the address may hold the id
  // protected answers do not go into something everybody reads
  const fields = (asked ?? []).filter((d) => d.start && SHORT.includes(d.type) && !d.mask && !d.personal && !d.hiddenFor?.length).map((d) => ({ value: d.key, label: d.label || d.key, options: d.options }));
  const clock = plans?.find((x) => x.process === p?.key), next = clock && sightOf(clock).next;
  if (!p || !asked || !model || !v) return null;
  return (
    <>
      <NumberFormat key={`${key}.${JSON.stringify(p.number ?? null)}`} p={p} fields={fields} disabled={!has(s, "cm:designer")} onSaved={reload} />
      <TitleFrom vid={vid} value={model.titleFrom} fields={asked} disabled={v.status !== "draft" || !has(s, "cm:designer")} onSaved={again} />
      <ContinueSettings key={`${vid}.${JSON.stringify(model.continue ?? null)}`} vid={vid} value={model.continue} own={p.key} types={types ?? []} fields={asked} disabled={v.status !== "draft" || !has(s, "cm:designer")} onSaved={again} />
      <ReopenSettings key={`${vid}.${JSON.stringify(model.reopen ?? null)}`} vid={vid} value={model.reopen} steps={(steps ?? []).filter((x) => x.human)} roles={roles ?? []} disabled={v.status !== "draft" || !has(s, "cm:designer")} onSaved={again} />
      <OfferSettings key={`${vid}.${JSON.stringify(model.offers ?? null)}`} vid={vid} value={model.offers} fields={model.data} roles={roleOptions(roles ?? [])} rounds={(round?.open ?? []).map((x) => ({ value: x.name, label: x.name }))} disabled={v.status !== "draft" || !has(s, "cm:designer")} onSaved={again} />
      <section className="card">
        <div className="st-h"><h2>{t("Rounds")}</h2><Link className="btn-s" href={`/admin/rounds?type=${encodeURIComponent(key)}`}>{t("Open the rounds")}</Link></div>
        {round ? <RoundLine s={round} /> : <p className="muted">{t("New cases can be opened at any time.")}</p>}
        <p className="small muted">{t("An administrator sets when new cases are taken, without a new version.")}</p>
      </section>
      {clock && <section className="card">
        <div className="st-h"><h2>{t("Opened by the clock")}</h2><Link className="btn-s" href={`/admin/clock?type=${encodeURIComponent(key)}`}>{t("Open the rules")}</Link></div>
        <p className={next ? undefined : "muted"}>{next ? `${t("Next")}: ${dt(next)}` : t(clock.rules.length ? "No rule is switched on" : "No rule yet")}</p>
      </section>}
    </>
  );
}
