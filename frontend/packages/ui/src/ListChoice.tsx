"use client";
// A field whose choices are entries of a list. The server searches, so a list
// of thousands is as quick as one of ten.
import { useState } from "react";
import type { Field as F } from "@lowcode/core/types";
import { codesOf, filled, takesOther } from "@lowcode/core/choice";
import { t } from "@lowcode/core/i18n";
import { useChoices, useNames } from "@lowcode/core/lists";
import Dropdown from "./Dropdown";

const FEW = 12; // more than this is not a row of buttons any more

export default function ListChoice({ f, fields, v, set, ro, a, around }: {
  f: F; /** the fields beside it: a choice can fill them in */ fields?: F[]; v: any; ro?: boolean; a?: Record<string, any>;
  set: (v: any, more?: Record<string, any>) => void;
  /** What was filled in so far: of the row first, then of the form and the case. */
  around?: Record<string, any>;
}) {
  const from = f.from!, [q, setQ] = useState(""), [open, setOpen] = useState(false);
  const several = f.type === "multiselect", codes = codesOf(v), name = useNames(f, codes);
  const above = from.within ? codesOf(around?.[from.within]) : [], waits = !!from.within && !above.length;
  const radio = f.type === "radio";
  const got = useChoices(from.list, { q, within: !!from.within, in: above, only: from.only, cols: Object.keys(from.fill ?? {}), year: Number(around?.fiscalYear) || 0, limit: radio && !open ? FEW + 1 : 50 }, !waits && !ro && (open || radio));
  const pick = (x: any) => set(x || undefined, several ? undefined : filled(f, fields ?? [], got.items.find((c) => c.code === x)));
  if (radio && !takesOther(f) && !waits && !ro && !open && !got.busy && !got.error && got.items.length > 0 && got.items.length <= FEW) {
    const gone = codes.filter((c) => !got.items.some((i) => i.code === c)).map((code) => ({ code, label: name(code) })); // chosen before, not offered any more
    return <div className="radios" role="radiogroup" {...a}>{[...got.items, ...gone].map((c) => (
      <button key={c.code} type="button" role="radio" aria-checked={v === c.code} className={"radio" + (v === c.code ? " on" : "")} onClick={() => pick(c.code)}>{c.label}</button>))}</div>;
  }
  return <Dropdown a={a} multiple={several} disabled={ro || (waits && !codes.length)} allowCustom={takesOther(f)} value={several ? codes : codes[0]} onChange={(x) => pick(several && !x?.length ? undefined : x)} fmt={name}
    placeholder={waits ? "Fill in what it belongs to first" : "Select"}
    options={waits ? [] : got.items.map((c) => ({ value: c.code, label: c.label, hint: c.code }))}
    server={{ search: setQ, open: setOpen, busy: got.busy, note: got.error || (got.more ? t("There are more: type to find one") : undefined) }} />;
}
