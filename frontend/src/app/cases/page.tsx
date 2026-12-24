"use client";
import { Suspense } from "react";
import CaseList from "@/components/CaseList";
import Link from "@/components/TLink";
import { canCreate, useMyAccess } from "@/lib/access";
import { api, type ProcessDef } from "@/lib/api";
import { tx, useApp, useMenuLabel } from "@/lib/app";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";

function Cases() {
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const acc = useMyAccess(), { app } = useApp();
  const opens = (procs ?? []).filter((p) => canCreate(acc, p.key));
  const usual = useMenuLabel("cases", undefined, t("All cases"));
  return <CaseList title={(list) => (list && tx(app?.menu.find((m) => m.kind === "list" && m.ref === list)?.label)) || usual}
    create={(label) => opens.length > 0 && <Link className="btn" href={opens.length === 1 ? `/cases/new?type=${encodeURIComponent(opens[0].key)}` : "/cases/new"}>{label || t("New case")}</Link>} />;
}

export default function Page() {
  return <Suspense><Cases /></Suspense>;
}
