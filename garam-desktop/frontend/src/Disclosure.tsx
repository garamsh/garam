import { Button } from "@garam/design/ui/button";
import { useState } from "react";

// A button that shows and hides words drawn as they are.
export function Disclosure({
  label,
  children,
}: {
  label: string;
  children: string;
}) {
  const [shown, setShown] = useState(false);
  return (
    <>
      <Button
        type="button"
        variant="ghost"
        className="self-start justify-self-start"
        aria-expanded={shown}
        onClick={() => setShown(!shown)}
      >
        {label}
      </Button>
      {shown && (
        <p className="w-full font-mono text-xs break-all whitespace-pre-wrap text-muted-foreground">
          {children}
        </p>
      )}
    </>
  );
}
