"use client";
// Nobody knows whether something was saved over there. The person can have it
// looked up; what cannot be found out they say themselves, after a look.
import { useMemo, type ReactNode } from "react";
import { t } from "@lowcode/core/i18n";
import { tx } from "@lowcode/core/text";
import { WriteSaid } from "./BlockState";
import type { OpenWrite, Table } from "./types";
import { useRun } from "./useRun";
import { clock, fill, outcomeText } from "./words";
import type { Writer } from "./writing";

export default function Unknown({ run, system, name, children }: { run: Writer; system: string; /** the operation, where nothing around says it */ name?: string; /** how it stands there now, to compare */ children?: ReactNode }) {
  const w = run.now, reference = w.answer?.reference, busy = w.look && w.look.outcome !== "unknown";
  return <div className="warn ox-open" role="alert">
    <p>{name && <b>{name} </b>}{outcomeText({ outcome: "unknown" }, system, true)} <span className="small">{clock(w.at)}{reference && `, ${fill(t("Reference {reference}"), { reference })}`}</span></p>
    {(w.words || busy) && <p className="small">{w.words ?? outcomeText(w.look!, system)}</p>}
    {children}
    <div className="ox-acts">
      <button type="button" className={w.looked ? "btn-s" : "btn"} onClick={() => void run.look()}>{t("Look now")}</button>
      {w.looked && <><button type="button" className="btn" onClick={() => void run.settle(true)}>{t("It was saved")}</button><button type="button" className="btn-o" onClick={() => void run.settle(false)}>{t("It was not saved")}</button></>}
    </div>
  </div>;
}

/** Writes this person sent earlier whose end is still not known: also after the page was loaded again. */
export function OpenWrites({ list, table, ops, not }: { list: OpenWrite[]; table: Table; /** only of these operations */ ops: (string | undefined)[]; /** the one the page already speaks of */ not?: string }) {
  const mine = useMemo(() => list.filter((x) => ops.includes(x.op)), [list, ops.join(" ")]); // eslint-disable-line react-hooks/exhaustive-deps
  return <>{mine.filter((x) => x.request !== not).map((x) => <OpenOne key={x.request} x={x} table={table} />)}</>;
}
function OpenOne({ x, table }: { x: OpenWrite; table: Table }) {
  const run = useRun(table.key, undefined, { request: x.request, phase: "unknown", op: x.op, at: x.at }), system = tx(table.system), op = table.ops.find((o) => o.op === x.op);
  return run.now.phase === "unknown" ? <Unknown run={run} system={system} name={tx(op?.name)} /> : <WriteSaid w={run.now} system={system} />;
}
