"use client";
// Sections kept to be used again in other forms: the list in the form builder,
// and keeping one. What is inserted is a copy.
import { useState } from "react";
import type { Field as F } from "@lowcode/core/types";
import { type FormPart, partsOf } from "./sources";
export type { FormPart };
import { t } from "@lowcode/core/i18n";
import { slugKey } from "@lowcode/core/keys";
import { useLoad } from "@lowcode/core/useLoad";
import { RowBtn } from "./TableInput";
import { Err } from "@lowcode/ui/basic";
import Modal from "@lowcode/ui/Modal";
import { useDialog } from "@lowcode/ui/useDialog";


export function useFormParts() {
  const { data, reload } = useLoad(() => Promise.resolve(partsOf()?.all() ?? [] as FormPart[]));
  return { parts: data ?? [], reload };
}

export function PartList({ parts, reload, onInsert, onDrag, onDrop }: { parts: FormPart[]; reload: () => void; onInsert: (p: FormPart) => void; onDrag: (p: FormPart) => void; onDrop: () => void }) {
  const { confirm, node } = useDialog();
  const [e, setE] = useState<string>();
  const remove = async (p: FormPart) => {
    if (await confirm(`${t("Delete the reusable section")}: ${p.name}`, { danger: true, ok: t("Delete"), body: <p>{t("Forms that already have it keep their copy.")}</p> }))
      partsOf()?.drop(p.key).then(() => { setE(undefined); reload(); }).catch((x) => setE(x.message));
  };
  if (!partsOf()) return null;
  return <>
    <div className="fb-grp">{t("Reusable sections")}</div>
    {parts.length ? <div className="fb-pal fp-parts">{parts.map((p) => <div key={p.key}>
      <button type="button" draggable onDragStart={() => onDrag(p)} onDragEnd={onDrop} onClick={() => onInsert(p)} title={p.fields.filter((f) => f.type !== "section").map((f) => f.label).join(", ")}><span>{p.name}</span></button>
      <RowBtn d="out" label={`${t("Delete")}: ${p.name}`} onClick={() => remove(p)} /></div>)}</div>
      : <p className="small muted fb-pad">{t("Choose a section heading in the form and press 'Save as reusable section' to use it in other forms too.")}</p>}
    <Err e={e} />{node}
  </>;
}

/** Asks for a name and keeps the section; a name that is there already is replaced after asking. */
export function KeepPart({ name, fields, parts, reload, say }: { name: string; fields: F[]; parts: FormPart[]; reload: () => void; say: (msg?: string, err?: string) => void }) {
  const { confirm, node } = useDialog();
  const [asked, setAsked] = useState<{ name: string; /** given by hand, not made from the name */ key?: string }>();
  const n = asked?.name.trim() ?? "", old = parts.find((p) => p.name === n), taken = parts.map((p) => p.key);
  const key = old?.key ?? asked?.key ?? (n ? slugKey(n, "section", taken) : "");
  const wrong = old || !key ? undefined : partsOf()?.wrong?.(key, taken) ?? (taken.includes(key) ? t("This technical name is there already") : undefined);
  const ready = !!n && !!key && !wrong;
  const keep = async () => {
    setAsked(undefined);
    if (old && !(await confirm(`${t("Replace the reusable section")}: ${n}?`, { ok: t("Replace"), body: <p>{t("Forms that already have it keep their copy.")}</p> }))) return;
    partsOf()?.keep(key, { name: n, fields: fields.map((f) => ({ ...f, page: undefined })) })
      .then(() => { reload(); say(t("Saved as a reusable section")); }).catch((x) => say(undefined, x.message));
  };
  if (!partsOf()) return null;
  return <><button type="button" className="btn-s" onClick={() => setAsked({ name })}>{t("Save as reusable section")}</button>{node}
    {asked && <Modal title={t("Save as reusable section")} onClose={() => setAsked(undefined)} footer={<><button type="button" className="btn-o" onClick={() => setAsked(undefined)}>{t("Cancel")}</button><button type="button" className="btn" disabled={!ready} onClick={keep}>{t("Save")}</button></>}>
      <label className="fld"><span className="fld-l">{t("Name")}</span><input autoFocus value={asked.name} onChange={(x) => setAsked({ ...asked, name: x.target.value })} onKeyDown={(x) => { if (x.key === "Enter" && ready) keep(); }} /></label>
      {!old && <details className="bp-show"><summary>{t("Technical name")}</summary>
        <input className="mono" aria-label={t("Technical name")} aria-invalid={wrong ? true : undefined} value={key} onChange={(x) => setAsked({ ...asked, key: x.target.value.trim() })} />
        {wrong && <span className="ferr" role="alert">{wrong}</span>}</details>}
    </Modal>}</>;
}
