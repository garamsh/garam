import { RotateCwIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { Button } from "../../../ui/button";
import { cn } from "../../../lib/class-names";
import { useT } from "../../env/env";
import type { FileViewProps } from "../registry";
import { Source } from "./text";

// A document that may run script, so it is shown from an address of
// another origin and never written into the app's page (ADR-0387
// decision 6).
function Framed({ file, port, large, fail }: FileViewProps) {
  const { t } = useT();
  // An address serves for a minute: each reading again asks for one.
  const [turn, setTurn] = useState(0);
  const [shown, setShown] = useState<{ turn: number; address: string }>();
  const { page } = file;
  useEffect(() => {
    let current = true;
    port.viewAddress!(page).then(
      (address) => current && setShown({ turn, address }),
      () => current && fail(),
    );
    return () => {
      current = false;
    };
  }, [port, page, turn, fail]);
  return (
    <div className="flex flex-col gap-1">
      {shown && (
        <iframe
          key={shown.turn}
          src={shown.address}
          title={file.name}
          sandbox="allow-scripts"
          referrerPolicy="no-referrer"
          className={cn(
            "w-full rounded-md border border-border",
            large ? "h-[70vh]" : "h-80",
          )}
        />
      )}
      <div className="flex items-center justify-between gap-2">
        <p className="text-xs text-muted-foreground">{t("file.noOutside")}</p>
        <Button
          variant="ghost"
          size="sm"
          className="touch:h-11"
          onClick={() => setTurn(turn + 1)}
        >
          <RotateCwIcon />
          {t("file.reload")}
        </Button>
      </div>
    </div>
  );
}

// An app with no address apart from its own shows the source instead.
export function Html(props: FileViewProps) {
  return props.port.viewAddress ? <Framed {...props} /> : <Source {...props} />;
}
