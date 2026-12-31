import type { BlockType } from "../port/model";

export const CONTINUES: BlockType[] = ["bullet", "number", "todo"];
export const TEXTUAL: BlockType[] = [
  "p",
  "h1",
  "h2",
  "h3",
  "bullet",
  "number",
  "todo",
  "quote",
  "note",
];

// The lines the arrows bring the caret to.
export const CARET: BlockType[] = [...TEXTUAL, "table"];

// The markdown a line may start with, and the block it turns into.
export const SHORTCUTS: [RegExp, BlockType][] = [
  [/^###\s/, "h3"],
  [/^##\s/, "h2"],
  [/^#\s/, "h1"],
  [/^[-*]\s/, "bullet"],
  [/^1[.)]\s/, "number"],
  [/^\[\s?\]\s/, "todo"],
  [/^>\s/, "quote"],
];

export const STYLE: Partial<Record<BlockType, string>> = {
  p: "text-page",
  h1: "mt-6 text-heading-1 leading-snug font-[550] tracking-tight",
  h2: "mt-4 text-heading-2 leading-snug font-[550]",
  h3: "mt-3 text-page leading-snug font-semibold",
  bullet: "text-page",
  number: "text-page",
  todo: "text-page",
  quote: "text-page",
  note: "text-page",
};
