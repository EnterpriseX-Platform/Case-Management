"use client";
// Tables of systems outside that the app works with.
import { useEffect, useState } from "react";
import Nothing from "@/components/Nothing";
import { Err } from "@/components/ui";
import { api, type Screen } from "@/lib/api";
import { t } from "@/lib/i18n";
import { opName, type Fits, type Need, type Told } from "@/lib/linked";
import { tx } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import { useDialog } from "@lowcode/ui/useDialog";
import { outcomeText, reasonText } from "@lowcode/data/words";
import { systemOf } from "./linked/parts";
import TablePage from "./linked/TablePage";
import Wizard from "./linked/Wizard";
import type { Shared } from "./page";

const NEED: Record<string, string> = { gone: "The system is not there any more", off: "The system is switched off", closed: "The system is not open to this app", kind: "The system is of another kind" };

/** refresh: the checks change with the system a table stands in, and the other tabs offer the pages made here. */
export function LinkedTab(s: Shared & { refresh: () => void }) {
  const { d, c, readOnly } = s, tables = c.linked ?? [], needs = c.needs ?? [], [at, setAt] = useState<string>(), [made, setMade] = useState<Screen[]>([]);
  // what the server says of the draft it has: again after every save
  const { data: told, error, reload } = useLoad(() => api.get<Told>(`/api/apps/${d.key}/linked`).then((x): Told => ({ systems: x.systems ?? [], needs: x.needs ?? [], ops: x.ops ?? [] })), [d.key, d.rev, d.draft]);
  const again = () => { reload(); s.refresh(); };
  const [e, setE] = useState<string>(), [wait, setWait] = useState<{ need: string; source: string }>();
  // a new system of the app can be matched as soon as the draft with it is stored
  const stored = !!wait && !!d.draft.needs?.some((n) => n.key === wait.need);
  useEffect(() => { if (!wait || !stored) return; api.put(`/api/apps/${d.key}/linked/needs/${wait.need}`, { source: wait.source }).then(again).catch((x) => setE(x.message)).finally(() => setWait(undefined)); }, [stored]); // eslint-disable-line react-hooks/exhaustive-deps

  const table = tables.find((x) => x.key === at), added = (x: Screen[]) => { setMade((old) => [...old, ...x]); s.refresh(); };
  if (at === "+" && told) return <Wizard s={s} told={told} close={() => setAt(undefined)} done={(x, need, source, pages) => { added(pages); if (!told.needs.some((n) => n.key === need.key && n.source === source)) setWait({ need: need.key, source }); setAt(x.key); }} />;
  if (table) return <><Err e={e} /><TablePage key={table.key} s={s} table={table} told={told} back={() => setAt(undefined)} more={made} added={added} /></>;
  const add = !readOnly && !!told?.systems.length && <button type="button" className="btn" onClick={() => setAt("+")}>{t("Link a table")}</button>;
  return <>
    <Err e={error ?? e} />
    {needs.map((n) => <Match key={n.key} n={n} app={d.key} told={told} mayOwn={d.mayOwn} off={readOnly || (!!wait && wait.need === n.key)} done={again} />)}
    {!tables.length ? told && <Nothing title={t(told.systems.length ? "No table is linked yet" : "No outside system is open to this app")} actions={add} /> : <section className="card">
      <div className="ox-h"><h3>{t("Linked tables")}</h3>{add}</div>
      <div className="cx-wrap"><table className="tbl cx"><thead><tr><th scope="col">{t("Name")}</th><th scope="col">{t("System")}</th><th scope="col">{t("Actions")}</th><th scope="col">{t("State")}</th></tr></thead>
        <tbody>{tables.map((x) => { const { system, need } = systemOf(told, x), waits = (told?.ops ?? []).filter((o) => o.state === "waits" && x.ops.some((y) => opName(x, y) === o.op)).length; return <tr key={x.key}>
          <td className="cx-main"><button type="button" className="link" onClick={() => setAt(x.key)}>{tx(x.name) || x.key}</button><div className="small muted mono">{x.object}</div></td>
          <td data-l={t("System")}>{tx(system?.name) || tx(needs.find((n) => n.key === x.need)?.name)}</td><td data-l={t("Actions")}>{x.ops.map((o) => tx(o.name) || o.key).join(", ")}</td>
          <td data-l={t("State")}>{!told || !need ? "" : need.state === "unmatched" ? t("Its system is not chosen yet") : need.state !== "ok" ? t(NEED[need.state] ?? need.state) : waits ? `${waits.toLocaleString()} ${t("wait for a second person")}` : t("Ready")}</td></tr>; })}</tbody></table></div>
    </section>}
  </>;
}

/** Which system a name of the app stands for here. The first choice is that of who builds; another one changes at once what people read. */
function Match({ n, app, told, mayOwn, off, done }: { n: Need; app: string; told?: Told; mayOwn: boolean; off: boolean; done: () => void }) {
  const at = told?.needs.find((x) => x.key === n.key), dlg = useDialog(), [e, setE] = useState<string>(), [lacks, setLacks] = useState<Fits["lacks"]>();
  // of a system that gave no answer there is no table to speak of
  const why = (code: string) => reasonText(code) || outcomeText({ outcome: ["slow", "busy", "off"].includes(code) ? code : "unreachable" }, tx(told?.systems.find((x) => x.id === at?.source)?.name));
  if (!told || !at) return null;
  const fit = told.systems.filter((x) => x.kind === n.kind), open = at.state !== "ok", options = fit.map((x) => ({ value: x.id, label: tx(x.name) }));
  if (!open && fit.length < 2) return null;
  const choose = async (source: string) => {
    if (source === (at.source ?? "")) return;
    if (at.source && !await dlg.confirm(t("Another system"), { ok: t("Use this one"), body: t("People see the records of the other system at once.") })) return;
    setE(undefined); api.put<Fits>(`/api/apps/${app}/linked/needs/${n.key}`, { source }).then((x) => { setLacks(x.fits ? undefined : x.lacks); done(); }).catch((x) => setE(x.message));
  };
  return <section className="card">{dlg.node}<div className="ox-h"><h3>{tx(n.name) || n.key}</h3>{open && at.state !== "unmatched" && <span className="small">{t(NEED[at.state] ?? at.state)}</span>}</div>
    {n.about && <p className="muted">{n.about}</p>}<Err e={e} />
    <div className="ox-line"><span className="ox-name">{t("Which system is this here?")}</span><Dropdown required placeholder="Choose" disabled={off || (!!at.source && !mayOwn)} a={{ "aria-label": `${t("Which system is this here?")} ${tx(n.name)}` }} options={options} value={at.source ?? ""} onChange={(v: string) => void choose(v)} /></div>
    {!!lacks?.length && <div className="warn ox-open" role="status"><p>{t("This system does not have everything:")}</p><ul className="ox-list-plain">{lacks.map((x, i) => <li key={i}><span className="mono">{[x.table, x.column].filter(Boolean).join(".")}</span> {why(x.code)}</li>)}</ul></div>}
  </section>;
}
