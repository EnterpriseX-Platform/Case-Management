"use client";
import { useState } from "react";
import { api, Version } from "@/lib/api";
import { AppPart, PublicService, tx } from "@/lib/app";
import { addPart, Needs, removePart, setRule } from "@/lib/appdraft";
import { t } from "@/lib/i18n";
import Link from "@/components/TLink";
import Dropdown from "@/components/Dropdown";
import { Err, Field } from "@/components/ui";
import { Toggle } from "@/components/FieldParts";
import { part, withPart } from "@/lib/text";
import { withTenant } from "@/lib/tenant";
import type { Shared } from "./page";

const usable = (v: Version) => v.status === "published" || v.status === "deprecated";
const newest = (vs: Version[] = []) => vs.find((v) => v.status === "published") ?? vs.find(usable) ?? vs[0];

const SEE = [
  { value: "own", label: "Only their own" }, { value: "org", label: "Their organisation's" }, { value: "all", label: "All" },
];

/** The micro app as a service on the web, for people without an account. */
function WebService({ p, set, need, name, readOnly, live }: { p: AppPart; set: (p: AppPart) => void; need?: Needs; name: string; readOnly: boolean; live?: string }) {
  const x = p.public;
  const ch = (y: Partial<PublicService>) => set({ ...p, public: { ...x!, ...y } });
  const lines = [{ value: "", label: t("None") }, ...(need?.lines ?? []).map((l) => ({ value: l.key, label: l.label }))];
  return <div className="ap-web">
    <Toggle label={t("Open to everyone on the web, without an account")} on={!!x} disabled={readOnly || (!x && !!need?.noPublic)} set={(on) => set({ ...p, public: on ? { title: name, intro: "" } : undefined })} />
    {need?.noPublic && <div className={x ? "warn" : "small muted"}>{need.noPublic.split(": ").map((y, i) => (i ? y : t(y))).join(": ")}</div>}
    {x && <>
      <div className="row2">{(["th", "en"] as const).map((l) => <div key={l}>
        <Field label={`${t("Name of the service")} (${l === "th" ? "ไทย" : "English"})`}><input disabled={readOnly} value={part(x.title, l)} onChange={(v) => ch({ title: withPart(x.title, l, v.target.value) })} /></Field>
        <Field label={`${t("Who it is for and what to prepare")} (${l === "th" ? "ไทย" : "English"})`}><textarea rows={3} disabled={readOnly} value={part(x.intro, l)} onChange={(v) => ch({ intro: withPart(x.intro, l, v.target.value) })} /></Field></div>)}</div>
      <div className="ap-web3">
        <Field label={t("Done within (working days)")}><input inputMode="numeric" disabled={readOnly} value={x.days ?? ""} onChange={(v) => ch({ days: Math.min(999, Number(v.target.value.replace(/\D/g, ""))) || undefined })} /></Field>
        <div className="fld"><span className="fld-l">{t("Question with the name of the person")}</span><Dropdown disabled={readOnly} value={x.name ?? ""} onChange={(v) => ch({ name: v || undefined })} options={lines} /></div>
        <div className="fld"><span className="fld-l">{t("Question with the e-mail address")}</span><Dropdown disabled={readOnly} value={x.email ?? ""} onChange={(v) => ch({ email: v || undefined })} options={lines} /></div>
      </div>
      {live && <a className="link" href={withTenant(live)} target="_blank" rel="noopener noreferrer">{t("Open the page for everyone")}</a>}
    </>}
  </div>;
}

