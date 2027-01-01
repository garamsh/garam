import { particles, topicParticle } from "../cowork/errand/josa";
import type { TaskPagesEnv } from "./env";
import type { Sender } from "./model";

// How a sentence names someone: who did it, whom it was done to, or
// whom it is about. A person is addressed with respect where the
// language does that, a bot is not.
export function called(
  t: TaskPagesEnv["t"],
  { name, bot }: Sender,
  as: "subject" | "to" | "topic",
) {
  if (!bot) return t(`taskPages.person.${as}`, { name });
  if (as === "to") return t("taskPages.bot.to", { name });
  return as === "subject"
    ? t("taskPages.bot.subject", { name, ga: particles(name).ga })
    : t("taskPages.bot.topic", { name, topic: topicParticle(name) });
}
