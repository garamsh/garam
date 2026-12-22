import { StatusMark } from "@garam/design/components/status-mark";
import { Button } from "@garam/design/ui/button";
import {
  Command,
  CommandEmpty,
  CommandInput,
  CommandItem,
  CommandList,
} from "@garam/design/ui/command";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@garam/design/ui/popover";
import { ChevronDownIcon, UndoIcon } from "lucide-react";
import { type ComponentProps, type ReactNode, useState } from "react";

import { HubAvatar } from "./HubAvatar";
import { useT } from "./i18n";

// One of the person's own bots, as a task can be given to it.
export type AssignBot = {
  id: string;
  name: string;
  // The id its face is drawn from, where it is not `id`.
  face?: string;
  // What it is for, under its name.
  line: string;
  status: "online" | "working" | "offline";
  // Why it cannot be picked: it is switched off, or the engine it runs
  // on takes no task yet. A bot whose PC is off can be picked.
  unavailable?: { why: "off" } | { why: "engine"; engine: string };
};

// The button that gives a task to one of the person's own bots
// (ADR-0398), and its menu. Once the task is given, the button is that
// bot's face and name, and the menu also takes the task back. The bots
// stand in the order given, those that cannot be picked last. Picking
// one asks nothing more.
export function AssignMenu({
  bots,
  given,
  blocked,
  pick,
  release,
  newBot,
  opened,
}: {
  bots: readonly AssignBot[];
  // The id of the bot that has the task.
  given?: string;
  // The organization does not let its tasks be given to a bot.
  blocked?: boolean;
  pick: (id: string) => void;
  release: () => void;
  newBot: () => void;
  // Called as the menu opens, to read the bots again.
  opened?: () => void;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const holder = bots.find((bot) => bot.id === given);
  // Closed first: what is done may move the focus.
  const then = (done: () => void) => () => {
    setOpen(false);
    done();
  };

  if (blocked)
    return (
      <span className="flex min-w-0 flex-col items-end gap-1">
        <Button variant="outline" size="sm" disabled>
          {t("assign.action")}
        </Button>
        <span className="text-xs text-muted-foreground">
          {t("assign.blocked")}
        </span>
      </span>
    );

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (next) opened?.();
      }}
    >
      <PopoverTrigger asChild>
        <Button
          variant="outline"
          size="sm"
          aria-label={holder && t("assign.given", { name: holder.name })}
        >
          {holder ? (
            <>
              <Face bot={holder} size={24} />
              <span className="max-w-35 truncate">{holder.name}</span>
            </>
          ) : (
            t("assign.action")
          )}
          <ChevronDownIcon aria-hidden />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-84">
        {bots.length === 0 ? (
          <div className="flex flex-col items-center gap-3 px-6 py-5 text-center text-sm text-muted-foreground">
            {t("assign.noBot")}
            <Button variant="outline" size="sm" onClick={then(newBot)}>
              {t("assign.newBot")}
            </Button>
          </div>
        ) : (
          <>
            <Command label={t("assign.list")} className="p-0">
              <CommandInput placeholder={t("assign.find")} />
              <CommandList label={t("assign.list")}>
                <CommandEmpty>{t("assign.noMatch")}</CommandEmpty>
                {[
                  ...bots.filter((bot) => !bot.unavailable),
                  ...bots.filter((bot) => bot.unavailable),
                ].map((bot) => (
                  <Row
                    key={bot.id}
                    value={bot.id}
                    keywords={[bot.name, bot.line]}
                    disabled={!!bot.unavailable}
                    checked={bot.id === given}
                    // The bot that has the task is only shown as such.
                    onSelect={then(() => bot.id !== given && pick(bot.id))}
                  >
                    <Face bot={bot} size={32} />
                    <span className="flex min-w-0 flex-1 flex-col">
                      <span className="truncate font-semibold">{bot.name}</span>
                      <span className="truncate text-xs text-muted-foreground">
                        {bot.unavailable
                          ? bot.unavailable.why === "off"
                            ? t("assign.off")
                            : t("assign.engine", {
                                engine: bot.unavailable.engine,
                              })
                          : bot.line}
                      </span>
                    </span>
                  </Row>
                ))}
              </CommandList>
            </Command>
            {holder && (
              <Button
                variant="ghost"
                className="w-full justify-start border-t"
                onClick={then(release)}
              >
                <UndoIcon aria-hidden />
                {t("assign.release")}
              </Button>
            )}
          </>
        )}
        {bots.length > 0 && (
          <p className="border-t px-3 py-2 text-xs text-muted-foreground">
            {t("assign.scope")}
          </p>
        )}
      </PopoverContent>
    </Popover>
  );
}

function Row({
  checked,
  children,
  ...item
}: ComponentProps<typeof CommandItem> & {
  checked: boolean;
  children: ReactNode;
}) {
  return (
    <CommandItem {...item} data-checked={checked} className="h-13 gap-3">
      {children}
    </CommandItem>
  );
}

// A bot's face with its status on it.
export function Face({ bot, size }: { bot: AssignBot; size: number }) {
  const t = useT();
  return (
    <span className="relative shrink-0">
      <HubAvatar id={bot.face ?? bot.id} size={size} />
      <StatusMark
        kind="bot"
        status={bot.status}
        face={size}
        label={t(`team.status.${bot.status}`)}
        className="absolute -right-0.5 -bottom-0.5"
      />
    </span>
  );
}
