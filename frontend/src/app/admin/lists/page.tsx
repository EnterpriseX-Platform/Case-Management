"use client";
// The register of lists: what people choose from in many forms, kept in one
// place by those who know it.
import { useState } from "react";
import Dropdown from "@lowcode/ui/Dropdown";
import Modal from "@lowcode/ui/Modal";
import Link from "@/components/TLink";
import Nothing from "@/components/Nothing";
import { Err, Field, Page } from "@/components/ui";
import { api } from "@/lib/api";
import { has, useSession } from "@/lib/useSession";
import { date } from "@lowcode/core/format";
import { learn } from "@/lib/href";
import { t } from "@/lib/i18n";
import { listError } from "@lowcode/core/listerrors";
import { identKey } from "@lowcode/core/keys";
import { listOptions, useLists } from "@lowcode/core/lists";
import type { ListDef } from "@/lib/listedit";
import { useRouter } from "@/lib/nav";
import Technical, { wrongKey } from "../../Technical";

export default function Lists() {
  const { lists, error } = useLists() as { lists?: ListDef[]; error?: string }; // our register tells more of a list than the parts ask for
  const [q, setQ] = useState(""), [fresh, setFresh] = useState(false);
  // the sign-in holds the role names of the organisation; what they may do here comes from the server
  const builds = has(useSession(), "cm:designer");
  const shown = (lists ?? []).filter((l) => !q || `${l.name} ${l.note ?? ""}`.toLowerCase().includes(q.trim().toLowerCase()));
  return (
    <Page title={t("Lists of choices")} actions={builds && <button className="btn" onClick={() => setFresh(true)}>{t("New list")}</button>}>
      <p className="muted">{t("Things people choose from in many forms, such as provinces or kinds of expense. Change an entry here and every form offers it at once.")}</p>
      <Err e={error} />
      {fresh && <NewList lists={lists ?? []} close={() => setFresh(false)} />}
      {lists && !lists.length ? <Nothing title={t(builds ? "No list yet" : "No list has been given to you to look after.")} actions={builds && <button type="button" className="btn" onClick={() => setFresh(true)}>{t("New list")}</button>}>{t(builds ? "Make the first one, then choose it as the source of a dropdown in a form." : "Whoever looks after the system chooses who keeps a list. It then stands here for you to change.")}</Nothing> : lists && <>
        {lists.length > 8 && <div className="filters"><input type="search" value={q} placeholder={t("Search")} aria-label={t("Search")} onChange={(e) => setQ(e.target.value)} /></div>}
        <div className="tbl-fit"><table className="tbl lm-reg">
          <thead><tr><th scope="col">{t("Name")}</th><th scope="col" className="num">{t("Entries")}</th><th scope="col">{t("Stands under")}</th><th scope="col">{t("Last changed")}</th></tr></thead>
          <tbody>{shown.map((l) => (
            <tr key={l.key}>
              <td><Link className="link" href={`/admin/lists/${l.key}`}>{l.name}</Link>{l.note && <div className="small muted">{l.note}</div>}</td>
              <td className="num">{l.count.toLocaleString()}{l.off > 0 && <div className="small muted">{t("not in use")} {l.off.toLocaleString()}</div>}</td>
              <td>{l.parentName ?? ""}</td><td className="nw">{date(l.updatedAt)}</td>
            </tr>))}
            {!shown.length && <tr><td colSpan={4} className="muted">{t("No results")}</td></tr>}</tbody>
        </table></div></>}
    </Page>
  );
}

function NewList({ lists, close }: { lists: ListDef[]; close: () => void }) {
  const r = useRouter(), [name, setName] = useState(""), [parent, setParent] = useState(""), [e, setE] = useState<string>(), [busy, setBusy] = useState(false);
  const taken = lists.map((l) => l.key), [typed, setTyped] = useState<string>(), key = typed ?? (name.trim() ? identKey(name, "list", [...taken, "list"]) : ""); // "list" alone says nothing: list2, list3 …
  const ready = !busy && !!name.trim() && !!key && !wrongKey(key, taken);
  const save = () => {
    setBusy(true);
    api.put<{ id?: string }>(`/api/lists/${key}`, { rev: "", list: { key, name, columns: [], parent: parent || undefined } }).then((x) => { learn("list", key, x.id ?? ""); r.push(`/admin/lists/${key}`); }).catch((x) => { setE(listError(x.message)); setBusy(false); });
  };
  return <Modal sheet title={t("New list")} onClose={close} footer={<><button className="btn-o" onClick={close}>{t("Cancel")}</button><button className="btn" disabled={!ready} onClick={save}>{t("Create")}</button></>}>
    <Err e={e} />
    <Field label={t("Name")}><input autoFocus value={name} placeholder={t("For example: District")} onChange={(x) => setName(x.target.value)} onKeyDown={(x) => { if (x.key === "Enter" && ready) save(); }} /></Field>
    {lists.length > 0 && <Field label={t("Each entry belongs to an entry of")} hint={t("For example, each district belongs to a province. Leave it empty if there is none.")}>
      <Dropdown options={listOptions(lists)} value={parent} placeholder={t("No other list")} onChange={setParent} /></Field>}
    <Technical value={key} taken={taken} onChange={setTyped} />
  </Modal>;
}
