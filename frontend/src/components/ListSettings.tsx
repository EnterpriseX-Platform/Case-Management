"use client";
// How a list is made: its name, the columns, when entries are valid, the list
// it belongs to and who looks after it.
import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import { listError } from "@lowcode/core/listerrors";
import { identKey } from "@lowcode/core/keys";
import { ColType, ListColumn, listOptions, useLists } from "@lowcode/core/lists";
import type { ListDef } from "@/lib/listedit";
import { useRouter } from "@/lib/nav";
import { peopleOptions, usePeople } from "@lowcode/core/people";
import { useHistory } from "@lowcode/core/useHistory";
import Dropdown from "@lowcode/ui/Dropdown";
import { Err, Field } from "./ui";
import { useDialog } from "@lowcode/ui/useDialog";

type Shape = Pick<ListDef, "name" | "note" | "columns" | "valid" | "parent" | "keepers" | "open">;
const shape = (l: ListDef): Shape => ({ name: l.name, note: l.note, columns: l.columns, valid: l.valid, parent: l.parent, keepers: l.keepers, open: l.open });
const TYPES: [ColType, string][] = [["text", "Text"], ["number", "Number"], ["date", "Date"], ["choice", "One of these"]];

export default function ListSettings({ l, onSaved, reload, onDirty }: { l: ListDef; onSaved: (l: ListDef) => void; reload: () => void; onDirty: (d: boolean) => void }) {
  const h = useHistory(shape(l)), x = h.now, ro = !l.mayShape, at = `/api/lists/${encodeURIComponent(l.key)}`;
  const { lists } = useLists(), dlg = useDialog(), r = useRouter();
  const [e, setE] = useState<string>(), [msg, setMsg] = useState<string>(), [busy, setBusy] = useState(false);
  usePeople();
  useEffect(() => { onDirty(h.dirty); }, [h.dirty]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => { if (!h.dirty) h.load(shape(l)); }, [l.rev]); // eslint-disable-line react-hooks/exhaustive-deps
  const set = (p: Partial<Shape>) => { h.set({ ...x, ...p }, Object.keys(p)[0]); setMsg(undefined); };
  const col = (i: number, p: Partial<ListColumn>) => set({ columns: x.columns.map((c, j) => (j === i ? { ...c, ...p } : c)) });
  const move = (i: number, d: number) => { const n = x.columns.slice(), [c] = n.splice(i, 1); n.splice(i + d, 0, c); set({ columns: n }); };
  const save = async () => {
    const lost = l.columns.filter((c) => !x.columns.some((y) => y.key === c.key));
    const why = [lost.length ? `${t("What the entries say in these columns is lost")}: ${lost.map((c) => c.name).join(", ")}` : "", (x.parent || "") !== (l.parent || "") && l.parent ? t("What the entries belong to is lost.") : "",
      (x.valid || "") !== (l.valid || "") && l.valid ? t("From when and until when the entries are valid is lost.") : ""].filter(Boolean);
    if (l.count && why.length && !(await dlg.confirm(t("Save although something is lost?"), { ok: t("Save"), danger: true, body: <>{why.map((w) => <p key={w}>{w}</p>)}</> }))) return;
    const sent = x;
    setBusy(true); setE(undefined);
    api.put<ListDef>(at, { rev: l.rev, list: { key: l.key, ...x } }).then((n) => { h.stored(sent); setMsg(t("Saved")); onSaved(n); }).catch((y) => setE(listError(y.message))).finally(() => setBusy(false));
  };
  const others = listOptions(lists?.filter((y) => y.key !== l.key));
  return <div className="lm-set">
    {dlg.node}<Err e={e} />
    {ro && <p className="muted">{t("You can see how this list is made. Administrators, and app builders who look after it, can change it.")}</p>}
    <section className="card">
      <Field label={t("Name")}><input value={x.name} disabled={ro} onChange={(v) => set({ name: v.target.value })} /></Field>
      <Field label={t("What it is for")}><input value={x.note ?? ""} disabled={ro} onChange={(v) => set({ note: v.target.value })} /></Field>
      <Field label={t("Each entry belongs to an entry of")} hint={t("For example, each district belongs to a province. Leave it empty if there is none.")}><Dropdown options={others} value={x.parent ?? ""} disabled={ro} placeholder={t("No other list")} onChange={(v) => set({ parent: v || undefined })} /></Field>
      <Field label={t("When an entry can be chosen")} hint={t("With dates or budget years, an entry starts and ends by itself.")}><Dropdown options={[{ value: "", label: t("While it is in use") }, { value: "date", label: t("From a date until a date") }, { value: "year", label: t("From a budget year until a budget year") }]} value={x.valid ?? ""} disabled={ro} placeholder={t("While it is in use")} onChange={(v) => set({ valid: v || undefined })} /></Field>
      <Field label={t("Who looks after the entries")} hint={t("These people can change the entries, besides the administrators.")}><Dropdown multiple options={peopleOptions(x.keepers)} value={x.keepers ?? []} fmt={(v) => l.people?.[v] ?? v} disabled={ro} placeholder={t("Administrators only")} onChange={(v) => set({ keepers: v })} /></Field>
      <Field label={t("Who may ask for its choices")}><Dropdown options={[{ value: "forms", label: t("Whoever may open a form or a list that uses it") }, { value: "open", label: t("Everybody who is signed in") }]} value={x.open === false ? "forms" : "open"} disabled={ro} onChange={(v) => set({ open: v === "open" })} /></Field>
    </section>
    <section className="card"><h3>{t("Columns beside code and name")}</h3>
      <p className="small muted">{t("What else is known about each entry, such as a budget or a name in English. Choosing the entry in a form can fill it in.")}</p>
      <div className="lm-cols">{x.columns.map((c, i) => <div key={c.key} className="lm-col">
        <input value={c.name} disabled={ro} aria-label={t("Column name")} placeholder={t("Column name")} onChange={(v) => col(i, { name: v.target.value })} />
        <Dropdown options={TYPES.map(([value, label]) => ({ value, label: t(label) }))} value={c.type} disabled={ro} a={{ "aria-label": t("Type") }} onChange={(v) => v && col(i, { type: v, options: v === "choice" ? c.options ?? [] : undefined })} />
        {!ro && <span className="lm-act"><button type="button" className="lm-mv" aria-label={`${t("Move up")}, ${c.name}`} disabled={!i} onClick={() => move(i, -1)}>↑</button><button type="button" className="lm-mv" aria-label={`${t("Move down")}, ${c.name}`} disabled={i === x.columns.length - 1} onClick={() => move(i, 1)}>↓</button>
          <button type="button" className="fb-x" aria-label={`${t("Remove")}, ${c.name}`} onClick={() => set({ columns: x.columns.filter((_, j) => j !== i) })}>×</button></span>}
        <label className="chk"><input type="checkbox" disabled={ro} checked={!!c.give} onChange={(v) => col(i, { give: v.target.checked || undefined })} /><span>{t("Given to forms")}</span></label>
        {c.type === "choice" && <textarea rows={3} disabled={ro} aria-label={`${t("One choice per line")}, ${c.name}`} placeholder={t("One choice per line")} value={(c.options ?? []).join("\n")} onChange={(v) => col(i, { options: v.target.value.split("\n") })} />}
        <span className="dev-only small mono muted">{c.key}</span>
      </div>)}</div>
      {x.columns.some((c) => c.give) && <p className="small muted">{t("Forms receive only the columns marked here.")}</p>}
      {!ro && x.columns.length < 20 && <button type="button" className="link" onClick={() => set({ columns: [...x.columns, { key: identKey("", "col", x.columns.concat(l.columns).map((c) => c.key).concat("col")), name: "", type: "text" }] })}>+ {t("Add column")}</button>}
    </section>
    {!ro && <div className="lm-save"><button className="link" disabled={!h.canUndo} onClick={h.undo}>{t("Undo")}</button><button className="link" disabled={!h.canRedo} onClick={h.redo}>{t("Redo")}</button>
      {msg && !h.dirty && <span className="ok-inline" role="status">{msg}</span>}<span className="fb-sp" />
      <button className="link danger" onClick={async () => { if (await dlg.confirm(`${t("Delete this list?")} ${l.name}`, { ok: t("Delete"), danger: true, body: <p>{t("All its entries are deleted and cannot be brought back. A list that a form uses cannot be deleted.")}</p> })) api.del(at).then(() => { onDirty(false); r.push("/admin/lists"); }).catch((y) => setE(listError(y.message))); }}>{t("Delete this list")}</button>
      {e && <button className="btn-o" onClick={() => { h.load(shape(l)); setE(undefined); reload(); }}>{t("Load it again")}</button>}
      <button className="btn" disabled={busy || !h.dirty || !x.name.trim()} onClick={save}>{t("Save changes")}</button></div>}
  </div>;
}
