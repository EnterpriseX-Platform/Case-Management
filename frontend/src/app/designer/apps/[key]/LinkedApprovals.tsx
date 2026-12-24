"use client";
// Actions on systems outside that need a second person, each ticked by hand.
import type { RefObject } from "react";
import type { UserProfile } from "@/lib/api";

/** Sends the ticked approvals; it throws when one is refused. */
export type Sends = () => Promise<void>;

/** first: filled in here while a release waits; without it the ticked ones are sent with a button of their own. */
export function LinkedApprovals(_: { app: string; release: number; users: UserProfile[]; first?: RefObject<Sends | null> }) { return null; }
