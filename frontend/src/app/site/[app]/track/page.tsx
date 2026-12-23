"use client";
// The way back to a request with the code of its receipt.
import { useEffect, useState } from "react";
import { CodeBox, SitePage } from "@/components/site/parts";
import RequestView, { codeDoor, whyNot } from "@/components/site/Request";
import Link from "@/components/TLink";
import { Err } from "@/components/ui";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import { say } from "@/lib/say";
import { useRouter } from "@/lib/nav";
import { keep, myCode, PublicCase, setMyCode, stepDraft } from "@/lib/public";
import { mySite, useSite, useVisitor } from "@/lib/site";

export default function Track() {
  const { site } = useSite(), v = useVisitor(), r = useRouter();
  const [code, setCode] = useState(""), [c, setC] = useState<PublicCase>(), [e, setE] = useState<string>(), [busy, setBusy] = useState(false);
  const open = (x: string) => { setBusy(true); setE(undefined); api.post<PublicCase>("/api/public/track", { code: x }).then((d) => { setMyCode(x); setCode(x); setC(d); }).catch((y) => { setMyCode(""); setE(whyNot(y)); }).finally(() => setBusy(false)); };
  useEffect(() => { const x = myCode(); if (x) open(x); }, []);
  if (!site) return null;
  const asks = site.accounts !== "none";
  const leave = () => { c?.steps.forEach((s) => keep(stepDraft(s.id), "", null, 0)); setMyCode(""); setC(undefined); };
  const claim = () => mySite.claim(code).then((x) => { setMyCode(""); r.push(x?.id ? `/me/${encodeURIComponent(x.id)}` : "/me"); }).catch((x) => setE(say(x.message)));
  if (c) return <RequestView c={c} set={setC} door={codeDoor(code)} back={{ href: "/track", label: t("Open another request"), onClick: leave }} above={<Err e={e} />}
    actions={asks && (v ? <button type="button" className="btn-o" onClick={claim}>{t("Keep it in my account")}</button> : <Link className="btn-o" href={`/login?next=${encodeURIComponent("/me?add=1")}`}>{t("Keep it in an account")}</Link>)} />;
  return <SitePage title={t("Follow my request")} intro={t("Type the code that stands on your receipt.")} narrow>
    <Err e={e} /><CodeBox onCode={open} busy={busy} />
    <section className="st-help"><h2>{t("Lost the code?")}</h2><p>{asks ? <>{t("If you were signed in when you sent it, you find the request in your account.")} <Link href="/me">{t("Go to my requests")}</Link></> : t("Look in your e-mail for the message about your request, or ask the office. Have your case number ready.")}</p></section></SitePage>;
}
