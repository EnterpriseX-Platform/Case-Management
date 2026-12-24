"use client";
import { askWork } from "@/lib/worklist";
import { fiscal, t } from "@/lib/i18n";
import { useRouter, useSearchParams } from "@/lib/nav";
import { useEffect, useRef, useState } from "react";
import { api, Case, ProcessDef, Version } from "@/lib/api";
import { useLoad } from "@lowcode/core/useLoad";
import { canCreate as mayCreate, useMyAccess } from "@/lib/access";
import { useAbout, useMenuLabel } from "@/lib/app";
import { withTenant } from "@/lib/tenant";
import Dropdown from "@lowcode/ui/Dropdown";
import EarlierCase from "@/components/EarlierCase";
import RoundLine, { useRounds } from "@/components/RoundLine";
import Icon from "@lowcode/ui/Icon";
import Offers from "@/components/Offers";
import Nothing from "@/components/Nothing";
import { Err, Field, Page } from "@/components/ui";
import { nameIn } from "../../named";
import { Earlier } from "@/lib/continue";
import { answersOf, isAmount, needsMore, OfferCard, PickAsk, unanswered } from "@/lib/pick";
import { roundFor, roundText } from "@/lib/rounds";
import { date } from "@lowcode/core/format";
import { said } from "@lowcode/core/said";
import { tx } from "@lowcode/core/text";

/** Another entry of the menu changes only ?type=: the form begins again. It goes by the name, so that
 *  it stays when the address turns from the name to the id. */
export default function NewCase() {
  const search = useSearchParams(), type = search.get("type") ?? "", from = search.get("from") ?? undefined;
  const { data: procs, error } = useLoad(() => api.get<ProcessDef[] | null>("/api/processes").then((x) => x ?? []));
  if (!procs) return error ? <Page title={t("New case")}><Err e={error} /></Page> : null;
  const asked = nameIn(type, procs, (p) => p.id) ?? "";
  return <NewForm key={asked} asked={asked} begin={from} procs={procs} />;
}

