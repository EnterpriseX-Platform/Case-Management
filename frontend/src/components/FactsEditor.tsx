"use client";
// Facts the administrator defines about people or organisations: a name, and
// the values allowed.
import { UserAttribute } from "@/lib/api";
import { slugKey } from "@lowcode/core/keys";
import { t } from "@/lib/i18n";
import Dropdown from "@lowcode/ui/Dropdown";
import { Empty } from "@/components/ui";

/** Before saving: a new fact gets its key from its name, an empty line goes. */
export const withKeys = (rows: UserAttribute[]) => rows.filter((r) => r.label.trim()).reduce<UserAttribute[]>((out, r) =>
  [...out, r.key ? r : { ...r, key: slugKey(r.label, "fact", rows.concat(out).map((y) => y.key), "_") }], []);

export default function FactsEditor({ rows, set, none }: { rows: UserAttribute[]; set: (r: UserAttribute[]) => void; none: string }) {
  const ch = (i: number, p: Partial<UserAttribute>) => set(rows.map((r, j) => (j === i ? { ...r, ...p } : r)));
  return <>
    {!rows.length ? <Empty>{none}</Empty> : <div className="tbl-fit"><table className="tbl">
      <thead><tr><th>{t("Name")}</th><th className="dev-only">{t("Key")}</th><th>{t("Allowed values (empty = any)")}</th><th /></tr></thead>
      <tbody>{rows.map((r, i) => (
        <tr key={i}>
          <td><input aria-label={t("Name")} value={r.label} onChange={(x) => ch(i, { label: x.target.value })} /></td>
          <td className="dev-only"><input aria-label={t("Key")} className="mono" value={r.key} onChange={(x) => ch(i, { key: x.target.value.replace(/[^A-Za-z0-9_]/g, "") })} /></td>
          <td><Dropdown multiple allowCustom options={(r.options ?? []).map((o) => ({ value: o, label: o }))} value={r.options ?? []} onChange={(v: string[]) => ch(i, { options: v })} placeholder={t("Any value")} /></td>
          <td><button className="link danger" onClick={() => set(rows.filter((_, j) => j !== i))}>{t("Remove")}</button></td>
        </tr>
      ))}</tbody>
    </table></div>}
    <button className="link" onClick={() => set([...rows, { key: "", label: "" }])}>+ {t("Add a fact")}</button>
  </>;
}
