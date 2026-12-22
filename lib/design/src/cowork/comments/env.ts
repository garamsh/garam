import { type CommentEnv, useEnv, useName } from "../env/env";
import type { Party } from "../port/model";
import { codeOf, refusalOf } from "../port/port";
import type { CommentWord } from "./words";

export function useCommentEnv(): CommentEnv {
  const { comments } = useEnv();
  if (!comments) throw new Error("a comment in an app without comments");
  return comments;
}

export function useCalled() {
  const name = useName();
  return (who: Party) => who.name || name(who.id);
}

// Why something was not kept, in the words the person is told.
export function whyNot(error: unknown): CommentWord {
  switch (codeOf(error)) {
    case "cowork.place_gone":
    case "cowork.place_repeated":
      return "comment.wordsGone";
    default:
      return `comment.failed.${refusalOf(error)}`;
  }
}
