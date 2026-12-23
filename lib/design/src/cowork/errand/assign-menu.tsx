import { Command as CommandPrimitive } from "cmdk";
import { ChevronDownIcon, SearchIcon, UserMinusIcon } from "lucide-react";
import { type ComponentProps, type ReactNode, useId, useState } from "react";

import { useIsMobile } from "../../hooks/use-mobile";
import { cn } from "../../lib/utils";
import { Button } from "../../ui/button";
import {
  Command,
  CommandEmpty,
  CommandItem,
  CommandList,
} from "../../ui/command";
import { Popover, PopoverContent, PopoverTrigger } from "../../ui/popover";
import { Sheet, SheetContent, SheetTitle, SheetTrigger } from "../../ui/sheet";
import { Skeleton } from "../../ui/skeleton";
import { ErrandFace, type ErrandFaceOf } from "./face";
import type { AssignBot } from "./model";
import type { ErrandT } from "./words";

// The button that gives a task to one of the person's own bots
// (ADR-0398), and its menu. Once the task is given, the button is that
// bot's face and name, and the menu also takes the task back. The bots
// stand in the order given, those that cannot be picked last. Picking
// one asks nothing more. On a phone the menu rises from the bottom.
export function AssignMenu({
  bots,
  given,
  blocked,
  busy,
  list,
  retry,
  className,
  pick,
  release,
  newBot,
  opened,
  face,
  t,
}: {
  bots: readonly AssignBot[];
  // The id of the bot that has the task.
  given?: string;
  // The organization does not let its tasks be given to a bot.
  blocked?: boolean;
  // Something is being done, so nothing more is picked.
  busy?: boolean;
  // Where the bots are not read yet, or could not be. Those given in
  // `bots` stand while they are read again.
  list?: "reading" | "unread";
  retry?: () => void;
  // Of the button, for the place the app puts it in.
  className?: string;
  pick: (id: string) => void;
  release: () => void;
  newBot: () => void;
  // Called as the menu opens, to read the bots again.
  opened?: () => void;
  face: ErrandFaceOf;
  t: ErrandT;
}) {
  const [open, setOpen] = useState(false);
  const phone = useIsMobile();
  const [Root, Trigger] = phone
    ? [Sheet, SheetTrigger]
    : [Popover, PopoverTrigger];
  const holder = bots.find((bot) => bot.id === given);
  const why = useId();
  const reason = (bot: AssignBot) =>
    bot.unavailable &&
    (bot.unavailable.why === "off"
      ? t("assign.off")
      : t("assign.engine", { engine: bot.unavailable.engine }));
  // Closed first: what is done may move the focus.
  const then = (done: () => void) => () => {
    setOpen(false);
    done();
  };

  if (blocked)
    return (
      <span
        className="inline-flex min-w-0 items-center gap-2"
        title={t("assign.blocked")}
      >
        {/* The short of it is seen beside the button, by those who
            cannot point at it too. */}
        <span aria-hidden className="truncate text-xs text-muted-foreground">
          {t("assign.blockedShort")}
        </span>
        <Button
          variant="outline"
          size="sm"
          disabled
          aria-describedby={why}
          className={className}
        >
          {t("assign.action")}
        </Button>
        <span id={why} className="sr-only">
          {t("assign.blocked")}
        </span>
      </span>
    );

  const releaseRow = given && (
    <Button
      variant="ghost"
      className="h-13 w-full justify-start gap-3 rounded-none border-t border-t-border px-3 font-normal"
      onClick={then(release)}
    >
      <UserMinusIcon aria-hidden />
      {t("assign.release")}
    </Button>
  );
  const menu = (
    <>
      {/* What was read before stands under the notice. */}
      {list === "unread" && (
        <div className="flex flex-col items-center gap-3 px-6 py-5 text-center text-sm text-muted-foreground">
          <p role="alert">{t("assign.unread")}</p>
          {retry && (
            <Button variant="outline" size="sm" onClick={retry}>
              {t("assign.retry")}
            </Button>
          )}
        </div>
      )}
      {bots.length === 0 && list === "unread" ? (
        releaseRow
      ) : bots.length === 0 && list === "reading" ? (
        <div aria-busy className="flex flex-col gap-2 p-3">
          <Skeleton className="h-9" />
          <Skeleton className="h-9" />
        </div>
      ) : bots.length === 0 ? (
        <>
          <div className="flex flex-col items-center gap-3 px-6 py-5 text-center text-sm text-muted-foreground">
            {t("assign.noBot")}
            <Button variant="outline" size="sm" onClick={then(newBot)}>
              {t("assign.newBot")}
            </Button>
          </div>
          {releaseRow}
        </>
      ) : (
        <>
          <Command label={t("assign.list")} className="p-0">
            <div className="flex items-center gap-2.5 border-b px-3">
              <SearchIcon
                aria-hidden
                className="size-4 shrink-0 text-muted-foreground"
              />
              <CommandPrimitive.Input
                placeholder={t("assign.find")}
                aria-describedby={why}
                className="h-11 min-w-0 flex-1 bg-transparent text-sm outline-hidden placeholder:text-muted-foreground focus-visible:ring-0"
              />
            </div>
            {/* The keys pass over a bot that cannot be picked, so why
                is said with the box. */}
            <span id={why} className="sr-only">
              {bots
                .filter((bot) => bot.unavailable)
                .map((bot) => `${bot.name}: ${reason(bot)}`)
                .join(", ")}
            </span>
            {/* Six bots show whole where the screen is tall enough. */}
            <CommandList
              label={t("assign.list")}
              className="max-h-[min(--spacing(80),calc(var(--radix-popover-content-available-height,100dvh)_-_--spacing(28)))] p-1"
            >
              <CommandEmpty>{t("assign.noMatch")}</CommandEmpty>
              {[
                ...bots.filter((bot) => !bot.unavailable),
                ...bots.filter((bot) => bot.unavailable),
              ].map((bot) => (
                <Row
                  key={bot.id}
                  value={bot.id}
                  keywords={[bot.name, bot.line ?? ""]}
                  disabled={!!bot.unavailable}
                  checked={bot.id === given}
                  // The bot that has the task is only shown as such.
                  onSelect={then(() => bot.id !== given && pick(bot.id))}
                >
                  <ErrandFace
                    id={bot.face ?? bot.id}
                    look={bot.look}
                    status={bot.status}
                    size={32}
                    face={face}
                    t={t}
                  />
                  <span className="flex min-w-0 flex-1 flex-col">
                    <span className="truncate font-semibold">{bot.name}</span>
                    <span
                      className={cn(
                        "truncate text-xs text-muted-foreground",
                        !(reason(bot) || bot.line) && "hidden",
                      )}
                    >
                      {reason(bot) || bot.line}
                    </span>
                    {bot.id === given && (
                      <span className="sr-only">{t("assign.current")}</span>
                    )}
                  </span>
                </Row>
              ))}
            </CommandList>
          </Command>
          {releaseRow}
        </>
      )}
      {(bots.length > 0 || given) && (
        <p className="border-t px-3 py-2.5 text-xs text-muted-foreground">
          {t("assign.scope")}
        </p>
      )}
    </>
  );

  return (
    <Root
      open={open}
      onOpenChange={(next) => {
        if (next && busy) return;
        setOpen(next);
        if (next) opened?.();
      }}
    >
      <Trigger asChild>
        <Button
          variant="outline"
          size="sm"
          aria-label={holder && t("assign.given", { name: holder.name })}
          // Not `disabled`, which would drop the focus the menu hands
          // back as something is picked.
          aria-disabled={busy || undefined}
          className={cn("aria-disabled:opacity-50", className)}
        >
          {holder ? (
            <>
              <ErrandFace
                id={holder.face ?? holder.id}
                look={holder.look}
                status={holder.status}
                size={24}
                face={face}
                t={t}
              />
              <span className="max-w-35 truncate">{holder.name}</span>
            </>
          ) : (
            t("assign.action")
          )}
          <ChevronDownIcon aria-hidden />
        </Button>
      </Trigger>
      {phone ? (
        <SheetContent
          side="bottom"
          showCloseButton={false}
          aria-describedby={undefined}
          className="max-h-[80dvh] gap-0 overflow-y-auto"
        >
          <SheetTitle className="sr-only">{t("assign.list")}</SheetTitle>
          {menu}
        </SheetContent>
      ) : (
        <PopoverContent
          align="end"
          aria-label={t("assign.list")}
          className="w-84 p-0"
        >
          {menu}
        </PopoverContent>
      )}
    </Root>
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
