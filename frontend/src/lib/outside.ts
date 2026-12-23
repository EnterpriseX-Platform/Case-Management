"use client";
// A form filled in by somebody without an account: the page around it gives
// what the parts of the form would otherwise ask the server for.
import { createContext, useContext } from "react";
import type { FileLimits, FileMeta } from "./api";
import type { Purpose } from "./privacy";

export type OutsideForm = {
  purposes: Purpose[]; limits: FileLimits;
  upload: (f: File) => Promise<FileMeta>;
  /** Keeps what was typed so far, on this device. */
  draft: (data: Record<string, unknown>) => void;
  send: (data: Record<string, unknown>) => Promise<unknown>;
};
export const Outside = createContext<OutsideForm | null>(null);
export const useOutside = () => useContext(Outside);
