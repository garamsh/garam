import { Button } from "@garam/design/ui/button";
import { Skeleton } from "@garam/design/ui/skeleton";

import { NotAdmitted, ServiceDown, Unsupported } from "../computer/PlaceState";
import type { Core } from "../core/place";
import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Undoable } from "../components/Toast";
import { BotList } from "./BotList";
import type { BotSkillsSource } from "../skills/botSkills";
import type { BotsState } from "./useBotList";

// The bots screen: the list, or what stands there while the daemon
// answers none.
export function BotsContent({
  state: { read, blocked, failure, busy },
  retry,
  core,
  open,
  setOpen,
  paused,
  admitAsked,
  newBot,
  chat,
  skills,
  showConnectors,
}: {
  // Set where the open bot's connector settings were asked for.
  showConnectors?: () => void;
  skills?: BotSkillsSource;
  state: BotsState;
  retry: () => void;
  core: Core;
  open?: string;
  setOpen: (name?: string) => void;
  paused: (done: Undoable) => void;
  admitAsked: { current: boolean };
  newBot: () => void;
  chat: (bot: string, work?: string) => void;
}) {
  const t = useT();
  if (blocked) {
    const again = { retry, busy, detail: message(blocked.detail, t) };
    if (blocked.state === "down") return <ServiceDown {...again} core={core} />;
    if (blocked.state === "notAdmitted")
      return (
        <NotAdmitted
          {...again}
          core={core}
          user={blocked.user}
          asked={admitAsked}
        />
      );
    return <Unsupported {...again} daemonOlder={blocked.daemonOlder} />;
  }
  if (!read) {
    if (!failure) return <Loading />;
    return (
      <div className="flex flex-col items-start gap-3 pt-8">
        <h1 className="screen-title">{t("shell.checkFailedTitle")}</h1>
        <p role="alert" className="text-sm text-muted-foreground">
          {failure}
        </p>
        <Button onClick={retry} disabled={busy}>
          {busy ? t("shell.checking") : t("shell.tryAgain")}
        </Button>
      </div>
    );
  }
  return (
    <>
      {failure && (
        <p role="alert" className="px-6 pt-3 text-xs text-danger">
          {t("shell.checkFailedNow", { reason: failure })}
        </p>
      )}
      <BotList
        core={core}
        bots={read.bots}
        selected={open}
        open={setOpen}
        newBot={newBot}
        changed={retry}
        paused={paused}
        chat={chat}
        skills={skills}
        showConnectors={showConnectors}
      />
    </>
  );
}

export function Loading() {
  const t = useT();
  return (
    <div role="status" aria-busy className="flex flex-col gap-4 pt-2">
      <span className="sr-only">{t("shell.checkingBots")}</span>
      <div className="flex items-center gap-4">
        <Skeleton className="size-11 rounded-full" />
        <Skeleton className="h-8 w-64" />
      </div>
      <Skeleton className="h-16 rounded-xl" />
      <Skeleton className="h-16 rounded-xl" />
    </div>
  );
}
