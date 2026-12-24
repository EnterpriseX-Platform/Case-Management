"use client";
// What one person can open, and which role, name or rule gives it to them.
import { api } from "@/lib/api";
import { roleText } from "@/lib/app";
import { date } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import type { AccessLine, Because, PersonAccess as Access } from "@/lib/persons";
import { useLoad } from "@lowcode/core/useLoad";
import { RIGHTS_OUT } from "@/components/TakeOut";
import { Empty, Err } from "@/components/ui";

const CAN: Record<string, string> = { view: "Reads them", work: "Works on them", manage: "Manages them" };
export const REACH: Record<string, string> = { own: "Only their own", org: "Their organisation's", below: "Their organisation's and those below it", all: "All", some: "Those that fit a condition" };
const DUTY: Record<string, string> = { owner: "Owner of the app", designer: "Designer of the app", approver: "Approver of the app", editor: "Editor of the app", dpo: "Data protection officer of the app", auditor: "Auditor of the app" };

function why(b: Because): string {
  const s = b.by === "role" ? `${t("Role")} ${roleText(b.what)}` : b.by === "name" ? t("Let in by name") : b.by === "everyone" ? t("Open to everyone") : b.by === "duty" ? t(DUTY[b.what ?? ""] ?? "Duty in the app") : t("No rules are set for it, so it is open to everyone");
  return b.until ? `${s} (${t("until")} ${date(b.until)})` : s;
}

const GROUPS: [AccessLine["kind"], string][] = [["right", "System rights"], ["area", "Areas"], ["app", "Apps"], ["cases", "Cases"], ["queue", "Work queues"]];

export default function PersonAccess({ path, name }: { path: string; name: string }) {
  const { data, error } = useLoad(() => api.get<Access>(path), [path]);
  if (!data) return <Err e={error} />;
  return <div className="pa">
    {!data.works && <div className="warn">{t("The account is switched off or has ended. Nothing below can be opened until it is used again.")}</div>}
    {data.all && <p>{name}: {t("may open every case and every app, because of the system rights below.")}</p>}
    {!data.all && !data.lines.length && <Empty>{t("There is nothing this person can open.")}</Empty>}
    {GROUPS.map(([kind, title]) => {
      const ls = data.lines.filter((l) => l.kind === kind);
      if (!ls.length) return null;
      return <section key={kind}><h3>{t(title)}</h3><div className="tbl-fit"><table className="tbl">
        <thead><tr><th>{t("Name")}</th>{kind === "cases" && <><th>{t("Can")}</th><th>{t("Which cases")}</th></>}<th>{t("Because of")}</th></tr></thead>
        <tbody>{ls.map((l, i) => <tr key={i}>
          <td>{kind === "right" || kind === "area" ? t(l.name) : l.name}{l.app && <div className="small muted">{t("in the app")} {l.app}</div>}</td>
          {kind === "cases" && <><td className="small">{t(CAN[l.can ?? ""] ?? l.can ?? "")}{l.opens && <div>{t("Opens new ones")}</div>}{RIGHTS_OUT.filter((r) => l.without?.includes(r.key)).map((r) => <div key={r.key}>{t(r.no)}</div>)}</td><td className="small">{t(REACH[l.reach ?? ""] ?? "")}</td></>}
          <td className="small">{l.why.length ? l.why.map((b, j) => <div key={j}>{why(b)}</div>) : "-"}</td></tr>)}</tbody>
      </table></div></section>;
    })}
    {!!data.closed?.length && <p className="small muted">{t("Apps this person cannot open")}: {data.closed.join(", ")}</p>}
    <p className="small muted">{t("People also see the cases they opened or worked on.")}</p>
  </div>;
}
