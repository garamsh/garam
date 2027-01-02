import { codeOf, message } from "../lib/message";
import type { Word } from "../messages.en";

type Say = (word: Word, values?: Record<string, string>) => string;

/**
 * Why what was asked of a bot's email did not go through. One whose
 * answer did not come may have been done, and is said so.
 */
export const emailWhy = (
  error: unknown,
  t: Say,
  {
    failed = "email.answerFailed",
    unknown = "email.answerUnknown",
  }: { failed?: Word; unknown?: Word } = {},
) =>
  codeOf(error)?.code === "email.answer_unknown"
    ? t(unknown)
    : t(failed, { reason: message(error, t) });
