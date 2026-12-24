"use client";
// One linked table on a page: its columns, which rows, the actions and where
// it is used.
import { useState } from "react";
import Link from "@/components/TLink";
import { Err } from "@/components/ui";
import type { Screen } from "@/lib/api";
import { t } from "@/lib/i18n";
import type { Linked, Told } from "@/lib/linked";
import { tx } from "@lowcode/core/text";
import { useDialog } from "@lowcode/ui/useDialog";
import { Names } from "@/app/admin/sources/parts";
import type { Shared } from "../page";
import Actions from "./Actions";
import Columns, { useShape } from "./Columns";
import { makePages, pagesOf } from "./makePages";
import { systemOf } from "./parts";
import RowRules from "./RowRules";

export default function TablePage({ s, table, told, back, more, added }: { s: Shared; table: Linked; told?: Told; back: () => void; /** pages made since this page of the browser was opened */ more: Screen[]; added: (x: Screen[]) => void }) {
  const { c, d, edit, readOnly: off } = s, need = c.needs?.find((n) => n.key === table.need), rest = need?.kind === "rest", { system, need: match } = systemOf(told, table), dlg = useDialog();
  const { data: shape, error } = useShape(d.key, table, match?.state === "ok" ? match.source : undefined, rest, tx(system?.name ?? need?.name));
  const set = (f: (t: Linked) => Linked) => edit((x) => ({ ...x, linked: (x.linked ?? []).map((y) => (y.key === table.key ? f(y) : y)) }));
  const [e, setE] = useState<string>(), [busy, setBusy] = useState(false), pages = pagesOf([...s.screens, ...more.filter((x) => !s.screens.some((y) => y.key === x.key))], c, table.key);
  const make = () => { setBusy(true); setE(undefined); makePages(d.key, table).then((x) => { edit(x.into); added(x.made); }).catch((x) => setE(x.message)).finally(() => setBusy(false)); };
  const drop = async () => {
    if (!await dlg.confirm(`${t("Take this table out")}: ${tx(table.name) || table.key}`, { ok: t("Take out"), danger: true, body: pages.length ? `${t("These pages show it")}: ${pages.map((x) => x.name).join(", ")}` : undefined })) return;
    // the name of the system goes with the last table that needs it
    edit((x) => { const linked = (x.linked ?? []).filter((y) => y.key !== table.key); return { ...x, linked, needs: x.needs?.filter((n) => n.key !== table.need || linked.some((y) => y.need === n.key)) }; });
    back();
  };
  const p = { app: d.key, c, table, set, off, rest };
  return <>
    {dlg.node}
    <div className="ds-h"><button type="button" className="link" onClick={back}>← {t("Outside data")}</button></div>
    <section className="card"><div className="ox-h"><h2>{tx(table.name) || table.key}</h2><span className="small muted">{tx(system?.name ?? need?.name)}, <span className="mono">{table.object}</span></span></div>
      <Names label={t("Name")} disabled={off} value={table.name} set={(name) => set((x) => ({ ...x, name }))} />
      {!!shape?.along?.length && <p className="small">{t("When a record is removed, these go along")}: <span className="mono">{shape.along.join(", ")}</span></p>}</section>
    <Columns {...p} shape={shape} error={error} />
    <RowRules {...p} />
    <Actions {...p} told={told} />
    <section className="card"><h3>{t("Where it is used")}</h3><Err e={e} />
      {pages.length > 0 && <ul className="ox-list-plain">{pages.map((x) => <li key={x.key}><Link className="link" href={`/designer/screens/${x.key}`}>{x.name}</Link></li>)}</ul>}
      {!off && <div className="ox-acts"><button type="button" className={pages.length ? "btn-o" : "btn"} disabled={busy || !table.ops.some((o) => ["list", "open", "add"].includes(o.does))} onClick={make}>{t("Make the pages")}</button><button type="button" className="link danger" onClick={() => void drop()}>{t("Take this table out")}</button></div>}
    </section>
  </>;
}
