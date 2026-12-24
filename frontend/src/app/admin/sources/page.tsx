"use client";
// Systems outside that apps may read and write.
import { Page } from "@/components/ui";
import { t } from "@/lib/i18n";

export default function Sources() {
  return <Page title={t("Outside systems")}>{null}</Page>;
}
