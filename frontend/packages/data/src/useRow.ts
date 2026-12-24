"use client";
// One record, by the sealed name in the address.
import type { Op, Table } from "./types";
import { useRead } from "./useRead.ts";

export const useRow = (table: Table, op: Op | undefined, ref: string | undefined, how: { as?: string; still?: boolean } = {}) =>
  useRead(table.key, op?.op ?? "", "row", op && ref ? { ref, ...(how.as ? { as: how.as } : {}) } : undefined, `${op?.op}|${ref ?? ""}`, how.still || op?.state !== "ready");
