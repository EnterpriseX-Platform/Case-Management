"use client";
// Two states side by side, only what differs: question, before, after.
import { fieldValue } from "@lowcode/core/format";
import { Change, Line, lines } from "./differences";
import { t } from "@lowcode/core/i18n";
import { useOrgNames } from "@lowcode/core/orgs";
import { usePeople } from "@lowcode/core/people";
import { isPerson } from "./ReadOnlyForm";

const KIND = { added: "Row added", removed: "Row taken out", changed: "" } as const;
const val = (v: unknown, x: Line) => (v === undefined || v === null || v === "" ? <span className="muted">—</span> : fieldValue(v, x.field as any));
/** All the cells of a row that came or went, in one line. */
const whole = (cs: Change[], k: "was" | "now") => cs.map((c) => `${c.field.label}: ${c.rows ? `${c.rows.length} ${t("rows")}` : fieldValue(c[k], c.field as any)}`).join(", ");

export default function Changes({ list, before, after }: { list: Change[]; before: string; after: string }) {
  useOrgNames();
  usePeople(list.some((c) => isPerson(c.field) || c.rows?.some((r) => r.cells.some((x) => isPerson(x.field)))));
  if (!list.length) return <p className="muted">{t("Nothing differs.")}</p>;
  return (
    <div className="ro-scroll"><table className="tbl fl-cmp">
      <thead><tr><th scope="col">{t("Question")}</th><th scope="col">{before}</th><th scope="col">{after}</th></tr></thead>
      <tbody>{lines(list).map((x, i) => (
        <tr key={i} className={x.kind === "added" ? "d-add" : x.kind === "removed" ? "d-del" : ""}>
          <th scope="row">{x.label}{x.row && <span className="small muted">{t("row")} {x.row}{x.name ? `, ${x.name}` : ""}</span>}{x.kind && KIND[x.kind] && <span className="tag fl-tag">{t(KIND[x.kind])}</span>}</th>
          <td data-label={before}>{x.cells ? (x.kind === "removed" ? whole(x.cells, "was") : <span className="muted">—</span>) : val(x.was, x)}</td>
          <td data-label={after}>{x.cells ? (x.kind === "added" ? whole(x.cells, "now") : <span className="muted">—</span>) : val(x.now, x)}{x.masked && <span className="small muted">{t("Changed; you see only the end of it")}</span>}</td>
        </tr>
      ))}</tbody>
    </table></div>
  );
}
