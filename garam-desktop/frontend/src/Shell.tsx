import { Button } from "@garam/design/ui/button";
import { cn } from "@garam/design/lib/utils";
import { PanelLeftOpenIcon } from "lucide-react";
import { useEffect } from "react";

import { useT } from "./i18n";

// The app's frame: the sidebar at the left and the screen beside it.
export function Shell({
  sidebar,
  closed,
  setClosed,
  wide,
  children,
}: {
  sidebar: React.ReactNode;
  closed: boolean;
  setClosed: (closed: boolean) => void;
  // A screen with a list of its own beside it takes more room.
  wide?: boolean;
  children: React.ReactNode;
}) {
  const t = useT();
  useEffect(() => {
    const press = (event: KeyboardEvent) => {
      if (!(event.ctrlKey || event.metaKey) || event.key.toLowerCase() !== "b")
        return;
      event.preventDefault();
      setClosed(!closed);
    };
    window.addEventListener("keydown", press);
    return () => window.removeEventListener("keydown", press);
  }, [closed, setClosed]);

  return (
    <div className="flex h-screen">
      {closed ? (
        <div className="p-2">
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("shell.show")}
            title={t("shell.showTitle")}
            onClick={() => setClosed(false)}
          >
            <PanelLeftOpenIcon aria-hidden />
          </Button>
        </div>
      ) : (
        sidebar
      )}
      <main className="min-w-0 flex-1 overflow-y-auto px-4 py-6">
        <div
          className={cn(
            "mx-auto flex flex-col gap-4",
            wide ? "max-w-4xl" : "max-w-2xl",
          )}
        >
          {children}
        </div>
      </main>
    </div>
  );
}
