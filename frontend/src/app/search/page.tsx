"use client";
// Full-text search across the cases the person may view: the list of cases
// with words first. Whatever was found can be exported and saved as a list.
import { Suspense } from "react";
import CaseList from "@/components/CaseList";
import { t } from "@/lib/i18n";

export default function SearchPage() {
  return <Suspense><CaseList search title={() => t("Search")} /></Suspense>;
}
