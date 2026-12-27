"use client";

import { useId } from "react";

import {
  BOT_CHARACTERS,
  BOT_COLORS,
  BOT_FACES,
  BOT_HEADWEAR,
  BOT_TOOLS,
  type BotCharacter,
  type BotColor,
  type BotFace,
  type BotHeadwear,
  type BotLook,
  type BotTool,
} from "../lib/bot-look";
import { cn } from "../lib/class-names";
import { BotAvatar } from "./bot-avatar";

/** The words the picker draws, which each app answers in its language. */
export interface BotLookPickerWords {
  preview: string;
  character: string;
  color: string;
  headwear: string;
  face: string;
  tool: string;
  noHeadwear: string;
  noFace: string;
  noTool: string;
  characters: Record<BotCharacter, string>;
  colors: Record<BotColor, string>;
  heads: Record<BotHeadwear, string>;
  faces: Record<BotFace, string>;
  tools: Record<BotTool, string>;
}

interface Option {
  label: string;
  look: BotLook;
}

/** One option per part a slot takes, with "none" first. */
function slotOptions<Slot extends "head" | "face" | "tool">(
  look: BotLook,
  slot: Slot,
  none: string,
  names: Record<NonNullable<BotLook[Slot]>, string>,
  parts: readonly NonNullable<BotLook[Slot]>[],
): Option[] {
  return [null, ...parts].map((part) => ({
    label: part ? names[part] : none,
    look: { ...look, [slot]: part },
  }));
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
  words,
  className,
}: {
  value: BotLook;
  onChange: (look: BotLook) => void;
  words: BotLookPickerWords;
  className?: string;
}) {
  const name = useId();
  const groups: { label: string; options: Option[] }[] = [
    {
      label: words.character,
      options: BOT_CHARACTERS.map((character) => ({
        label: words.characters[character.name],
        look: character.look,
      })),
    },
    {
      label: words.color,
      options: BOT_COLORS.map((color) => ({
        label: words.colors[color],
        look: { ...value, color },
      })),
    },
    {
      label: words.headwear,
      options: slotOptions(
        value,
        "head",
        words.noHeadwear,
        words.heads,
        BOT_HEADWEAR,
      ),
    },
    {
      label: words.face,
      options: slotOptions(value, "face", words.noFace, words.faces, BOT_FACES),
    },
    {
      label: words.tool,
      options: slotOptions(value, "tool", words.noTool, words.tools, BOT_TOOLS),
    },
  ];
  return (
    <div className={cn("flex flex-wrap items-start gap-6", className)}>
      <BotAvatar look={value} size={144} label={words.preview} />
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