/** asked: the case type chosen on the menu or a home tile; begin: the closed case it was asked from. */
function NewForm({ asked, begin, procs }: { asked: string; begin?: string; procs: ProcessDef[] }) {
  const r = useRouter();
  const acc = useMyAccess();
  const canCreate = (k: string) => mayCreate(acc, k);
  const [key, setKey] = useState(asked);
  // one kind only: there is nothing to choose
  const can = acc ? procs.filter((p) => mayCreate(acc, p.key)) : undefined, alone = can?.length === 1 ? can[0].key : undefined;
  useEffect(() => { if (alone && !key) setKey(alone); }, [alone, key]);
  useAbout(key);
  const { data: vers } = useLoad(() => (key ? api.get<Version[]>(`/api/processes/${key}/versions`) : Promise.resolve([])), [key]);
  // fiscal years only matter for case types that publish one version per year
  const years = Array.from(new Set((vers ?? []).filter((v) => v.status === "published" && v.fiscalYear).map((v) => v.fiscalYear!))).sort();
  const byYear = years.length > 0;
  const [fy, setFy] = useState("");
  const [title, setTitle] = useState("");
  const [from, setFrom] = useState<Earlier>();
  const [e, setE] = useState<string>();
  // one fiscal year to choose from: take it
  useEffect(() => { if (years.length === 1 && !fy) setFy(String(years[0])); }, [years.join(","), fy]); // eslint-disable-line react-hooks/exhaustive-deps
  // an old link to a case type that now belongs to an app
  const apps = acc?.caseTypes[key]?.apps;
  useEffect(() => { if (apps?.length === 1) location.replace(withTenant(`/a/${apps[0]}/cases/new?type=${encodeURIComponent(key)}${begin && key === asked ? `&from=${encodeURIComponent(begin)}` : ""}`)); }, [apps, key, begin, asked]);
  const fixed = key === alone || !!asked && asked === key && canCreate(key); // chosen on the menu or a tile: not asked again
  const typeName = procs.find((p) => p.key === key)?.name ?? "";
  const heading = useMenuLabel("new", key || "-", fixed && typeName ? typeName : t("New case"));
  // rounds: a case is opened in one that is open, and gets its fiscal year
  const state = useRounds()?.[key];
  const [pick, setPick] = useState("");
  const round = state?.open.find((x) => x.id === pick) ?? state?.open[0];
  const closed = !!state && !round;
  // inside an app the version may depend on what is asked for: that is asked first
  // nothing can be started before the answer is here, or when it cannot be read: which kinds there are is not known then
  const { data: told, error: lost, reload: askAgain } = useLoad(() => (key ? api.get<PickAsk>(`/api/pick-asks?type=${encodeURIComponent(key)}`).then((x) => ({ ...x, of: key })) : Promise.resolve(undefined)), [key]);
  const ask: PickAsk | undefined = told?.of === key ? told : undefined;
  const [kind, setKind] = useState("");
  const [amount, setAmount] = useState("");
  const [offer, setOffer] = useState<OfferCard>(); // the kind of request, when the case type offers several
  useEffect(() => { setKind(""); setAmount(""); setOffer(undefined); }, [key]);
  const asks: PickAsk | undefined = ask && offer ? { ...ask, kind: ask.kind && offer.vars?.[ask.kind.key] ? undefined : ask.kind, amount: ask.amount && offer.vars?.[ask.amount.key] !== undefined ? undefined : ask.amount } : ask;
  const vars = { ...answersOf(asks, kind, amount), ...offer?.vars }, open = unanswered(asks, kind, amount);
  // a kind of request may belong to a round of its own: the year is that of this round
  const now = roundFor(state, offer, round), yearOf = (o?: OfferCard) => roundFor(state, o, round)?.fiscalYear;
  const askYear = byYear && !now?.fiscalYear, pickYear = !askYear && !now?.fiscalYear && !!ask?.years?.length;
  const year = now?.fiscalYear ?? (Number(fy) || 0);
  const [starting, setStarting] = useState("");
  const [busy, setBusy] = useState(false), sending = useRef(false); // a second press in the same moment opens no second case
  const once = useRef({ body: "", key: "" }); // pressed again after an answer that got lost, it is the same request
  const start = (o = offer) => {
    if (sending.current) return;
    sending.current = true; setBusy(true); setE(undefined);
    const request = { processKey: key, fiscalYear: yearOf(o) ?? (Number(fy) || 0), vars: o?.vars ? { ...vars, ...o.vars } : vars, title: title.trim(), round: o?.round ?? round?.id, continues: from?.id, offer: o?.key };
    const body = JSON.stringify(request);
    if (once.current.body !== body) once.current = { body, key: Array.from(crypto.getRandomValues(new Uint32Array(4)), (n) => n.toString(36)).join("") };
    api.post<Case>("/api/cases", request, { "Idempotency-Key": once.current.key })
      // the first step is the person's own most of the time: open it at once
      .then(async (c) => {
        const mine = (await askWork({ case: c.id, size: 1 }).catch(() => undefined))?.rows[0]?.work;
        r.push(mine ? `/work/${mine.id}` : `/cases/${c.id}`);
      }).catch((x) => { sending.current = false; setBusy(false); setE(said(x)); });
  };
  const def = procs.find((p) => p.key === key);
  if (!key) return <Choose types={alone ? undefined : can} choose={(k) => { setKey(k); setFy(""); }} />;
  const top = { title: heading === t("New case") && typeName ? typeName : heading, actions: !fixed && <button type="button" className="btn-s" onClick={() => { setKey(""); setFy(""); setFrom(undefined); }}>{t("Choose another kind")}</button> };
  const offers = !closed && canCreate(key) ? ask?.offers : undefined;
  if (offers?.length && !offer) return (
    <Page {...top}>
      {def?.description && <p className="nq-d">{def.description}</p>}
      {state && <div className="rd-box" role="status">{state.open.length > 1 ? state.open.map((x) => <div key={x.id}><b>{x.name}</b> <RoundLine s={state} at={x.id} /></div>) : <>{round && <b>{round.name}</b>}<RoundLine s={state} at={round?.id} full /></>}</div>}
      <Err e={e} />
      <Offers list={offers} busy={busy ? starting : undefined} heading={t("Start a new request")} choose={(o) => { if (needsMore(ask!, o, byYear && !yearOf(o) && !fy) || (!o.round && (state?.open.length ?? 0) > 1)) setOffer(o); else { setStarting(o.key); start(o); } }} />
    </Page>
  );
  if (!ask) return <Page {...top}>{lost && <div className="err tf-lost" role="alert"><span>{t("What can be opened here could not be read")}</span><button type="button" className="btn-o" onClick={askAgain}>{t("Try again")}</button></div>}</Page>;
  if (ask.offered && !ask.offers?.length && !closed && canCreate(key)) return (
    <Page {...top}><Nothing title={t("There is no kind of request you can open here")}>{t("Which requests one may start goes by one's role. Ask whoever looks after the system if something is missing.")}</Nothing></Page>
  );
  return (
    <Page {...top}>
      {def?.description && <p className="nq-d">{def.description}</p>}
      <div className="card narrow nq">
        {offer && <div className="of-c"><span><b>{tx(offer.label)}</b>{tx(offer.tag) && <span className="of-t">{tx(offer.tag)}</span>}</span><button type="button" className="link" onClick={() => setOffer(undefined)}>{t("Choose another kind")}</button></div>}
        {state && state.open.length > 1 && !offer?.round && <Field label={t("Round")}>
          <Dropdown value={round?.id} onChange={(v) => v && setPick(v)} options={state.open.map((x) => ({ value: x.id, label: x.name, hint: roundText({ open: [x] }).text }))} /></Field>}
        {state && (now || closed) && <div className="rd-box" role="status">{now && (state.open.length === 1 || offer?.round) && <b>{now.name}</b>}<RoundLine s={state} at={now?.id} full /></div>}
        {askYear && (
          <Field label={t("Fiscal year")}>
            <Dropdown value={fy} onChange={setFy} options={years.map((y) => ({ value: String(y), label: String(y) }))} />
          </Field>
        )}
        {pickYear && !closed && <Field label={t("Fiscal year")}><Dropdown value={fy} onChange={setFy} placeholder={t("This year")} options={ask!.years!.map((y) => ({ value: String(y), label: fiscal(y) }))} /></Field>}
        {asks?.kind && !closed && <Field label={asks.kind.label}><Dropdown value={kind} onChange={setKind} options={asks.kind.options ?? []} /></Field>}
        {asks?.amount && !closed && <Field label={asks.amount.label}><input inputMode="decimal" value={amount} aria-invalid={!!amount && !isAmount(amount)} onChange={(x) => setAmount(x.target.value)} />{amount && !isAmount(amount) && <span className="ferr">{t("Write a number")}</span>}</Field>}
        {!closed && ask && !ask.titled && <Field label={`${t("Title")} (${t("optional")})`}><input value={title} placeholder={from?.title || typeName ? `${typeName} ${date(new Date().toISOString())}` : ""} onChange={(e) => setTitle(e.target.value)} /></Field>}
        {key && !closed && !open && canCreate(key) && <EarlierCase type={key} year={year} from={key === asked ? begin : undefined} vars={vars} value={from} onChange={setFrom} />}
        <Err e={e} />
        {closed ? null : <div className="bar"><button className="btn" disabled={busy || !key || open || (askYear && !fy)} onClick={() => start()}>{t(busy ? "Opening…" : "Start and fill in")}</button><span className="muted small">{t("The form opens next. You can stop and go on later.")}</span></div>}
      </div>
    </Page>
  );
}

