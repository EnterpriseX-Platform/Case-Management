"use client";
// One request in the account of a person.
import { SitePage } from "@/components/site/parts";
import RequestView, { myDoor } from "@/components/site/Request";
import { SignInForm } from "@/components/site/SignForms";
import { Err } from "@/components/ui";
import { t } from "@/lib/i18n";
import { useParams } from "@/lib/nav";
import { mySite, useVisitor } from "@/lib/site";
import { useLoad } from "@lowcode/core/useLoad";

export default function MyRequest() {
  const id = decodeURIComponent(useParams<{ case: string }>().case), v = useVisitor(), back = { href: "/me", label: t("My requests") };
  const { data: c, error, setData } = useLoad(async () => (v ? mySite.one(id).catch((x) => { throw new Error(x.status === 404 ? t("This request is not in your account.") : x.message); }) : undefined), [id, v?.id]);
  if (v === undefined) return null;
  if (!v) return <SitePage title={t("Sign in")} intro={t("Sign in to see this request.")} narrow><SignInForm onDone={() => {}} /></SitePage>;
  if (!c) return error ? <SitePage title={t("My requests")} back={back}><Err e={error} /></SitePage> : null;
  return <RequestView c={c} set={setData} door={myDoor(id)} back={back} />;
}
