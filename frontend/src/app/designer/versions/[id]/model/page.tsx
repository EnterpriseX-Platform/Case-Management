"use client";
import { useStudioRedirect } from "@/components/StudioRedirect";
// Case model designer (business mode): stages and which flow steps they
// contain, the case data model with calculated fields and rules, and the
// actions users may run outside the flow.
import Link from "@/components/TLink";
import { usePathname, useSearchParams, useParams } from "@/lib/nav";
import { useEffect, useMemo, useState } from "react";
import { api, ActionDef, CaseModel, Form, ProcessDef, StageDef, Step, Version } from "@/lib/api";
import { useLoad } from "@lowcode/core/useLoad";
import { t } from "@/lib/i18n";
import { nodeType } from "@lowcode/core/format";
import Dropdown from "@lowcode/ui/Dropdown";
import DurPicker from "@lowcode/ui/DurPicker";
import ExtraSettings from "@/components/ExtraSettings";
import LetterEditor from "@/components/LetterEditor";
import { Viewer } from "@lowcode/flow/Bpmn";
import { PublicStage, StageEn } from "@/components/PublicStage";
import { TonePick } from "@lowcode/ui/Tone";
import DataFields, { DataRules } from "@/components/DataFields";
import { pickFields } from "@lowcode/ui/Pickers";
import { Err, Page, Status } from "@/components/ui";

const KINDS = [{ value: "primary", label: "Primary" }, { value: "alternate", label: "Alternate" }, { value: "resolution", label: "Resolution" }];
const ACTION_KINDS = [{ value: "update", label: "Update case data" }, { value: "stage", label: "Go to stage" }, { value: "child", label: "Open child case" }];
const SLA = ["PT8H", "P1D", "P3D", "P5D", "P7D", "P14D", "P30D", "P60D"];
import { slugKey } from "@lowcode/core/keys";
import { roleOptions } from "@/lib/rolenames";
const slug = (s: string) => s.toLowerCase().normalize("NFKD").replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") || "item";

type Tab = "stages" | "data" | "actions" | "letters";

