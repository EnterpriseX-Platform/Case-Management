"use client";
// Actions on systems outside that need a second person, each ticked by hand.
// A name like "Close" is only what the builder says: what is really called
// stands first.
import { useCallback, useEffect, useRef, useState, type RefObject } from "react";
import { Err } from "@/components/ui";
import { api, type UserProfile } from "@/lib/api";
import type { AppContent } from "@/lib/app";
import type { Release } from "@/lib/appdraft";
import { t } from "@/lib/i18n";
import { findOp, isWrite, ruleFields, toRules, type Linked, type LinkedOp, type Shape, type Told, type ToApprove } from "@/lib/linked";
import { dt } from "@lowcode/core/format";
import { tx } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";
import { fill } from "@lowcode/data/words";
import { ruleWords } from "@lowcode/ui/RuleList";
import { setText } from "./linked/Actions";
import { rolesText, systemOf } from "./linked/parts";
import { rowWords } from "./linked/RowRules";

/** Sends the ticked approvals; it throws when one is refused. */
export type Sends = () => Promise<void>;
const NOT: Record<string, string> = {
  duty: "Your duties in this app do not include it.", hands: "You shaped this action yourself: somebody else has to approve it.",
  asked: "You asked for this release: somebody else has to approve its actions.", moved: "You changed where this system stands: somebody else has to approve it again.",
};

/** first: filled in here while a release waits; without it the ticked ones are sent with a button of their own. */
export function LinkedApprovals({ app, release, users, first }: { app: string; release: number; users: UserProfile[]; first?: RefObject<Sends | null> }) {
  const { data: told, error, reload } = useLoad(() => api.get<Told>(`/api/apps/${app}/linked?release=${release}`), [app, release]);
  const { data: rel } = useLoad(() => api.get<Release>(`/api/apps/${app}/releases/${release}`), [app, release]);
  const [ticked, setTicked] = useState<string[]>([]), [e, setE] = useState<string>(), [busy, setBusy] = useState(false), ops = told?.ops ?? [];
  const post = useCallback((o: ToApprove, ok: boolean) => api.post(`/api/apps/${app}/linked/approvals`, { release, op: o.op, sum: o.sum, ok, note: "" }), [app, release]);
  // one after the other: the first that is refused stops the rest, and the release with it
  const send = useCallback(async () => {
    const chosen = ops.filter((o) => o.state === "waits" && o.may && ticked.includes(o.op));
    try { for (const o of chosen) await post(o, true); setTicked([]); } finally { if (chosen.length) reload(); }
  }, [ops, ticked, post, reload]); // eslint-disable-line react-hooks/exhaustive-deps
  const now = useRef(send);
  now.current = send;
  useEffect(() => { if (!first) return; first.current = () => now.current(); return () => { first.current = null; }; }, [first]);
  const act = (f: () => Promise<unknown>) => { setBusy(true); setE(undefined); f().then(reload).catch((x) => { setE(x.message); reload(); }).finally(() => setBusy(false)); };
  if (!ops.length) return <Err e={error} />;
  const c = rel?.content;
  return <div className="ox-approve"><h3>{t("Actions in other systems")}</h3><Err e={error ?? e} />
    <ul className="ox-asks">{ops.map((o) => { const at = findOp(c?.linked, o.op), name = at ? `${tx(at.table.name) || at.table.key}: ${tx(at.op.name) || at.op.key}` : o.op; return <li key={o.op}>
      {o.state === "approved" ? <p><b>{name}</b> <span className="small muted">{fill(t("Approved by {name}, {date}"), { name: users.find((u) => u.id === o.by)?.name ?? o.by, date: dt(o.at) })}</span></p>
        : <label className="chk"><input type="checkbox" disabled={!o.may || busy} checked={ticked.includes(o.op)} onChange={(x) => setTicked((l) => (x.target.checked ? [...l, o.op] : l.filter((y) => y !== o.op)))} /> {name}</label>}
      {c && at && <Told1 o={o} table={at.table} op={at.op} c={c} told={told} app={app} weak={(rel?.checks ?? []).some((x) => x.code === "linked-weak" && [tx(at.table.name), at.table.key].includes(x.args?.table ?? ""))} />}
      {o.state === "waits" && !o.may && <p className="small">{t(NOT[o.not ?? ""] ?? NOT.duty)}</p>}
      {o.state === "approved" && o.mayEnd && <button type="button" className="link danger small" disabled={busy} onClick={() => act(() => post(o, false))}>{t("End the approval")}</button>}</li>; })}</ul>
    {!first && ops.some((o) => o.state === "waits" && o.may) && <button type="button" className="btn" disabled={busy || !ticked.length} onClick={() => act(send)}>{t("Approve what is ticked")}</button>}
  </div>;
}

