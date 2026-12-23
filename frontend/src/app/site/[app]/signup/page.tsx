"use client";
import { useState } from "react";
import { Gone, SitePage } from "@/components/site/parts";
import { SignUpForm } from "@/components/site/SignForms";
import { t } from "@/lib/i18n";
import { useSite } from "@/lib/site";

export default function SignUp() {
  const { site } = useSite(), [sent, setSent] = useState("");
  if (!site) return null;
  if (site.accounts === "none" || site.signUp === false) return <Gone title={site.accounts === "none" ? "This site has no accounts" : "No account can be made now"}>{t("You send a request without one and follow it with its code.")}</Gone>;
  // the same words whether the address is new or known: nobody learns who has an account
  if (sent) return <SitePage title={t("Look in your e-mail")} intro={<>{t("We sent a message to")} <b>{sent}</b> {t("Open the link in it to finish. If nothing comes, look among the unwanted mail.")}</>} narrow />;
  return <SitePage title={t("Create an account")} intro={t("It takes a minute, and you need only your e-mail address.")} narrow><SignUpForm onSent={setSent} /></SitePage>;
}
