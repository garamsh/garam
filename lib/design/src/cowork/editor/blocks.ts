import type { Block, BlockType } from "../port/model";
import { textOf } from "./safe-html";

let counter = 0;
export const newId = (prefix: string) =>
  `${prefix}-${Date.now().toString(36)}-${(counter++).toString(36)}`;

// A line of a page, written by `by`.
export const block = (
  type: BlockType,
  by: string,
  text = "",
  extra: Partial<Block> = {},
): Block => ({ id: newId("b"), type, text, by, ...extra });

// The text of inline HTML, for search and for a title.
export const plain = (html: string) =>
  html.includes("<") || html.includes("&") ? textOf(html) : html;
