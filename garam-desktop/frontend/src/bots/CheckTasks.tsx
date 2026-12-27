import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import type { HubCore } from "../core/hub";
import { useT } from "../i18n";
import { message } from "../lib/message";

// Has a bot look at its tasks now (ADR 0377): a chat with a fixed
// instruction. It is the owner's own press, so it reaches a bot whatever
// it is signed in with, and not their own words, so what the bot gives
// another for it is held as from any other task.
export function CheckTasks({
  core,
  to,
}: {
  core: Pick<HubCore, "checkTasks">;
  // A bot of this PC by its name, or a cluster's by its grn.
  to: string;
}) {
  const t = useT();
  const [state, setState] = useState<"idle" | "sending" | "sent">("idle");
  const [failure, setFailure] = useState<string>();
  const check = () => {
    setState("sending");
    setFailure(undefined);
    core.checkTasks(to, t("checkTasks.instruction")).then(
      () => setState("sent"),
      (error: unknown) => {
        setState("idle");
        setFailure(message(error, t));
      },
    );
  };
  return (
    <>
      <Button
        size="sm"
        variant="outline"
        disabled={state === "sending"}
        onClick={check}
      >
        {t("checkTasks.button")}
      </Button>
      {state === "sent" && (
        <p role="status" className="w-full text-xs text-muted-foreground">
          {t("checkTasks.sent")}
        </p>
      )}
      {failure && (
        <p role="alert" className="w-full text-xs text-danger">
          {failure}
        </p>
      )}
    </>
  );
}
