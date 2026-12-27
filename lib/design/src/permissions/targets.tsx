import { PlusIcon, XIcon } from "lucide-react";
import { useId, useState } from "react";

import { Button } from "../ui/button";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "../ui/command";
import { Input } from "../ui/input";
import { Popover, PopoverContent, PopoverTrigger } from "../ui/popover";
import { useEnv } from "./env";
import {
  addItem,
  removeItem,
  targetKey,
  type Option,
  type Picking,
  type Condition,
} from "./model";
import { targetLabel } from "./labels";
import type { EditorNames } from "./model";

export function Chip({
  label,
  onRemove,
}: {
  label: string;
  onRemove: () => void;
}) {
  const { t } = useEnv();
  return (
    <li className="flex min-h-8 items-center gap-1 rounded-md bg-accent px-2.5">
      <span className="min-w-0 wrap-anywhere">{label}</span>
      <Button
        type="button"
        variant="ghost"
        size="icon-xs"
        className="-mr-1.5"
        aria-label={t("rules.remove", { name: label })}
        onClick={onRemove}
      >
        <XIcon aria-hidden />
      </Button>
    </li>
  );
}

function AddButton({ part, ...props }: { part: string }) {
  const { t } = useEnv();
  return (
    <Button
      type="button"
      variant="outline"
      className="text-muted-foreground"
      aria-label={t("rules.add") + " " + part}
      {...props}
    >
      <PlusIcon aria-hidden />
      {t("rules.add")}
    </Button>
  );
}

// Keeps the entries whose label or heading holds what was typed.
function holds(_: string, search: string, keywords: string[] = []) {
  const typed = search.trim().toLowerCase();
  return keywords.some((word) => word.toLowerCase().includes(typed)) ? 1 : 0;
}

// Who the rule is about, or where it applies, as chips and a searched
// list of what may be added.
export function Targets({
  part,
  title,
  options,
  names,
  picking,
  asked,
  onPick,
}: {
  part: "who" | "where";
  title: string;
  options: Option[];
  names: EditorNames;
  picking: Picking;
  // A save was asked for, so an empty list is called out.
  asked: boolean;
  onPick: (picking: Picking) => void;
}) {
  const env = useEnv();
  const { t } = env;
  const chosen = picking.choices[part];
  const held = chosen.map(targetKey);
  const groups = [...new Set(options.map((option) => option.group))];
  const emptied = picking.emptied.has(part);
  return (
    <ul className="flex min-w-0 flex-wrap items-center gap-2">
      {chosen.map((target, index) => (
        <Chip
          key={targetKey(target)}
          label={targetLabel(env, names, part, target)}
          onRemove={() => onPick(removeItem(picking, part, index))}
        />
      ))}
      {chosen.length === 0 && (
        <li
          aria-live="polite"
          className={
            emptied && (asked || !picking.untouched?.has(part))
              ? "text-danger"
              : emptied
                ? "sr-only"
                : undefined
          }
        >
          {emptied
            ? t("rules.pickOne")
            : t(part === "who" ? "rules.anyone" : "rules.anywhere")}
        </li>
      )}
      <li>
        <Popover>
          <PopoverTrigger asChild>
            <AddButton part={title} />
          </PopoverTrigger>
          <PopoverContent align="start" className="w-72 p-0">
            <Command filter={holds} label={t("rules.search")}>
              <CommandInput placeholder={t("rules.search")} />
              <CommandList>
                <CommandEmpty>{t("rules.noneFound")}</CommandEmpty>
                {groups.map((group) => (
                  <CommandGroup
                    key={group}
                    heading={t(`rules.people.${group}`)}
                  >
                    {options
                      .filter((option) => option.group === group)
                      .map((option) => {
                        const key = targetKey(option.target);
                        const at = held.indexOf(key);
                        const label = targetLabel(
                          env,
                          names,
                          part,
                          option.target,
                        );
                        return (
                          <CommandItem
                            key={key}
                            value={key}
                            keywords={[label]}
                            data-checked={at >= 0}
                            onSelect={() =>
                              onPick(
                                at >= 0
                                  ? removeItem(picking, part, at)
                                  : addItem(picking, part, option.target),
                              )
                            }
                          >
                            <span className="min-w-0 wrap-anywhere">
                              {label}
                            </span>
                          </CommandItem>
                        );
                      })}
                  </CommandGroup>
                ))}
              </CommandList>
            </Command>
          </PopoverContent>
        </Popover>
      </li>
    </ul>
  );
}

// The conditions, each a key that must equal a value.
export function Conditions({
  when,
  keys,
  onChange,
}: {
  when: Condition[];
  keys: string[];
  onChange: (when: Condition[]) => void;
}) {
  const { t, label } = useEnv();
  const id = useId();
  const [open, setOpen] = useState(false);
  const [key, setKey] = useState("");
  const [value, setValue] = useState("");
  const chosen = keys.includes(key) ? key : (keys[0] ?? "");
  const add = () => {
    if (value.trim() === "") return;
    onChange([...when, { key: chosen, value }]);
    setValue("");
    setOpen(false);
  };
  return (
    <ul className="flex min-w-0 flex-wrap items-center gap-2">
      {when.length === 0 && <li>{t("rules.when.none")}</li>}
      {when.map((one, at) => (
        <Chip
          key={`${at}\n${one.key}\n${one.value}`}
          label={`${label("key", one.key)} = ${one.value}`}
          onRemove={() => onChange(when.filter((_, i) => i !== at))}
        />
      ))}
      {keys.length > 0 && (
        <li>
          <Popover open={open} onOpenChange={setOpen}>
            <PopoverTrigger asChild>
              <AddButton part={t("rules.when")} />
            </PopoverTrigger>
            <PopoverContent className="flex flex-col gap-2">
              <label htmlFor={`${id}-key`}>{t("rules.key")}</label>
              <select
                id={`${id}-key`}
                value={chosen}
                onChange={(event) => setKey(event.target.value)}
                className="h-9 rounded-md border bg-background px-2"
              >
                {keys.map((one) => (
                  <option key={one} value={one}>
                    {label("key", one)}
                  </option>
                ))}
              </select>
              <label htmlFor={`${id}-value`}>{t("rules.value")}</label>
              <Input
                id={`${id}-value`}
                value={value}
                onChange={(event) => setValue(event.target.value)}
                onKeyDown={(event) => {
                  // Enter adds the condition and never saves the rule.
                  if (event.key !== "Enter") return;
                  event.preventDefault();
                  add();
                }}
              />
              <Button type="button" onClick={add}>
                {t("rules.add")}
              </Button>
            </PopoverContent>
          </Popover>
        </li>
      )}
    </ul>
  );
}
