"use client";

import { useEffect } from "react";

import { markChatRead } from "@/features/orgs/actions";

/**
 * Marks the conversation on show read once its messages are on screen,
 * and again when a newer one arrives while it stays open. Renders
 * nothing; a conversation with nothing unread asks for nothing.
 */
export function MarkRead({
  org,
  withGrn,
  unread,
  latest,
}: {
  org: string;
  withGrn: string;
  unread: number;
  /** The newest message shown, so a newer one marks again. */
  latest: string;
}) {
  useEffect(() => {
    if (unread > 0) void markChatRead(org, withGrn);
  }, [org, withGrn, unread, latest]);
  return null;
}
