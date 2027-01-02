import { Button } from "@garam/design/ui/button";
import { Skeleton } from "@garam/design/ui/skeleton";
import { type ReactNode, useContext } from "react";

import { NotAdmitted, ServiceDown, Unsupported } from "../computer/PlaceState";
import type { Core } from "../core/place";
import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Undoable } from "../components/Toast";
import { BotList } from "./BotList";
import type { BotSkillsSource } from "../skills/botSkills";
import type { BotsState } from "./useBotList";
import { usePlatform } from "../lib/platform";
import { FarsContext } from "../far/useFars";
import type { LinuxPort } from "../core/linux";
import { useStatus } from "../linux/useLinux";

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
  org,
  teams,
  tasks,
}: {
  // The tasks of a bot, for its page in the new frame.
  tasks?: (bot: { name: string; called: string }) => ReactNode;
  // Leads to the Teams screen of the new frame.
  teams?: () => void;
  // The organization a seat may be asked of, absent for none.
  org?: { id: string; name: string };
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
  const { botsApart } = usePlatform();
  const far = useContext(FarsContext);
  if (blocked) {
    const again = { retry, busy, detail: message(blocked.detail, t) };
    const screen =
      blocked.state === "down" ? (
        <ServiceDown {...again} core={core} />
      ) : blocked.state === "notAdmitted" ? (
        <NotAdmitted
          {...again}
          core={core}
          user={blocked.user}
          asked={admitAsked}
        />
      ) : (
        <Unsupported {...again} daemonOlder={blocked.daemonOlder} />
      );
    // As far from the window's edge as the list of bots stands, but for
    // the preparing screen, which has its own.
    const prepares = botsApart && core.linux && blocked.state === "down";
    if (!prepares) return <div className="px-4 md:px-10">{screen}</div>;
    // While the space is off for want of room, the bots of other PCs
    // are listed all the same.
    if (!far.bots.length) return screen;
    return (
      <WhileFull port={core.linux!} otherwise={screen}>
        <BotList
          core={core}
          bots={[]}
          open={setOpen}
          changed={retry}
          paused={paused}
          chat={chat}
          showConnectors={showConnectors}
        />
      </WhileFull>
    );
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
        chatBots={read.chatBots}
        selected={open}
        open={setOpen}
        newBot={newBot}
        changed={retry}
        paused={paused}
        chat={chat}
        skills={skills}
        showConnectors={showConnectors}
        org={org}
        teams={teams}
        tasks={tasks}
      />
    </>
  );
}

// Shows children while the separate space is off for want of room, and
// otherwise the rest of the time.
function WhileFull({
  port,
  otherwise,
  children,
}: {
  port: LinuxPort;
  otherwise: ReactNode;
  children: ReactNode;
}) {
  const { status } = useStatus(port);
  return status?.state === "full" ? children : otherwise;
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
