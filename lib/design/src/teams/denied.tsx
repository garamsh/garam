import { useId } from "react";

import { Button } from "../ui/button";
import { useT } from "./env";

// A button for a change the account may not make: left where it is,
// inactive and saying why, and still reachable by the keyboard
// (garam-server ADR-0113).
export function ActionButton({
  allowed,
  onClick,
  children,
  ...button
}: Omit<React.ComponentProps<typeof Button>, "onClick"> & {
  allowed: boolean;
  onClick: () => void;
}) {
  const t = useT();
  const why = useId();
  if (allowed)
    return (
      <Button {...button} onClick={onClick}>
        {children}
      </Button>
    );
  return (
    <span className="flex flex-col items-center gap-1">
      <Button
        {...button}
        type="button"
        aria-disabled
        aria-describedby={why}
        className="cursor-not-allowed opacity-50"
      >
        {children}
      </Button>
      <span id={why} className="text-xs text-muted-foreground">
        {t("team.denied")}
      </span>
    </span>
  );
}
