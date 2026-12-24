"use client";
import { useSyncExternalStore } from "react";
import { idsVersion, onIds } from "./href";

/** Renders again when the table of ids changes, so that links already drawn follow. */
export const useIds = (): number => useSyncExternalStore(onIds, idsVersion, () => 0);
