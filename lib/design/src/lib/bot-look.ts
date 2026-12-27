/** The body colours of the bot character kit. */
export const BOT_COLORS = [
  "indigo",
  "amber",
  "teal",
  "orange",
  "rose",
  "lime",
] as const;

/** What a bot can wear on its head. */
export const BOT_HEADWEAR = [
  "headset",
  "hardhat",
  "cap",
  "beanie",
  "antenna",
] as const;

/** What a bot can wear on its face. */
export const BOT_FACES = ["glasses"] as const;

/** What a bot can hold. */
export const BOT_TOOLS = [
  "clipboard",
  "magnifier",
  "wrench",
  "pencil",
] as const;

export type BotColor = (typeof BOT_COLORS)[number];
export type BotHeadwear = (typeof BOT_HEADWEAR)[number];
export type BotFace = (typeof BOT_FACES)[number];
export type BotTool = (typeof BOT_TOOLS)[number];

/** The names of the ready-made characters. */
export type BotCharacter =
  "Loa" | "Reviewer" | "Researcher" | "Ops" | "Writer" | "Guide";

/** How one bot is drawn. `null` leaves that slot empty. */
export interface BotLook {
  color: BotColor;
  head: BotHeadwear | null;
  face: BotFace | null;
  tool: BotTool | null;
}

/** The ready-made looks a person starts from. */
export const BOT_CHARACTERS: readonly {
  name: BotCharacter;
  look: BotLook;
}[] = [
  {
    name: "Loa",
    look: { color: "indigo", head: "headset", face: null, tool: null },
  },
  {
    name: "Reviewer",
    look: { color: "amber", head: null, face: "glasses", tool: "clipboard" },
  },
  {
    name: "Researcher",
    look: { color: "teal", head: "antenna", face: null, tool: "magnifier" },
  },
  {
    name: "Ops",
    look: { color: "orange", head: "hardhat", face: null, tool: "wrench" },
  },
  {
    name: "Writer",
    look: { color: "rose", head: "beanie", face: null, tool: "pencil" },
  },
  {
    name: "Guide",
    look: { color: "lime", head: "cap", face: null, tool: null },
  },
];

/**
 * The look of a bot nobody has decorated: one of the ready-made ones,
 * chosen by the bot's id alone, so every screen and every device draws
 * the same bot the same way. Changing this or the order of
 * `BOT_CHARACTERS` changes the face of every such bot.
 */
export function defaultBotLook(botId: string): BotLook {
  // 32-bit FNV-1a: ids that differ in one character land far apart.
  let hash = 0x811c9dc5;
  for (let i = 0; i < botId.length; i += 1) {
    hash = Math.imul(hash ^ botId.charCodeAt(i), 0x01000193);
  }
  return BOT_CHARACTERS[(hash >>> 0) % BOT_CHARACTERS.length].look;
}

/**
 * `saved`, with each slot naming a part the kit does not hold (one
 * saved by another version of the kit) taken from the bot's default
 * look instead. `null` stays an empty slot.
 */
export function knownBotLook(
  saved: Partial<Record<keyof BotLook, unknown>>,
  botId: string,
): BotLook {
  const fallback = defaultBotLook(botId);
  const part = <Part extends string>(
    value: unknown,
    parts: readonly Part[],
  ): value is Part => (parts as readonly unknown[]).includes(value);
  const slot = <Part extends string>(
    value: unknown,
    parts: readonly Part[],
    otherwise: Part | null,
  ) => (value === null || part(value, parts) ? value : otherwise);
  return {
    color: part(saved.color, BOT_COLORS) ? saved.color : fallback.color,
    head: slot(saved.head, BOT_HEADWEAR, fallback.head),
    face: slot(saved.face, BOT_FACES, fallback.face),
    tool: slot(saved.tool, BOT_TOOLS, fallback.tool),
  };
}

/**
 * The look kept as `text`, which is what `JSON.stringify` makes of a
 * `BotLook`. Text that holds no look, such as the empty text of a bot
 * nobody has decorated, is the bot's default look.
 */
export function parseBotLook(text: string, botId: string): BotLook {
  let saved: unknown;
  try {
    saved = JSON.parse(text);
  } catch {
    return defaultBotLook(botId);
  }
  return typeof saved === "object" && saved !== null
    ? knownBotLook(saved, botId)
    : defaultBotLook(botId);
}

/**
 * A look as garam answers it: a slot the bot leaves empty is left out,
 * and a name may be one this kit does not hold.
 */
export interface AnsweredLook {
  color: string;
  head?: string | null;
  face?: string | null;
  tool?: string | null;
}

/**
 * The look garam answered, as this kit draws it. A slot left out is
 * empty, where `knownBotLook` takes one from the default look.
 */
export function lookOfAnswer(answered: AnsweredLook, botId: string): BotLook {
  const { color, head = null, face = null, tool = null } = answered;
  return knownBotLook({ color, head, face, tool }, botId);
}
