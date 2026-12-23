"use client";
// An address that leads nowhere: said in the language of the person, with the way on.
import Link from "@/components/TLink";
import Nothing from "@/components/Nothing";
import { t } from "@/lib/i18n";
import { siteNow, tenant } from "@/lib/tenant";
import { useEffect, useState } from "react";

export default function NotFound() {
  // the language is known only in the browser
  const [ready, setReady] = useState(false);
  useEffect(() => setReady(true), []);
  if (!ready) return null;
  const site = !!siteNow(), home = site || !tenant() ? "/" : "/home";
  return <div className="page nf"><Nothing title={t("There is no page at this address")}
    actions={<><Link className="btn" href={home}>{t("Go to the first page")}</Link><button type="button" className="btn-o" onClick={() => history.back()}>{t("Go back")}</button></>}>
    {t("The link may be old, or a letter in the address is wrong.")}</Nothing></div>;
}
