"use client";
// One button that does one thing with the record of the page: "Close", "Remove".
import { useEffect } from "react";
import { useDialog } from "@lowcode/ui/useDialog";
import { t } from "@lowcode/core/i18n";
import { tx, type Text } from "@lowcode/core/text";
import { WriteSaid } from "./BlockState";
import { notNow } from "./RecordTable";
import type { Op, OpenWrite, Table } from "./types";
import Unknown, { OpenWrites } from "./Unknown";
import { useRun } from "./useRun";
import { fill, outcomeText } from "./words";

export default function RecordAction({ table, op, at, label, ask, tone, as, still, waiting = [], after }: {
  table: Table; op: Op; /** the sealed name of the record */ at: string; label: string; /** asked first */ ask?: Text; tone?: string; as?: string; still?: boolean; waiting?: OpenWrite[];
  after: (does: Op["does"]) => boolean;
}) {
  const system = tx(table.system), removes = op.does === "remove", dlg = useDialog(), stops = notNow(op);
  const run = useRun(table.key, (w) => { if (w.phase === "done") after(op.does); }), w = run.now;
  useEffect(() => run.reset(), [at, run]);
  const send = () => void run.send(op.op, { ref: at, ...(removes ? { sure: true } : { values: {} }) }, as, still);
  const press = async () => {
    const asked = tx(ask);
    if ((removes || asked) && !await dlg.confirm(removes ? `${label}?` : asked, { ok: label, danger: removes || tone === "red", body: removes ? <>{asked && <p>{asked}</p>}<p>{fill(t("It is removed from {system}, for every program that uses it. This cannot be undone."), { system })}</p></> : undefined })) return;
    send();
  };
  return <div className="ox-act">
    {dlg.node}<OpenWrites list={waiting} table={table} ops={[op.op]} not={w.request} />
    <div className="ox-acts"><button type="button" className={removes || tone === "red" ? "btn-o danger" : "btn"} disabled={!!stops || ["sending", "unknown"].includes(w.phase) || (removes && w.phase === "done")} onClick={() => void press()}>{label}</button>{stops && <span className="small muted">{stops}</span>}</div>
    {w.phase === "unknown" ? <Unknown run={run} system={system} /> : w.phase === "changed" ? <p className="warn" role="alert">{outcomeText(w.answer!, system, true)}</p> : <WriteSaid w={w} system={system} removing={removes} again={send} />}
  </div>;
}
