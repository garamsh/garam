"use client";

import { ChevronsUpDown } from "lucide-react";
import { useState } from "react";

import { modelGroups, modelLabel } from "../lib/models";
import { cn } from "../lib/class-names";
import { Button } from "../ui/button";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "../ui/command";
import { Popover, PopoverContent, PopoverTrigger } from "../ui/popover";

export interface ModelPickerWords {
  /** Shown on the closed control while nothing is chosen. */
  choose: string;
  search: string;
  /** Shown where the search finds nothing. */
  none: string;
  recommended: string;
  /** The heading of the models garam does not know the maker of. */
  other: string;
  /** Says that the model in use may not be used any more. */
  gone: (model: string) => string;
}

/**
 * Picks one of the models that may be used, by the name people read,
 * searched by that name, its maker or its ID. Recommended ones lead and
 * the rest follow by maker.
 */
export function ModelPicker({
  models,
  value,
  onChange,
  words,
  was,
  unavailable = {},
  unset,
  name,
  id,
  disabled,
  className,
  quiet = false,
  "aria-label": label,
  "aria-describedby": describedBy,
  "aria-invalid": invalid,
}: {
  /** The IDs that may be used. */
  models: readonly string[];
  /** The chosen ID, or `""` for none. */
  value: string;
  onChange: (model: string) => void;
  words: ModelPickerWords;
  /** The model in use before this choice; told of where it has gone. */
  was?: string;
  /**
   * Of `models`, those that do not work now, each with why in one line.
   * They are listed dimmed and cannot be chosen.
   */
  unavailable?: Readonly<Record<string, string>>;
  /**
   * The name of choosing no model, offered where the engine may choose
   * its own; absent where a model has to be named.
   */
  unset?: string;
  /** Sends the chosen ID with the form under this name. */
  name?: string;
  id?: string;
  disabled?: boolean;
  className?: string;
  /**
   * The model's name alone in grey with no border, as a message box
   * holds it.
   */
  quiet?: boolean;
  "aria-label"?: string;
  "aria-describedby"?: string;
  "aria-invalid"?: true;
}) {
  const [open, setOpen] = useState(false);
  const gone = was && !models.includes(was) ? was : undefined;
  const chosen = value ? modelLabel(value) : null;
  const pick = (model: string) => {
    onChange(model);
    setOpen(false);
  };

  return (
    <div
      className={cn(
        "flex gap-1",
        quiet ? "min-w-0 items-center gap-2" : "flex-col",
        className,
      )}
    >
      {name && <input type="hidden" name={name} value={value} />}
      <Popover open={open} onOpenChange={setOpen}>
        <PopoverTrigger asChild>
          <Button
            type="button"
            variant={quiet ? "ghost" : "outline"}
            size={quiet ? "sm" : "default"}
            role="combobox"
            aria-label={label}
            aria-expanded={open}
            aria-describedby={describedBy}
            aria-invalid={invalid}
            id={id}
            disabled={disabled}
            className={cn(
              "font-normal",
              quiet
                ? "min-w-0 text-caption text-muted-foreground"
                : "w-full justify-between",
            )}
          >
            <span className="flex min-w-0 items-baseline gap-2">
              <span className="truncate">
                {chosen?.name ?? unset ?? words.choose}
              </span>
              {!quiet && chosen?.company && (
                <span className="truncate text-muted-foreground">
                  {chosen.company}
                </span>
              )}
            </span>
            {!quiet && (
              <ChevronsUpDown aria-hidden className="text-muted-foreground" />
            )}
          </Button>
        </PopoverTrigger>
        <PopoverContent
          align={quiet ? "end" : "start"}
          className={cn(
            "min-w-64 p-0",
            !quiet && "w-(--radix-popover-trigger-width)",
          )}
        >
          <Command defaultValue={value}>
            <CommandInput
              placeholder={words.search}
              aria-label={words.search}
            />
            <CommandList>
              <CommandEmpty>{words.none}</CommandEmpty>
              {unset !== undefined && (
                <CommandGroup>
                  <CommandItem
                    value={unset}
                    data-checked={value === ""}
                    onSelect={() => pick("")}
                  >
                    {unset}
                  </CommandItem>
                </CommandGroup>
              )}
              {modelGroups(models).map((group) => (
                <CommandGroup
                  key={
                    group.recommended ? "recommended" : (group.company ?? "")
                  }
                  heading={
                    group.recommended
                      ? words.recommended
                      : (group.company ?? words.other)
                  }
                >
                  {group.ids.map((model) => {
                    const label = modelLabel(model);
                    return (
                      <CommandItem
                        key={model}
                        value={model}
                        keywords={[label.name, label.company ?? ""]}
                        data-checked={value === model}
                        disabled={model in unavailable}
                        onSelect={() => pick(model)}
                      >
                        <span className="flex min-w-0 flex-col">
                          <span className="flex items-baseline gap-2">
                            <span className="truncate">{label.name}</span>
                            {group.recommended && label.company && (
                              <span className="text-muted-foreground">
                                {label.company}
                              </span>
                            )}
                          </span>
                          {model in unavailable && (
                            <span className="text-xs text-muted-foreground">
                              {unavailable[model]}
                            </span>
                          )}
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
      {gone && (
        <p role="status" className="text-sm text-warn">
          {words.gone(modelLabel(gone).name)}
        </p>
      )}
    </div>
  );
}
