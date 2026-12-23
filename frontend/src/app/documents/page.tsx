"use client";
// Documents of all cases. How one arranges the folders stays in this browser.
import { useEffect, useState } from "react";
import Documents from "@/components/Documents";
import { Page } from "@/components/ui";
import { DocView, USUAL } from "@/lib/documents";
import { t } from "@/lib/i18n";

const KEY = "cm-documents";
export default function DocumentsPage() {
  const [view, setView] = useState<DocView>();
  useEffect(() => { let v: DocView = USUAL; try { v = { ...USUAL, ...JSON.parse(localStorage.getItem(KEY) ?? "{}") }; } catch { /* as usual */ } setView(v); }, []);
  const arrange = (v: DocView) => { setView(v); try { localStorage.setItem(KEY, JSON.stringify(v)); } catch { /* not kept */ } };
  return <Page title={t("Documents")}>{view && <Documents view={view} onView={arrange} />}</Page>;
}
