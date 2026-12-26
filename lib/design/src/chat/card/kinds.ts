import type { ComponentType } from "react";

import type { PartProps } from "./port";
import { ChoosePart } from "./choose";
import { ConnectorPart } from "./connector";
import { ContactPart } from "./contact";
import { SendPart } from "./send";
import { SkillPart } from "./skill";

export interface Kind {
  part: ComponentType<PartProps>;
  // Whether the person may answer in words of their own.
  words: boolean;
}

// How each kind of card is drawn. A kind that is not here shows what the
// bot said and that a newer version is needed, with no button.
export const KINDS: ReadonlyMap<string, Kind> = new Map([
  ["choose", { part: ChoosePart, words: true }],
  ["contact", { part: ContactPart, words: true }],
  ["skill", { part: SkillPart, words: true }],
  ["connector", { part: ConnectorPart, words: true }],
  ["send", { part: SendPart, words: false }],
]);
