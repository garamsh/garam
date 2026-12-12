import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { useT } from "./i18n";
import { message } from "./message";
import type { Core } from "./place";
import { usePolled } from "./usePolled";

// The organizations a bot is registered with, as its owner sees them on
// the bot's screen. Its owner ends a registration at any time: the
// organization stops listing the bot, and the bot and its memory stay
// here.
export function BotOrganizations({ core, bot }: { core: Core; bot: string }) {
  const t = useT();
  const { data, refresh } = usePolled(core.organizations);
  const [failure, setFailure] = useState<string>();
  const [ending, setEnding] = useState<string>();
  const registered = (data?.joined ?? []).filter(
    (org) => org.registered?.includes(bot) || org.representative === bot,
  );

  const end = async (id: string) => {
    setEnding(id);
    try {
      await core.endRegistration(id, bot);
      refresh();
      setFailure(undefined);
    } catch (error) {
      setFailure(message(error));
    } finally {
      setEnding(undefined);
    }
  };

  return (
    <section
      aria-label={t("botOrganizations.title")}
      className="flex flex-col gap-3"
    >
      {registered.length === 0 && (
        <p className="text-sm text-muted-foreground">
          {t("botOrganizations.none")}
        </p>
      )}
      {registered.map((org) => (
        <div
          key={org.id}
          className="flex flex-wrap items-center justify-between gap-2 text-sm"
        >
          <span>
            {t(
              org.representative === bot
                ? "botOrganizations.representative"
                : "botOrganizations.registered",
              {
                name: org.name,
                owner: data?.owner || t("botOrganizations.you"),
              },
            )}
          </span>
          {org.representative !== bot && (
            <Button
              variant="outline"
              size="sm"
              disabled={ending === org.id}
              onClick={() => void end(org.id)}
            >
              {t("botOrganizations.end", { name: org.name })}
            </Button>
          )}
        </div>
      ))}
      {registered.some((org) => org.representative === bot) && (
        <p className="text-xs text-muted-foreground">
          {t("botOrganizations.changeMain")}
        </p>
      )}
      <p className="text-xs text-muted-foreground">
        {t("botOrganizations.keeps")}
      </p>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </section>
  );
}
