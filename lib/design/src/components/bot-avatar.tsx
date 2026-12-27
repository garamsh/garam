// Declares WebP imports for an app that does not already.
// eslint-disable-next-line @typescript-eslint/triple-slash-reference
/// <reference path="../assets/bot-characters/webp.d.ts" />
import amber from "../assets/bot-characters/body/body-amber.webp";
import indigo from "../assets/bot-characters/body/body-indigo.webp";
import lime from "../assets/bot-characters/body/body-lime.webp";
import orange from "../assets/bot-characters/body/body-orange.webp";
import rose from "../assets/bot-characters/body/body-rose.webp";
import teal from "../assets/bot-characters/body/body-teal.webp";
import glasses from "../assets/bot-characters/parts/face-glasses.webp";
import clipboard from "../assets/bot-characters/parts/hand-clipboard.webp";
import magnifier from "../assets/bot-characters/parts/hand-magnifier.webp";
import pencil from "../assets/bot-characters/parts/hand-pencil.webp";
import wrench from "../assets/bot-characters/parts/hand-wrench.webp";
import antenna from "../assets/bot-characters/parts/head-antenna.webp";
import beanie from "../assets/bot-characters/parts/head-beanie.webp";
import cap from "../assets/bot-characters/parts/head-cap.webp";
import hardhat from "../assets/bot-characters/parts/head-hardhat.webp";
import headset from "../assets/bot-characters/parts/head-headset.webp";
import {
  defaultBotLook,
  knownBotLook,
  type BotColor,
  type BotFace,
  type BotHeadwear,
  type BotLook,
  type BotTool,
} from "../lib/bot-look";
import { cn } from "../lib/class-names";

type Image = typeof indigo;

const BODY: Record<BotColor, Image> = {
  indigo,
  amber,
  teal,
  orange,
  rose,
  lime,
};
const FACE: Record<BotFace, Image> = { glasses };
const HEAD: Record<BotHeadwear, Image> = {
  headset,
  hardhat,
  cap,
  beanie,
  antenna,
};
const TOOL: Record<BotTool, Image> = {
  clipboard,
  magnifier,
  wrench,
  pencil,
};

/** The largest size, in pixels, that shows the head alone. */
const HEAD_ONLY_MAX = 28;

// The head is the 720px square at (152, 40) of the kit's 1024px canvas,
// scaled here to fill the avatar.
const HEAD_CROP = {
  width: `${(1024 / 720) * 100}%`,
  height: `${(1024 / 720) * 100}%`,
  left: `${(-152 / 720) * 100}%`,
  top: `${(-40 / 720) * 100}%`,
};
const WHOLE_BODY = { width: "100%", height: "100%", left: 0, top: 0 };

/**
 * A bot drawn from the character kit: its body with whatever it wears
 * and holds. At 28px and below, or with `head`, only the head shows. `look` is the one
 * saved for the bot; without it the bot's id picks one, as it does for
 * any part the saved look names that the kit does not hold.
 *
 * It is hidden from assistive technology unless `label` names it, since
 * it usually sits beside the bot's name.
 */
export function BotAvatar({
  botId,
  look,
  size,
  label,
  className,
  headOnly: asHead,
}: {
  size: number;
  /** Draws the head alone at any size. */
  headOnly?: boolean;
  label?: string;
  className?: string;
} & (
  | { botId: string; look?: BotLook | null }
  // A bot still being made has a look and no id.
  | { botId?: undefined; look: BotLook }
)) {
  const id = botId ?? "";
  const { color, face, head, tool } = look
    ? knownBotLook(look, id)
    : defaultBotLook(id);
  // In the order they are stacked, the body at the bottom.
  const layers = [
    { slot: "body", name: color, image: BODY[color] },
    face && { slot: "face", name: face, image: FACE[face] },
    head && { slot: "head", name: head, image: HEAD[head] },
    tool && { slot: "tool", name: tool, image: TOOL[tool] },
  ].filter((layer) => !!layer);
  const headOnly = asHead || size <= HEAD_ONLY_MAX;
  return (
    <span
      data-slot="bot-avatar"
      data-crop={headOnly ? "head" : "none"}
      role={label ? "img" : undefined}
      aria-label={label}
      aria-hidden={label ? undefined : true}
      className={cn(
        "relative inline-block shrink-0 overflow-hidden",
        className,
      )}
      style={{ width: size, height: size }}
    >
      <span
        // A dark ground swallows the black headset: a faint outline
        // keeps its shape.
        className="absolute dark:drop-shadow-[0_0_1px_var(--muted-foreground)]"
        style={headOnly ? HEAD_CROP : WHOLE_BODY}
      >
        {layers.map(({ slot, name, image }) => (
          // Vite builds this too, so it cannot be next/image.
          // eslint-disable-next-line @next/next/no-img-element
          <img
            key={slot}
            data-layer={`${slot}-${name}`}
            src={typeof image === "string" ? image : image.src}
            alt=""
            draggable={false}
            className="absolute inset-0 size-full max-w-none"
          />
        ))}
      </span>
    </span>
  );
}