export default function ModelDesigner() {
  const prm = useParams<{ id?: string; vid?: string }>();
  const id = (prm.id ?? prm.vid) as string; // also mounted inside the App Studio
  const { data: v } = useLoad(() => api.get<Version>(`/api/versions/${id}`), [id]);
  const { data: loaded, error } = useLoad(() => api.get<CaseModel>(`/api/versions/${id}/model`), [id]);
  const { data: forms } = useLoad(() => api.get<Form[]>("/api/forms"));
  const { data: bound } = useLoad(() => api.get<Step[]>(`/api/versions/${id}/steps`).catch(() => [] as Step[]), [id]);
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const [m, setM] = useState<CaseModel>({ stages: [], data: [], rules: [], actions: [] });
  const inStudio = !!prm.vid;
  useStudioRedirect(id, inStudio, "data");
  // the tab comes from the address (studio section or ?tab=), read on every render
  const path = usePathname();
  const search = useSearchParams();
  const fromUrl = ((q) => (q === "data" || q === "actions" || q === "letters" ? q : "stages"))(search.get("tab") ?? path.split("/")[4]) as Tab;
  const [picked, setTab] = useState<Tab | null>(null);
  const tab: Tab = inStudio ? fromUrl : picked ?? fromUrl;
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const [focus, setFocus] = useState<string>();
  useEffect(() => { if (loaded) setM({ rules: [], ...loaded }); }, [loaded]);

  // flow steps from the BPMN (activities, events, gateways)
  const steps = useMemo(() => {
    if (!v) return [] as { id: string; name: string; type: string }[];
    const out: { id: string; name: string; type: string }[] = [];
    const re = /<(\w+)\s([^>]*?)\/?>/g;
    let x: RegExpExecArray | null;
    while ((x = re.exec(v.bpmn))) {
      const tag = x[1];
      if (!/(Task|task|Event|Gateway|subProcess|callActivity)$/.test(tag) || tag.endsWith("Definition")) continue;
      const idm = /\bid="([^"]+)"/.exec(x[2]);
      const nm = /\bname="([^"]*)"/.exec(x[2]);
      if (idm) out.push({ id: idm[1], name: nm?.[1] || idm[1], type: tag });
    }
    return out;
  }, [v]);

  const draft = v?.status === "draft";
  const stageOpts = m.stages.map((s) => ({ value: s.key, label: s.name }));
  const fieldOpts = m.data.map((f) => ({ value: f.key, label: f.label }));
  const stepOpts = steps.map((s) => ({ value: s.id, label: s.name, hint: nodeType(s.type) }));
  const ownerOf = (step: string) => m.stages.find((s) => s.steps.includes(step))?.key ?? "";

  const setStage = (i: number, p: Partial<StageDef>) => setM({ ...m, stages: m.stages.map((s, j) => (j === i ? { ...s, ...p } : s)) });
  const setAction = (i: number, p: Partial<ActionDef>) => setM({ ...m, actions: m.actions.map((s, j) => (j === i ? { ...s, ...p } : s)) });
  // the forms this version uses, whatever they are called
  const used = new Set([...(bound ?? []).map((x) => x.binding.formKey), ...m.actions.map((a) => a.formKey)]);
  const picks = pickFields(m, (forms ?? []).filter((f) => used.has(f.key)));
  const assign = (step: string, stage: string) =>
    setM({ ...m, stages: m.stages.map((s) => ({ ...s, steps: s.key === stage ? [...s.steps.filter((x) => x !== step), step] : s.steps.filter((x) => x !== step) })) });
  const move = <T,>(list: T[], i: number, d: number) => {
    const j = i + d;
    if (j < 0 || j >= list.length) return list;
    const n = list.slice(); [n[i], n[j]] = [n[j], n[i]]; return n;
  };

  const save = () => api.put<CaseModel>(`/api/versions/${id}/model`, m)
    .then((x) => { setM({ rules: [], ...x }); setMsg(t("Saved")); setE(undefined); })
    .catch((x) => { setE(x.message); setMsg(undefined); });

  const unassigned = steps.filter((s) => !ownerOf(s.id) && !/Event$/.test(s.type) && !/Gateway$/.test(s.type));

  return (
    <Page title={inStudio ? t(tab === "data" ? "Data model" : tab === "actions" ? "Actions" : tab === "letters" ? "Letters" : "Stages") : `${t("Case model")}, ${v?.processKey ?? ""} v${v?.no ?? ""}`} actions={inStudio ? (draft ? <button className="btn" onClick={save}>{t("Save")}</button> : null) : <>
      {v && <Status s={v.status} />}
      <Link className="btn-o" href={`/designer/versions/${id}`}>{t("Edit flow")}</Link>
      <Link className="btn-o" href={`/designer/versions/${id}/mapping`}>{t("Step screens")}</Link>
      {draft && <button className="btn" onClick={save}>{t("Save")}</button>}
    </>}>
      <Err e={error ?? e} />{msg && <div className="ok">{msg}</div>}
      {v && !draft && <div className="warn">{t("This version cannot be edited. Copy it to a new version.")}</div>}
      {!inStudio && <div className="tabs">
        {(["stages", "data", "actions", "letters"] as Tab[]).map((x) => (
          <button key={x} className={tab === x ? "on" : ""} onClick={() => setTab(x)}>
            {x === "stages" ? `${t("Stages")} (${m.stages.length})` : x === "data" ? `${t("Data model")} (${m.data.length})` : x === "actions" ? `${t("Actions")} (${m.actions.length})` : `${t("Letters")} (${m.letters?.length ?? 0})`}
          </button>
        ))}
      </div>}

      {tab === "stages" && (
        <>
          {v && <Viewer xml={v.bpmn} active={focus ? (m.stages.find((s) => s.key === focus)?.steps ?? [focus]) : []} />}
          <section className="card mt">
            <h3>{t("Stages")}</h3>
            <table className="tbl map">
              <thead><tr><th>{t("Name")}</th><th>{t("Colour")}</th><th>{t("Name shown to the applicant")}</th><th className="dev-only">{t("Key")}</th><th>{t("Type")}</th><th>{t("Steps")}</th><th>{t("Entry step")}</th><th>SLA</th><th /></tr></thead>
              <tbody>
                {m.stages.map((s, i) => (
                  <tr key={i} onMouseEnter={() => setFocus(s.key)}>
                    <td><input value={s.name} disabled={!draft} onChange={(x) => setStage(i, { name: x.target.value, ...(s.key && !/^stage(-\d+)?$/.test(s.key) ? {} : { key: slugKey(x.target.value, "stage", m.stages.filter((_, j) => j !== i).map((y) => y.key)) }) })} />
                      <StageEn value={s.nameEn} name={s.name} disabled={!draft} onChange={(nameEn) => setStage(i, { nameEn })} /></td>
                    <td><TonePick value={s.color} label={s.name} disabled={!draft} onChange={(color) => setStage(i, { color })} /></td>
                    <td><PublicStage value={s.publicName} name={s.name} disabled={!draft} onChange={(publicName) => setStage(i, { publicName })} /></td>
                    <td className="dev-only"><input value={s.key} disabled={!draft} onChange={(x) => setStage(i, { key: slug(x.target.value) })} /></td>
                    <td><Dropdown options={KINDS} value={s.kind} disabled={!draft} onChange={(k) => setStage(i, { kind: k })} /></td>
                    <td className="small">{s.steps.map((n) => <span key={n} className="chip">{steps.find((x) => x.id === n)?.name ?? n}</span>)}</td>
                    <td><Dropdown options={stepOpts} value={s.entry} disabled={!draft} onChange={(n) => setStage(i, { entry: n })} placeholder="—" /></td>
                    <td><DurPicker list={SLA} value={s.sla} disabled={!draft} onChange={(x) => setStage(i, { sla: x })} /></td>
                    <td className="nw">{draft && <>
                      <button className="link" onClick={() => setM({ ...m, stages: move(m.stages, i, -1) })}>{t("Up")}</button>
                      <button className="link danger" onClick={() => setM({ ...m, stages: m.stages.filter((_, j) => j !== i) })}>{t("Remove")}</button>
                    </>}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            {draft && <div className="bar"><button className="btn-s" onClick={() => setM({ ...m, stages: [...m.stages, { key: `stage-${m.stages.length + 1}`, name: `Stage ${m.stages.length + 1}`, kind: "primary", steps: [] }] })}>{t("Add stage")}</button></div>}
          </section>
          <section className="card mt">
            <h3>{t("Steps by stage")}</h3>
            {unassigned.length > 0 && <div className="warn">{t("Steps without a stage")}: {unassigned.map((s) => s.name).join(", ")}</div>}
            <table className="tbl">
              <thead><tr><th>{t("Step")}</th><th>{t("Type")}</th><th>{t("Stage")}</th></tr></thead>
              <tbody>
                {steps.map((s) => (
                  <tr key={s.id} onMouseEnter={() => setFocus(s.id)}>
                    <td>{s.name}<div className="muted small dev-only">{s.id}</div></td>
                    <td className="small">{nodeType(s.type)}</td>
                    <td><Dropdown options={stageOpts} value={ownerOf(s.id)} disabled={!draft} onChange={(k) => assign(s.id, k)} placeholder="—" /></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
        </>
      )}

      {tab === "data" && <>
        <DataFields process={v?.processKey} forms={forms ?? []} data={m.data} stages={stageOpts} picks={picks} disabled={!draft} onChange={(data) => setM({ ...m, data })} />
        <DataRules rules={m.rules ?? []} picks={picks} disabled={!draft} onChange={(rules) => setM({ ...m, rules })} />
      </>}

      {tab === "letters" && <LetterEditor letters={m.letters ?? []} fields={m.data} stages={stageOpts} disabled={!draft} onChange={(letters) => setM({ ...m, letters })}
        roles={[...new Set((bound ?? []).map((x) => x.binding.role).filter((x): x is string => !!x))]} />}

      {tab === "actions" && (<>
        <section className="card">
          <h3>{t("Actions")}</h3>
          <table className="tbl map">
            <thead><tr><th>{t("Label")}</th><th>{t("Type")}</th><th>{t("Target")}</th><th>{t("Form")}</th><th>{t("Available in")}</th><th>{t("Roles")}</th><th>{t("Copy fields")}</th><th /></tr></thead>
            <tbody>
              {m.actions.map((a, i) => (
                <tr key={i}>
                  <td><input value={a.label} disabled={!draft} onChange={(x) => setAction(i, { label: x.target.value, ...(a.key && !/^action(-\d+)?$/.test(a.key) ? {} : { key: slugKey(x.target.value, "action", (m.actions ?? []).filter((_, j) => j !== i).map((y) => y.key)) }) })} /><div className="muted small mono dev-only">{a.key}</div></td>
                  <td><Dropdown options={ACTION_KINDS} value={a.kind} disabled={!draft} onChange={(k) => setAction(i, { kind: k, target: undefined })} /></td>
                  <td>
                    {a.kind === "stage" && <Dropdown options={stageOpts} value={a.target} disabled={!draft} onChange={(x) => setAction(i, { target: x })} />}
                    {a.kind === "child" && <Dropdown options={(procs ?? []).map((p) => ({ value: p.key, label: p.name }))} value={a.target} disabled={!draft} onChange={(x) => setAction(i, { target: x })} />}
                  </td>
                  <td><Dropdown options={(forms ?? []).map((f) => ({ value: f.key, label: f.name }))} value={a.formKey} disabled={!draft} onChange={(x) => setAction(i, { formKey: x })} placeholder="—" /></td>
                  <td><Dropdown multiple options={stageOpts} value={a.stages ?? []} disabled={!draft} onChange={(x) => setAction(i, { stages: x })} placeholder={t("Any stage")} /></td>
                  <td><Dropdown multiple allowCustom options={roleOptions(a.roles ?? [])} value={a.roles ?? []} disabled={!draft} onChange={(x) => setAction(i, { roles: x })} placeholder={t("All roles")} /></td>
                  <td>{a.kind === "child" && <Dropdown multiple options={fieldOpts} value={a.pass ?? []} disabled={!draft} onChange={(x) => setAction(i, { pass: x })} placeholder="—" />}</td>
                  <td>{draft && <button className="link danger" onClick={() => setM({ ...m, actions: m.actions.filter((_, j) => j !== i) })}>{t("Remove")}</button>}</td>
                </tr>
              ))}
            </tbody>
          </table>
          {draft && <div className="bar"><button className="btn-s" onClick={() => setM({ ...m, actions: [...m.actions, { key: "", label: "", kind: "update" }] })}>{t("Add action")}</button></div>}
        </section>
        <ExtraSettings value={m.extra} forms={forms ?? []} steps={(bound ?? []).filter((x) => x.human)} stages={stageOpts} disabled={!draft} onChange={(extra) => setM({ ...m, extra })} />
      </>)}
    </Page>
  );
}
