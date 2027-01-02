import { Button } from "@garam/design/ui/button";
import { ChevronDownIcon, ChevronRightIcon } from "lucide-react";
import { type ReactNode, useEffect, useMemo, useState } from "react";

import { AccountSetting } from "./AccountSetting";
import { BotConnectors } from "./BotConnectors";
import { BotEmail, useBotEmail } from "./BotEmail";
import { BotInstructions } from "./BotInstructions";
import { BotIsolationSetting } from "./BotIsolationSetting";
import { BotIsolationStatus } from "./BotIsolationStatus";
import { BotLookSetting } from "./BotLookSetting";
import { BotMemory } from "./BotMemory";
import { BotMemoryPages } from "./BotMemoryPages";
import { BotSwitch } from "./BotSwitch";
import { BotScreenSetting } from "./BotScreenSetting";
import { BotSecrets } from "./BotSecrets";
import { BotPermissions } from "./BotPermissions";
import { EngineSetting } from "./EngineSetting";
import { GivenWorkSetting } from "./GivenWorkSetting";
import { KeySetting } from "./KeySetting";
import { LeftWork, type LeftWorkPort } from "./LeftWork";
import { SuggestionSetting, suggests } from "./SuggestionSetting";
import { useT } from "../i18n";
import type { Bot, Core } from "../core/place";
import { WorkspaceKindSetting } from "./WorkspaceKindSetting";

// A bot's settings, one line each that unfolds: its instructions,
// memory, engine, workspace, connectors and who may reach it, and
// restarting or deleting it.
export function BotSettings({
  core,
  bot,
  called,
  now,
  changed,
  restart,
  remove,
  pause,
  showConnectors,
  workersOn,
  leftWork,
}: {
  core: Core;
  bot: Bot;
  // The name the bot is shown by.
  called: string;
  now: number;
  // The Bot was changed: the list is read again.
  changed: () => void;
  restart: () => void;
  remove: () => void;
  // Pause or Resume, where the screen has no other place for it.
  pause?: ReactNode;
  // Opens the connectors' section, and is called once it is open.
  showConnectors?: () => void;
  // Workers are turned on in this app (ADR-0505); nothing of them shows
  // until it says so.
  workersOn?: boolean;
  // What workers of deleted chats had not saved.
  leftWork?: LeftWorkPort;
}) {
  const t = useT();
  const { name } = bot;
  const email = useBotEmail(core, name);
  const personal = useMemo(() => core.coworkSpace(""), [core]);
  return (
    <div className="flex flex-col">
      {/* Kept mounted once opened, so an edit not yet saved survives. */}
      <Section title={t("instructions.title")} keep>
        <BotLookSetting core={core} id={name} saved={changed} />
        <BotInstructions core={core} bot={bot} changed={changed} />
      </Section>
      <Section title={t("settings.memory")}>
        <div className="flex flex-col gap-4">
          <BotMemory core={core} bot={name} />
          <BotMemoryPages cowork={personal} bot={name} />
        </div>
      </Section>
      <Section title={t("engine.label")}>
        <EngineSetting
          key={`engine-${name}`}
          core={core}
          bot={bot}
          now={now}
          changed={changed}
        />
        <KeySetting
          key={`key-${name}-${bot.harness ?? ""}`}
          core={core}
          bot={bot}
        />
        <AccountSetting key={`account-${name}`} core={core} bot={bot} />
        {suggests(bot.harness) && (
          <SuggestionSetting key={`suggest-${name}`} core={core} bot={name} />
        )}
      </Section>
      <Section title={t("settings.workspace")}>
        <WorkspaceKindSetting
          key={`kind-${name}`}
          core={core}
          bot={bot}
          now={now}
          changed={changed}
        />
        <BotIsolationSetting
          key={`unisolate-${name}`}
          core={core}
          bot={name}
          called={called}
        />
        <BotIsolationStatus key={`isolation-${name}`} core={core} bot={name} />
      </Section>
      <Section title={t("settings.connectors")} show={showConnectors}>
        <BotConnectors core={core} bot={name} workersOn={workersOn} />
      </Section>
      {email && (
        <Section title={t("settings.email")} keep>
          <BotEmail key={`email-${name}`} core={core} {...email} />
        </Section>
      )}
      {workersOn && (
        <Section title={t("botSecrets.title")}>
          <BotSecrets core={core} bot={name} called={called} />
        </Section>
      )}
      {workersOn && leftWork && leftWork.items.length > 0 && (
        <Section title={t("leftWork.title")}>
          <LeftWork {...leftWork} />
        </Section>
      )}
      <Section title={t("settings.access")}>
        <BotPermissions
          core={core}
          bot={bot}
          called={called}
          changed={changed}
        />
        <GivenWorkSetting
          key={`given-${name}`}
          core={core}
          bot={name}
          called={called}
        />
      </Section>
      <Section title={t("screen.settings")}>
        <BotScreenSetting core={core} bot={name} changed={changed} />
      </Section>
      <Section title={t("settings.stop")}>
        <BotSwitch key={`switch-${name}`} core={core} bot={name} />
        <div className="flex flex-wrap gap-2">
          {pause}
          <Button variant="outline" size="sm" onClick={restart}>
            {t("settings.restart")}
          </Button>
          <Button variant="outline" size="sm" onClick={remove}>
            {t("settings.delete")}
          </Button>
        </div>
      </Section>
    </div>
  );
}

function Section({
  title,
  keep,
  show,
  children,
}: {
  title: string;
  // Stays mounted, hidden, once it has been opened.
  keep?: boolean;
  // Set where something else asks for this section: it opens.
  show?: () => void;
  children: ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const [opened, setOpened] = useState(false);
  useEffect(() => {
    if (!show) return;
    setOpen(true);
    setOpened(true);
    show();
  }, [show]);
  return (
    <section className="border-b">
      <h3>
        <button
          type="button"
          aria-expanded={open}
          onClick={() => {
            setOpen(!open);
            setOpened(true);
          }}
          className="flex w-full items-center justify-between px-4 py-3 text-left text-sm font-semibold hover:bg-muted/50"
        >
          {title}
          {open ? (
            <ChevronDownIcon
              aria-hidden
              className="size-4 text-muted-foreground"
            />
          ) : (
            <ChevronRightIcon
              aria-hidden
              className="size-4 text-muted-foreground"
            />
          )}
        </button>
      </h3>
      {(open || (keep && opened)) && (
        <div hidden={!open} className="flex flex-col gap-3 px-4 pb-4">
          {children}
        </div>
      )}
    </section>
  );
}
