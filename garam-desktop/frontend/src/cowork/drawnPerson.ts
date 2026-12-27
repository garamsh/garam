import type { Person as Drawn } from "@garam/design/cowork/env/env";
import { lookOfAnswer } from "@garam/design/lib/bot-look";

import type { Person } from "../core/coworkCore";

// A person as the shared screens take one: a bot with the look garam
// answered, drawn as its ID picks where garam answered none.
export function drawnPerson({
  id,
  name,
  bot,
  look,
}: Pick<Person, "id" | "name" | "bot" | "look">): Drawn {
  return { id, name, bot, look: look ? lookOfAnswer(look, id) : undefined };
}