/** The group by its name; a bare inner word (budget) is none. */
const groupOf = (p: ProcessDef) => (/^[a-z0-9_.-]*$/.test(p.category ?? "") ? "" : p.category!);

/** Which kind of request: by name and what it is for, with a search when there are many. */
function Choose({ types, choose }: { types?: ProcessDef[]; choose: (key: string) => void }) {
  const rounds = useRounds(), [q, setQ] = useState("");
  if (!types) return null;
  const fits = types.filter((p) => `${p.name} ${p.description ?? ""} ${p.category ?? ""}`.toLowerCase().includes(q.trim().toLowerCase()));
  const groups = Array.from(new Set(fits.map(groupOf))).sort((a, b) => Number(!a) - Number(!b) || a.localeCompare(b));
  return (
    <Page title={t("What would you like to start?")}>
      {types.length > 8 && <div className="filters"><input type="search" value={q} aria-label={t("Search")} placeholder={t("Search by name or purpose")} onChange={(x) => setQ(x.target.value)} style={{ maxWidth: 360 }} /></div>}
      {!types.length ? <Nothing title={t("There is nothing you can start here")}>{t("Which requests one may start goes by one's role. Ask whoever looks after the system if something is missing.")}</Nothing>
        : !fits.length ? <Nothing title={t("No request fits these words")} actions={<button type="button" className="btn-o" onClick={() => setQ("")}>{t("Show all")}</button>} />
        : groups.map((g) => <section key={g} className="nq-g">{groups.length > 1 && <h2>{g || t("Others")}</h2>}<ul className="nq-l">{fits.filter((p) => groupOf(p) === g).map((p) => { const st = rounds?.[p.key], shut = !!st && !st.open.length; return (
          <li key={p.key}><button type="button" className={shut ? "rd-off" : ""} onClick={() => choose(p.key)}><Icon name="form" size={24} /><span><b>{p.name}</b>{p.description && <span>{p.description}</span>}{st && <RoundLine s={st} />}</span></button></li>); })}</ul></section>)}
    </Page>
  );
}
