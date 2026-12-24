"use client";
// Work queues by their names: work keeps the key.
import { useLoad } from "@lowcode/core/useLoad";
import { api, Queue } from "./api";
import { t } from "./i18n";

export function useQueueNames(): (key?: string) => string {
  const { data } = useLoad(() => api.get<Queue[]>("/api/queues").catch(() => [] as Queue[]));
  return (key) => { const name = key && data?.find((q) => q.key === key)?.name; return key ? (name ? `${t("Queue")} ${name}` : t("Queue")) : ""; };
}
