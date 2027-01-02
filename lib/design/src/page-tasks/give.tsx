import { CheckIcon, UserPlusIcon } from "lucide-react";
import { useState } from "react";

import { Face } from "../arrivals/face";
import { useEnv } from "../task-pages/env";
import type { Assignable } from "../task-pages/model";
import { Button } from "../ui/button";
import {
  Command,
  CommandEmpty,
  CommandInput,
  CommandItem,
  CommandList,
} from "../ui/command";
import { Popover, PopoverContent, PopoverTrigger } from "../ui/popover";

// One assignee and five helpers (ADR-0521).
const MOST = 6;

/**
 * The button beside a line of words that gives it as a task: bots and
 * people are picked, and the first picked is responsible.
 */
export function GiveLine({
  holders,
  give,
}: {
  holders: () => Promise<readonly Assignable[]>;
  // Makes the task; it rejects where none was made.
  give: (holders: readonly string[]) => Promise<void>;
}) {
  const { t, why } = useEnv();
  const [open, setOpen] = useState(false);
  const [all, setAll] = useState<readonly Assignable[]>();
  const [picked, setPicked] = useState<readonly string[]>([]);
  const [failure, setFailure] = useState<string>();
  const [busy, setBusy] = useState(false);
  const change = (next: boolean) => {
    setOpen(next);
    if (!next) return;
    setPicked([]);
    setFailure(undefined);
    holders().then(setAll, (error: unknown) => setFailure(why(error)));
  };
  const toggle = (id: string) =>
    setPicked((now) =>
      now.includes(id)
        ? now.filter((one) => one !== id)
        : now.length < MOST
          ? [...now, id]
          : now,
    );
  const send = () => {
    setBusy(true);
    setFailure(undefined);
    give(picked).then(
      () => {
        setBusy(false);
        setOpen(false);
      },
      (error: unknown) => {
        setBusy(false);
        setFailure(why(error));
      },
    );
  };
  return (
    <Popover open={open} onOpenChange={change}>
      <PopoverTrigger asChild>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={t("taskPages.line.give")}
          title={t("taskPages.line.give")}
          className="opacity-0 group-hover/give:opacity-100 focus-visible:opacity-100 data-[state=open]:opacity-100 touch:size-11 touch:opacity-100"
        >
          <UserPlusIcon aria-hidden />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-64 p-1">
        <Command>
          <CommandInput placeholder={t("taskPages.line.find")} />
          <CommandList>
            {all && <CommandEmpty>{t("taskPages.line.none")}</CommandEmpty>}
            {all?.map((one) => (
              <CommandItem
                key={one.id}
                value={one.id}
                keywords={[one.name]}
                onSelect={() => toggle(one.id)}
                aria-checked={picked.includes(one.id)}
              >
                <Face sender={one} size={24} />
                <span className="min-w-0 truncate">{one.name}</span>
                {picked[0] === one.id && (
                  <span className="text-caption font-semibold text-brand">
                    {t("taskPages.responsible")}
                  </span>
                )}
                {picked.includes(one.id) && (
                  <CheckIcon aria-hidden className="ml-auto size-4" />
                )}
              </CommandItem>
            ))}
          </CommandList>
        </Command>
        {failure && (
          <p role="alert" className="px-2 py-1 text-sm text-destructive">
            {failure}
          </p>
        )}
        <p className="px-2 py-1 text-xs text-muted-foreground">
          {t("taskPages.line.seen")}
        </p>
        <Button
          size="sm"
          className="w-full"
          disabled={busy || picked.length === 0}
          onClick={send}
        >
          {t("taskPages.line.give")}
        </Button>
      </PopoverContent>
    </Popover>
  );
}
