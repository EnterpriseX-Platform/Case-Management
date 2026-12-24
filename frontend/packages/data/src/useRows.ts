"use client";
// A page of a list.
import type { Op, Table } from "./types";
import { useRead } from "./useRead.ts";
import { askFor, type View } from "./view.ts";

export const useRows = (table: Table, op: Op, view: View, size: number, how: { as?: string; still?: boolean } = {}) =>
  useRead(table.key, op.op, "rows", askFor(view, Math.min(size, op.size || size), how.as), op.op, how.still || op.state !== "ready");