const ROW: Record<LinkedOp["does"], string> = { list: "Reads rows of {table}", open: "Reads one row of {table}", add: "Adds a row to {table}", change: "Changes a row of {table}", remove: "Removes a row from {table}" };
function Told1({ o, table, op, c, told, app, weak }: { o: ToApprove; table: Linked; op: LinkedOp; c: AppContent; told?: Told; app: string; weak: boolean }) {
  const call = o.call, cols = table.columns, fields = ruleFields(cols, tx), name = (k: string) => tx(cols.find((x) => x.key === k)?.label) || k, { need } = systemOf(told, table);
  // what goes along when a row is removed; an API does not tell
  const { data: along } = useLoad(async () => (op.does === "remove" && !op.rest && need?.source ? (await api.post<Shape>(`/api/apps/${app}/linked/shape`, { source: need.source, object: table.object }).catch(() => undefined))?.along ?? [] : []), [app, op.key, table.object, need?.source]);
  const touched = isWrite(op) ? [...(op.inputs ?? []).map((x) => x.column), ...(op.set ?? []).map((x) => x.column)] : op.columns ?? [], personal = cols.filter((x) => x.personal && (touched.includes(x.key) || table.title === x.key)).map((x) => tx(x.label) || x.key);
  const words = (rules: { field: string; op: string; value?: string }[]) => rules.map((r) => ruleWords(r, fields));
  const open = table.ops.find((x) => x.does === "open");
  return <dl className="ox-says">
    <dt>{t("What is really called")}</dt><dd>{call?.method ? <><span className="ox-call">{call.method} {call.path}</span>
      {!!call.fixed?.length && <div className="small">{t("Always sent along")}: <span className="ox-call">{call.fixed.map((x) => `${x.name}=${x.value}`).join(", ")}</span></div>}
      {call.whole && <div className="small">{t("The whole record is replaced.")}</div>}
      {(!!call.good?.length || call.yes) && <div className="small">{t("Counts as a yes")}: <span className="ox-call">{[...(call.good ?? []).map(String), ...(call.yes ? [`${call.yes.at.join(".")} = ${call.yes.is.join(", ")}`] : [])].join("; ")}</span></div>}
      {call.open && <div className="small">{t("Checked against")}: <span className="ox-call">{call.open.method} {call.open.path}</span></div>}</>
      : fill(t(ROW[op.does]), { table: call?.object ?? table.object })}</dd>
    <dt>{t("System")}</dt><dd>{[tx(need?.name) || tx(c.needs?.find((n) => n.key === table.need)?.name), o.where].filter(Boolean).join(", ")}</dd>
    <dt>{t("Who")}</dt><dd>{rolesText(c, op.roles) || t("Nobody")}</dd>
    {(op.does === "add" || op.does === "change") && <><dt>{t("May fill in")}</dt><dd>{(op.inputs ?? []).map((x) => name(x.column) + (x.needed ? ` (${t("must be filled in")})` : "")).join(", ") || t("None")}</dd>
      <dt>{t("Always set")}</dt><dd>{(op.set ?? []).map((x) => `${name(x.column)} = ${setText(x)}`).join(", ") || t("None")}</dd></>}
    {!isWrite(op) && <><dt>{t("Shows")}</dt><dd>{(op.columns ?? []).map(name).join(", ")}</dd></>}
    <dt>{t("Which rows")}</dt><dd>{table.rows.length ? <ul className="ox-list-plain">{table.rows.map((r, i) => <li key={i}>{rolesText(c, r.roles)}: {rowWords(r, table, words)}</li>)}</ul> : t("None")}</dd>
    {!!op.where?.length && <><dt>{t("Only when")}</dt><dd>{words(toRules(op.where)).join(", ")}</dd></>}
    {(personal.length > 0 || o.why === "personal") && <><dt>{t("Personal data")}</dt><dd>{personal.join(", ")}{o.party && <div className="small">{t("Given or received by")}: {o.party}</div>}</dd></>}
    {!!along?.length && <><dt>{t("Goes along")}</dt><dd className="mono">{along.join(", ")}</dd></>}
    {(op.does === "change" || op.does === "remove") && (weak || (!!op.rest && !(op.rest.etag && open?.rest?.etag))) && <><dt>{t("At the same moment")}</dt><dd>{t("A change of somebody else at the very same moment may not be noticed.")}</dd></>}
  </dl>;
}
