import { Button } from "@garam/design/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { LockIcon, PlusIcon, XIcon } from "lucide-react";
import { type ReactNode, useCallback } from "react";

import type { HubCore } from "../core/hub";
import { useT } from "../i18n";
import { usePolled } from "../lib/usePolled";
import type { Word } from "../messages.en";

// The outputs an automation's task can be allowed, each the hub's tools
// that make it, with what they do.
const OUTPUTS: [string, Word, Word][] = [
  ["chat", "automations.outputChat", "automations.outputChatWhat"],
  ["mail", "automations.outputMail", "automations.outputMailWhat"],
  ["document", "automations.outputDocument", "automations.outputDocumentWhat"],
  ["todo", "automations.outputTodo", "automations.outputTodoWhat"],
];

export interface Allowed {
  outputs: string[];
  tools: string[];
  everyTool: boolean;
}

const ROW = "flex min-h-10 w-full items-center gap-3";
const NAME = "w-40 shrink-0";

// What the task a start gives may call: nothing where nothing is ticked
// or added. A request from outside is allowed outputs alone, so no tool
// is offered to one.
export function Allow({
  core,
  bot,
  value,
  onChange,
  outside,
  offerEveryTool,
}: {
  core: Pick<HubCore, "automationTools">;
  bot: string;
  value: Allowed;
  onChange: (value: Allowed) => void;
  outside: boolean;
  // Only one from before it became a file allows every tool.
  offerEveryTool: boolean;
}) {
  const t = useT();
  const { outputs, tools, everyTool } = value;
  const every = !outside && everyTool;
  const tick = (
    label: string,
    what: string,
    checked: boolean,
    change: (checked: boolean) => void,
  ) => (
    <label key={label} className={`${ROW} cursor-pointer`}>
      <input
        type="checkbox"
        checked={checked}
        onChange={(event) => change(event.target.checked)}
        className="size-4 shrink-0 accent-primary"
      />
      <span className={NAME}>{label}</span>
      <span className="text-muted-foreground">{what}</span>
    </label>
  );
  return (
    <div className="w-full max-w-156 divide-y">
      {!outside &&
        offerEveryTool &&
        tick(
          t("automations.everyTool"),
          t("automations.everyToolWhat"),
          everyTool,
          (on) => onChange({ ...value, everyTool: on }),
        )}
      {!every &&
        OUTPUTS.map(([output, name, what]) =>
          tick(t(name), t(what), outputs.includes(output), (on) =>
            onChange({
              ...value,
              outputs: on
                ? [...outputs, output]
                : outputs.filter((one) => one !== output),
            }),
          ),
        )}
      {outside ? (
        <p className={`${ROW} text-muted-foreground`}>
          <LockIcon aria-hidden className="size-4 shrink-0" />
          <span className={NAME}>{t("automations.locked")}</span>
          <span>{t("automations.lockedList")}</span>
        </p>
      ) : (
        !every && (
          <Tools
            core={core}
            bot={bot}
            chosen={tools}
            onChange={(next) => onChange({ ...value, tools: next })}
          />
        )
      )}
    </div>
  );
}

function Tools({
  core,
  bot,
  chosen,
  onChange,
}: {
  core: Pick<HubCore, "automationTools">;
  bot: string;
  chosen: string[];
  onChange: (tools: string[]) => void;
}) {
  const t = useT();
  const read = useCallback(
    async () => (bot ? await core.automationTools(bot) : []),
    [core, bot],
  );
  const { data, failure } = usePolled(read, 30_000);
  const offered = (data ?? []).filter((one) => !chosen.includes(one.name));
  let none: ReactNode = null;
  if (failure)
    none = (
      <p role="alert" className="text-xs text-danger">
        {t("automations.readFailed", { reason: failure })}
      </p>
    );
  return (
    <div className={`${ROW} flex-wrap py-1.5`}>
      <span className="w-4 shrink-0" />
      <span className={NAME}>{t("automations.tools")}</span>
      <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2">
        {chosen.map((name) => (
          <span
            key={name}
            className="flex h-9 items-center gap-1 rounded-lg bg-muted pr-1 pl-3"
          >
            {name}
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={t("automations.removeTool", { name })}
              onClick={() => onChange(chosen.filter((one) => one !== name))}
            >
              <XIcon aria-hidden />
            </Button>
          </span>
        ))}
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button type="button" variant="outline" size="lg">
              <PlusIcon aria-hidden />
              {t("automations.addTool")}
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" className="max-h-80 w-auto">
            {offered.length === 0 && (
              <DropdownMenuItem disabled>
                {t("automations.noTools")}
              </DropdownMenuItem>
            )}
            {offered.map((one) => (
              <DropdownMenuItem
                key={one.name}
                title={one.description}
                onSelect={() => onChange([...chosen, one.name])}
              >
                {one.name}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
        {none}
      </div>
    </div>
  );
}
