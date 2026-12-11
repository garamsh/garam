"use client";

import { useId } from "react";

import {
  BOT_CHARACTERS,
  BOT_COLORS,
  BOT_FACES,
  BOT_HEADWEAR,
  BOT_TOOLS,
  type BotLook,
} from "../lib/bot-look";
import { cn } from "../lib/utils";
import { BotAvatar } from "./bot-avatar";

interface Option {
  label: string;
  look: BotLook;
}

/** One option per part a slot takes, with "none" first. */
function slotOptions<Slot extends "head" | "face" | "tool">(
  look: BotLook,
  slot: Slot,
  none: string,
  parts: readonly NonNullable<BotLook[Slot]>[],
): Option[] {
  return [null, ...parts].map((part) => ({
    label: part ? title(part) : none,
    look: { ...look, [slot]: part },
  }));
}

function title(word: string): string {
  return word === "hardhat"
    ? "Hard hat"
    : word[0].toUpperCase() + word.slice(1);
}

function sameLook(a: BotLook, b: BotLook): boolean {
  return (
    a.color === b.color &&
    a.head === b.head &&
    a.face === b.face &&
    a.tool === b.tool
  );
}

/**
 * Decorates a bot: pick a ready-made character, or swap its colour and
 * parts one at a time, each kind in a row of its own. Each choice is
 * drawn as the bot would look with it, so only the rows carry text.
 */
export function BotLookPicker({
  value,
  onChange,
  className,
}: {
  value: BotLook;
  onChange: (look: BotLook) => void;
  className?: string;
}) {
  const name = useId();
  const groups: { label: string; options: Option[] }[] = [
    {
      label: "Character",
      options: BOT_CHARACTERS.map((character) => ({
        label: character.name,
        look: character.look,
      })),
    },
    {
      label: "Color",
      options: BOT_COLORS.map((color) => ({
        label: title(color),
        look: { ...value, color },
      })),
    },
    {
      label: "Headwear",
      options: slotOptions(value, "head", "No headwear", BOT_HEADWEAR),
    },
    {
      label: "Face",
      options: slotOptions(value, "face", "Nothing on the face", BOT_FACES),
    },
    {
      label: "Tool",
      options: slotOptions(value, "tool", "No tool", BOT_TOOLS),
    },
  ];
  return (
    <div className={cn("flex flex-wrap items-start gap-6", className)}>
      <BotAvatar look={value} size={144} label="Preview" />
      <div className="flex flex-col gap-3">
        {groups.map((group, index) => (
          <fieldset
            key={group.label}
            // A rule sets the ready-made characters off the parts.
            className={cn(
              "flex flex-wrap items-center gap-1.5",
              index === 0 && "border-b border-border pb-3",
            )}
          >
            <legend className="sr-only">{group.label}</legend>
            <span aria-hidden className="w-20 text-xs text-muted-foreground">
              {group.label}
            </span>
            {group.options.map((option) => (
              <label
                key={option.label}
                title={option.label}
                className="relative cursor-pointer rounded-lg border border-border p-1 hover:bg-muted has-checked:border-primary has-checked:ring-1 has-checked:ring-primary has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-ring"
              >
                <input
                  type="radio"
                  name={`${name}-${group.label}`}
                  aria-label={option.label}
                  checked={sameLook(option.look, value)}
                  onChange={() => onChange(option.look)}
                  className="sr-only"
                />
                <BotAvatar look={option.look} size={56} />
              </label>
            ))}
          </fieldset>
        ))}
      </div>
    </div>
  );
}
