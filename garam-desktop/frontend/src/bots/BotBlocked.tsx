import { Button } from "@garam/design/ui/button";
import { cn } from "@garam/design/lib/class-names";
import { useContext } from "react";

import { useT } from "../i18n";
import { AccountsOpener } from "../lib/accountsOpener";
import type { BotState } from "./state";

// Why a bot is not ready, under the word that says it is not, with the
// sign-in it waits for.
export function BotBlocked({
  state,
  harness,
  className,
}: {
  state: BotState;
  harness: string;
  className?: string;
}) {
  const t = useT();
  const open = useContext(AccountsOpener);
  if (state.kind !== "notReady") return null;
  return (
    <div
      className={cn("flex flex-wrap items-center gap-x-3 gap-y-2", className)}
    >
      <p className="min-w-0 text-sm text-muted-foreground wrap-anywhere">
        {state.signIn ? t("botWait.signIn") : state.sentence}
      </p>
      {state.signIn && open && (
        <Button size="sm" variant="outline" onClick={() => open(harness)}>
          {t("botWait.signInButton")}
        </Button>
      )}
    </div>
  );
}
