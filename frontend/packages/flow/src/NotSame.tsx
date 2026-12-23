"use client";
import Dropdown from "@lowcode/ui/Dropdown";
import { t } from "@lowcode/core/i18n";

/** Who a step is never given to, so nobody decides on what they did themselves. */
export default function NotSame({ value, onChange, disabled }: { value?: string[]; onChange: (x?: string[]) => void; disabled?: boolean }) {
  return <Dropdown multiple disabled={disabled} options={[{ value: "requester", label: t("The requester") }, { value: "previous", label: t("Anyone who did an earlier step") }]}
    value={value ?? []} onChange={(x: string[]) => onChange(x.length ? x : undefined)} placeholder="No limit" />;
}
