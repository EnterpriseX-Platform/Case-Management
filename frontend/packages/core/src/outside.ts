"use client";
// A form filled in by somebody without an account: the page around it gives
// what the parts of the form would otherwise ask the server for.
import { createContext, useContext } from "react";
import type { FileLimits, FileMeta, Purpose } from "./types";

export type OutsideForm = {
  purposes: Purpose[]; limits: FileLimits;
  upload: (f: File) => Promise<FileMeta>;
  /** Keeps what was typed so far, in this tab. */
  draft: (data: Record<string, unknown>) => void;
  /** Marks a point to correct as dealt with. */
  tick?: (point: string, done: boolean) => Promise<unknown>;
  send: (data: Record<string, unknown>) => Promise<unknown>;
  /** What is typed is kept beyond this tab, in an account. */
  stays?: boolean;
  /** What the last button says; usual: Submit. */
  submit?: string;
};
export const Outside = createContext<OutsideForm | null>(null);
export const useOutside = () => useContext(Outside);
