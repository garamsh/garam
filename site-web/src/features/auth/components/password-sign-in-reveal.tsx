"use client";

import { useState } from "react";

import type { HandoffApp } from "@garam/platform-sdk-ts/handoff";

import { PasswordSignInForm } from "./password-sign-in-form";

/**
 * The password way in under the provider buttons (#2460 §9). An
 * account that holds only a password has no provider to press, so the
 * page keeps the form one link away rather than leaving it out: the
 * link reveals the same form on the same page.
 */
export function PasswordSignInReveal({
  app = "console",
  returnPath = null,
}: {
  app?: HandoffApp;
  returnPath?: string | null;
}) {
  const [open, setOpen] = useState(false);
  if (open) return <PasswordSignInForm app={app} returnPath={returnPath} />;
  return (
    <button
      type="button"
      onClick={() => setOpen(true)}
      className="self-center text-muted-foreground underline underline-offset-4 transition-colors hover:text-foreground"
    >
      Sign in with password
    </button>
  );
}
