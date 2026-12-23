"use client";
// Writing one announcement: text on the left, who and when on the right.
// What people see changes only when somebody approves it.
import { useEffect, useMemo, useState } from "react";
import DateTime from "@/components/DateTime";
import Dropdown from "@/components/Dropdown";
import { FileField } from "@/components/Files";
import { NewsText, newsState } from "@/components/News";
import { RichEdit } from "@/components/RichText";
import { useDialog } from "@/components/useDialog";
import { Err, Field, Page } from "@/components/ui";
import { api } from "@/lib/api";
import { part, tx, useApp, withPart } from "@/lib/app";
import { dt } from "@/lib/format";
import { t } from "@/lib/i18n";
import { useParams, useRouter } from "@/lib/nav";
import { NewsContent, NewsRow, newsChanged, useNews } from "@/lib/news";
import { orgOptions } from "@/lib/orgs";
import { appKey } from "@/lib/tenant";
import { useLoad } from "@/lib/useLoad";
import { useSession } from "@/lib/useSession";

type Report = { people: { user: string; name: string; org?: string; at?: string; ackAt?: string }[]; read: number; acked: number };

export default function EditNews() {
  const { id } = useParams<{ id: string }>();
  const r = useRouter(), s = useSession(), dlg = useDialog();
  const { app } = useApp(!!s);
  const place = useNews(s?.id);
  const [row, setRow] = useState<NewsRow>();
  const [c, setC] = useState<NewsContent>();
  const [dirty, setDirty] = useState(false);
  const [lang, setLang] = useState<"th" | "en">("th");
  const [look, setLook] = useState(false);
  const [busy, setBusy] = useState(false);
  const [e, setE] = useState<string>();
  const { data: orgRoles } = useLoad(() => api.get<string[]>("/api/role-names").catch(() => [] as string[]));
  const { data: orgs } = useLoad(orgOptions);
  const { data: rep } = useLoad(() => (row?.live ? api.get<Report>(`/api/news-drafts/${row.id}/report`) : Promise.resolve(null)), [row?.id, row?.rev]);
  const show = (x: NewsRow) => { setRow(x); setC(x.draft); setDirty(false); setE(undefined); };
  useEffect(() => { if (id === "new") setC({ title: "" }); else api.get<NewsRow>(`/api/news-drafts/${id}`).then((x) => { show(x); if (x.state === "review") setLook(true); }).catch((x) => setE(x.message)); }, [id]);
  useEffect(() => { const h = (ev: BeforeUnloadEvent) => { if (dirty) ev.preventDefault(); }; window.addEventListener("beforeunload", h); return () => window.removeEventListener("beforeunload", h); }, [dirty]);
  const roles = useMemo(() => (appKey() ? (app?.allRoles ?? app?.roles ?? []).map((x) => ({ value: x.key, label: tx(x.name) || x.key })) : (orgRoles ?? []).map((x) => ({ value: x, label: x }))), [app, orgRoles]);
  if (!c || !place) return <Err e={e} />;
  const set = (p: Partial<NewsContent>) => { setC({ ...c, ...p }); setDirty(true); };
  const run = async (f: () => Promise<unknown>) => { setBusy(true); try { await f(); setE(undefined); newsChanged(); } catch (x: any) { setE(x.message); } finally { setBusy(false); } };
  const save = async () => {
    const x = row ? await api.put<NewsRow>(`/api/news-drafts/${row.id}`, { rev: row.rev, content: c }) : await api.post<NewsRow>("/api/news-drafts", { content: c });
    show(x);
    if (!row) r.replace(`/news/edit/${x.id}`);
    return x;
  };
  const step = (what: string, reason = "") => run(async () => {
    const x = dirty || !row ? await save() : row;
    const y = await api.post<NewsRow>(`/api/news-drafts/${x.id}/${what}`, { reason });
    if (what === "delete") r.push("/news?view=write"); else show(y);
  });
  const write = !!place.mayWrite, review = row?.state === "review";
  const ask = async (what: string, title: string, label: string) => { const why = await dlg.prompt(title, label); if (why) step(what, why); };
  return (
    <Page title={tx(c.title) || t("Write news")} crumb={{ href: "/news?view=write", label: t("News") }} actions={<>
      {row && <span className="small muted" role="status">{dirty ? t("Not saved") : newsState(row)}</span>}
      <button className="btn-s" onClick={() => setLook(!look)}>{t(look ? "Edit" : "Preview")}</button>
      {review && row?.mayApprove && !dirty ? <><button className="btn-o" disabled={busy} onClick={() => ask("return", t("Return for changes"), t("What has to change?"))}>{t("Return for changes")}</button><button className="btn" disabled={busy} onClick={() => step("approve")}>{t("Approve and show")}</button></>
        : write && <><button className="btn-o" disabled={busy || !dirty} onClick={() => run(save)}>{t("Save")}</button>
          <button className="btn" disabled={busy || (review && !dirty) || (row?.state === "done" && !dirty)} onClick={() => step("submit")}>{t("Send for approval")}</button></>}
    </>}>
      {dlg.node}<Err e={e} />
      {row?.reason && row.state === "draft" && <div className="warn">{t("Returned for changes")}: {row.reason}</div>}
      {review && row?.mine && <div className="small muted mb">{t("Somebody else approves what you wrote.")}</div>}
      {look ? <NewsText n={{ ...c, at: c.from ?? new Date().toISOString() }} /> : (
        <fieldset className="plain nw-ed" disabled={!write}>
          <section className="card">
            <div className="fb-seg nw-lang">{(["th", "en"] as const).map((x) => <button key={x} type="button" className={lang === x ? "on" : ""} aria-pressed={lang === x} onClick={() => setLang(x)}>{x === "th" ? "ไทย" : "English"}</button>)}</div>
            <Field label={t("Title")}><input value={part(c.title, lang)} onChange={(x) => set({ title: withPart(c.title, lang, x.target.value) })} /></Field>
            <Field label={t("In short (on the card)")}><textarea rows={2} value={part(c.summary, lang)} onChange={(x) => set({ summary: withPart(c.summary, lang, x.target.value) })} /></Field>
            <div className="fld"><span className="fld-l">{t("Text")}</span><RichEdit label={t("Text")} rows={14} value={part(c.body, lang)} onChange={(v) => set({ body: withPart(c.body, lang, v) })} /></div>
          </section>
          <section className="card">
            <h3>{t("Who and when")}</h3>
            <Field label={t("For")}><Dropdown multiple disabled={c.public} options={roles} value={c.roles ?? []} onChange={(v) => set({ roles: v.length ? v : undefined })} placeholder={t(appKey() ? "Everyone in the app" : "Everyone")} /></Field>
            {!!orgs?.length && <Field label={t("Organisations")}><Dropdown multiple disabled={c.public} options={orgs} value={c.orgs ?? []} onChange={(v) => set({ orgs: v.length ? v : undefined })} placeholder={t("All")} /></Field>}
            <>
              <DateTime label={t("Show from")} value={c.from} onChange={(v) => set({ from: v })} empty={t("Once approved")} />
              <DateTime label={t("Until")} value={c.to} onChange={(v) => set({ to: v })} empty={t("No end")} />
            </>
            <label className="chk"><input type="checkbox" checked={!!c.urgent} onChange={(x) => set({ urgent: x.target.checked || undefined })} /> {t("Urgent: at the top of every page until it is read")}</label>
            <label className="chk"><input type="checkbox" checked={!!c.mustRead} onChange={(x) => set({ mustRead: x.target.checked || undefined })} /> {t("Readers confirm that they have read it")}</label>
            {!!c.mustRead && !!row?.live && <label className="chk"><input type="checkbox" checked={!!c.askAgain} onChange={(x) => set({ askAgain: x.target.checked || undefined })} /> {t("Ask again those who confirmed the earlier text")}</label>}
            <label className="chk"><input type="checkbox" checked={!!c.pinned} onChange={(x) => set({ pinned: x.target.checked || undefined })} /> {t("Keep it first")}</label>
            <Field label={t("Category")}><Dropdown allowCustom options={Array.from(new Set([...place.items.map((n) => n.category), c.category].filter(Boolean) as string[])).map((x) => ({ value: x, label: x }))} value={c.category ?? ""} onChange={(v) => set({ category: v || undefined })} placeholder={t("None")} /></Field>
            <div className="fld"><span className="fld-l">{t("Picture")}</span><FileField multiple={false} value={c.image ? [c.image] : []} onChange={(v) => set({ image: v[0], imageAlt: v[0] ? c.imageAlt : undefined })} /></div>
            {c.image && <Field label={t("What the picture shows")} hint={t("Read aloud to people who cannot see it. Leave empty when it is only decoration.")}><input value={c.imageAlt ?? ""} onChange={(x) => set({ imageAlt: x.target.value || undefined })} /></Field>}
            <div className="fld"><span className="fld-l">{t("Attachments")}</span><FileField value={c.files ?? []} onChange={(v) => set({ files: v.length ? v : undefined })} /></div>
          </section>
        </fieldset>)}
      {row?.live && rep && <section className="card mt"><h3>{t("Who has read it")}</h3>
        <p>{t("Opened")} {rep.read} / {rep.people.length}{row.live.mustRead && <> · {t("Confirmed")} {rep.acked} / {rep.people.length}</>}</p>
        {row.live.mustRead && rep.acked < rep.people.length && <details><summary>{t("Not confirmed yet")} ({rep.people.length - rep.acked})</summary><ul className="nw-old">{rep.people.filter((p) => !p.ackAt).map((p) => <li key={p.user}>{p.name}{p.org && <span className="small muted"> {p.org}</span>}{p.at && <span className="small muted"> · {t("Opened")} {dt(p.at)}</span>}</li>)}</ul></details>}</section>}
      {row && write && <div className="bar">{row.live && <button className="btn-s danger" disabled={busy} onClick={async () => { if (await dlg.confirm(t("Take this news down?"), { body: t("Nobody sees it any more. The draft stays."), danger: true })) step("withdraw"); }}>{t("Take down")}</button>}
        {!row.liveAt && <button className="btn-s danger" disabled={busy} onClick={async () => { if (await dlg.confirm(t("Delete this draft?"), { danger: true })) step("delete"); }}>{t("Delete")}</button>}</div>}
    </Page>
  );
}
