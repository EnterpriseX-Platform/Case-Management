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
  const { prompt, confirm, node } = useDialog();
  const keep = async () => {
    const n = (await prompt(t("Save as reusable section"), t("Name"), name, { ok: t("Save") }))?.trim();
    if (!n) return;
    const old = parts.find((p) => p.name === n);
    if (old && !(await confirm(`${t("Replace the reusable section")}: ${n}?`, { ok: t("Replace"), body: <p>{t("Forms that already have it keep their copy.")}</p> }))) return;
    const key = old?.key ?? slugKey(n, "section", parts.map((p) => p.key));
    partsOf()?.keep(key, { name: n, fields: fields.map((f) => ({ ...f, page: undefined })) })
      .then(() => { reload(); say(t("Saved as a reusable section")); }).catch((x) => say(undefined, x.message));
  };
  if (!partsOf()) return null;
  return <><button type="button" className="btn-s" onClick={keep}>{t("Save as reusable section")}</button>{node}</>;
}