export function PartsTab({ c, edit, readOnly, procs, versions, needs, nameOf, d }: Shared) {
  const [e, setE] = useState<string>();
  const parts = c.parts ?? [];
  const add = async (key: string) => {
    const v = newest(versions[key]);
    if (!v) { setE(t("This micro app has no version yet")); return; }
    try {
      const n = await api.get<Needs>(`/api/versions/${v.id}/needs`);
      const more: [AppPart, Needs][] = [];
      for (const k of n.children) { // what its cases open comes along
        const cv = newest(versions[k]);
        if (cv) more.push([{ process: k, versionId: cv.id, versionNo: cv.no }, await api.get<Needs>(`/api/versions/${cv.id}/needs`)]);
      }
      // onto the draft as it is by now
      edit((now) => more.reduce((x, [p, needs]) => addPart(x, p, nameOf(p.process), needs), addPart(now, { process: key, versionId: v.id, versionNo: v.no, rules: [] }, nameOf(key), n)));
      setE(undefined);
    } catch (x: any) { setE(x.message); }
  };
  const set = (p: AppPart) => edit({ ...c, parts: parts.map((x) => (x.process === p.process ? p : x)) });
  const roles = [{ key: "*", name: t("Everyone in the app") }, ...(c.roles ?? []).map((r) => ({ key: r.key, name: tx(r.name) || r.key }))];
  const free = procs.filter((p) => !parts.some((x) => x.process === p.key) && versions[p.key]?.length);
  return (
    <>
      <Err e={e} />
      {!parts.length && <p className="muted">{t("A micro app is one kind of work with its own flow, forms and rules. The app can hold several, and one micro app can be in several apps without their cases mixing.")}</p>}
      {parts.map((p) => {
        const vs = (versions[p.process] ?? []).filter((v) => usable(v) || v.id === p.versionId);
        const cur = vs.find((v) => v.id === p.versionId), top = newest(vs), later = top && cur && top.no > cur.no && usable(top) ? top : undefined;
        return (
          <section className="card" key={p.process}>
            <div className="ap-h">
              <h3>{nameOf(p.process)}</h3>
              <Dropdown disabled={readOnly} value={p.versionId} onChange={(v) => { const x = vs.find((y) => y.id === v); if (x) set({ ...p, versionId: x.id, versionNo: x.no }); }}
                options={vs.map((v) => ({ value: v.id, label: `${t("Version")} ${v.no}`, hint: v.status === "published" ? t("published") : v.status === "deprecated" ? t("older") : t("published with the app") }))} />
              {later && <button className="btn-s" disabled={readOnly} onClick={() => set({ ...p, versionId: later.id, versionNo: later.no })}>{t("Use version")} {later.no}</button>}
              {cur && <Link className="link" href={`/studio/${p.process}/${cur.id}/lifecycle`}>{t("Flow and forms")}</Link>}
              <label className="ap-pre"><span>{t("Case numbers start with")}</span><input className="mono" maxLength={20} disabled={readOnly} value={p.prefix ?? ""} placeholder={procs.find((x) => x.key === p.process)?.numberPrefix || p.process.toUpperCase()}
                onChange={(x) => set({ ...p, prefix: x.target.value.toUpperCase().replace(/[^A-Z0-9-]/g, "") || undefined })} /></label>
              {!readOnly && <button className="link danger" onClick={() => edit(removePart(c, p.process, parts.filter((x) => x !== p).map((x) => needs[x.versionId] ?? { roles: [], children: [] })))}>{t("Remove")}</button>}
            </div>
            <div className="tbl-wrap"><table className="tbl ap-rules">
              <thead><tr><th>{t("Who")}</th><th>{t("May open a case")}</th><th>{t("Sees the cases")}</th><th>{t("Manages them")}</th></tr></thead>
              <tbody>{roles.map((r) => {
                const x = p.rules?.find((y) => y.role === r.key);
                return (
                  <tr key={r.key}><td>{r.name}</td>
                    <td><input type="checkbox" disabled={readOnly} aria-label={`${r.name}: ${t("May open a case")}`} checked={!!x?.create} onChange={(y) => set(setRule(p, r.key, { create: y.target.checked }))} /></td>
                    <td><Dropdown disabled={readOnly || !!x?.manage && !x.see} value={x?.see || "own"} onChange={(v) => set(setRule(p, r.key, { see: v === "own" || !v ? "" : v }))} options={SEE.map((o) => ({ value: o.value, label: t(o.label) }))} /></td>
                    <td><input type="checkbox" disabled={readOnly || r.key === "*"} aria-label={`${r.name}: ${t("Manages them")}`} checked={!!x?.manage} onChange={(y) => set(setRule(p, r.key, { manage: y.target.checked }))} /></td></tr>
                );
              })}</tbody>
            </table></div>
            <div className="small muted">{t("People also see the cases they opened or worked on. Managing means reassigning, moving and cancelling.")}</div>
            {needs[p.versionId] && <WebService p={p} set={set} need={needs[p.versionId]} name={nameOf(p.process)} readOnly={readOnly} live={d.live && p.public ? `/public/s/${d.key}/${p.process}` : undefined} />}
          </section>
        );
      })}
      {!readOnly && <div className="ap-add"><Dropdown placeholder="+ Add a micro app" value={undefined} onChange={(k) => k && add(k)} options={free.map((p) => ({ value: p.key, label: p.name, hint: newest(versions[p.key])?.status === "published" ? undefined : t("published with the app") }))} /></div>}
    </>
  );
}
