import { useCallback } from "react";

import {
  type HeldComment,
  TaskScope,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/bottool";
import type { CommentCalls } from "./comments";
import { HeldRequest } from "./HeldMessage";
import type { HubCore } from "./hub";
import { useT } from "./i18n";
import { answeredInTime } from "./tasks";
import { usePolled } from "./usePolled";

// A comment of a bot that brings someone into a conversation of a page.
export function HeldCommentRequest({
  core,
  comments,
  space,
  held,
  bot,
  to,
  unsendable,
  said,
  done,
  leave,
}: {
  core: HubCore;
  // What reads the conversation a reply is in, and the space of the
  // page: empty for the person's own, absent until it is known.
  comments?: CommentCalls;
  space?: string;
  held: HeldComment;
  // The names of the bot and of whom it mentions.
  bot: string;
  to: string;
  unsendable?: string;
  said: (words?: string) => void;
  done: () => void;
  leave: () => void;
}) {
  const t = useT();
  return (
    <HeldRequest
      id={held.id}
      state={held.state}
      title={t(held.thread ? "heldComment.reply" : "heldComment.new", {
        bot,
        to,
      })}
      subject={held.title || t("inbox.untitled")}
      body={held.body}
      from={bot}
      to={to}
      unsendable={unsendable}
      alwaysLabel={
        held.scope === TaskScope.ScopeOrganization
          ? t("heldTask.alwaysOrganization")
          : t("heldTask.alwaysRecipient", { to })
      }
      unknownNote={t("heldComment.unknown")}
      covers={t("heldComment.alwaysCovers")}
      failed={{
        approve: "heldComment.approveFailed",
        refuse: "heldComment.refuseFailed",
      }}
      approve={(forGood) => core.approveComment(held.id, forGood)}
      refuse={() => core.refuseComment(held.id)}
      said={said}
      done={done}
      leave={leave}
    >
      {held.thread ? (
        <Conversation comments={comments} space={space} held={held} />
      ) : held.quote ? (
        <Quote words={held.quote} before={held.before} after={held.after} />
      ) : (
        <p className="text-sm text-muted-foreground">
          {t("heldComment.onPage")}
        </p>
      )}
    </HeldRequest>
  );
}

// The words of the page a comment is on, between what stands beside
// them, dimmed, which tells which place of the page they are.
function Quote({
  words,
  before,
  after,
}: {
  words: string;
  before?: string;
  after?: string;
}) {
  return (
    <blockquote className="border-l-2 pl-3 text-sm break-words whitespace-pre-wrap">
      <span className="text-muted-foreground">{before}</span>
      <span className="font-semibold">{words}</span>
      <span className="text-muted-foreground">{after}</span>
    </blockquote>
  );
}

// The conversation a reply goes to: the words it is on and what opened
// it.
function Conversation({
  comments,
  space,
  held,
}: {
  comments?: CommentCalls;
  space?: string;
  held: HeldComment;
}) {
  const t = useT();
  const read = useCallback(
    async () =>
      comments && space !== undefined
        ? await answeredInTime(
            comments.list(
              // A bot replies on the person's own page only in
              // what this PC holds.
              { space, page: held.page, ...(!space && { unshared: true }) },
              { thread: held.thread },
            ),
          )
        : undefined,
    [comments, space, held.page, held.thread],
  );
  const { data, failure } = usePolled(read);
  if (failure) {
    return (
      <p role="alert" className="text-xs text-danger">
        {t("heldComment.readFailed", { reason: failure })}
      </p>
    );
  }
  const first = data?.comments?.find((one) => one.id === held.thread);
  const quote = data?.threads?.find((one) => one.id === held.thread)?.place
    ?.quote;
  return (
    first && (
      <>
        {quote && <Quote words={quote} />}
        <p className="text-sm break-words whitespace-pre-wrap">
          {first.deleted
            ? t("heldComment.toDeleted")
            : t("heldComment.to", { name: first.name, body: first.body })}
        </p>
      </>
    )
  );
}
