import { forgetHeld, HeldFor, useHeld } from "@garam/design/hooks/use-held";
import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import {
  chatDraft,
  NEW_MESSAGE,
  NEW_RECIPIENT,
  replyDraft,
  useDropDraftsTo,
} from "./drafts";
import { OWNER } from "../core/hub";

afterEach(() => {
  cleanup();
  forgetHeld();
});

const signedIn = ({ children }: { children: React.ReactNode }) => (
  <HeldFor account="sam">{children}</HeldFor>
);

test("deleting a bot drops what was being written to it and to no other", () => {
  const { result } = renderHook(
    () => ({
      chat: useHeld(chatDraft("ada"), ""),
      other: useHeld(chatDraft("bo"), ""),
      reply: useHeld(replyDraft(OWNER, "ada"), ""),
      to: useHeld<string | undefined>(NEW_RECIPIENT, undefined),
      message: useHeld(NEW_MESSAGE, ""),
      drop: useDropDraftsTo("ada"),
    }),
    { wrapper: signedIn },
  );
  act(() => {
    result.current.chat[1]("a");
    result.current.other[1]("b");
    result.current.reply[1]("c");
    result.current.to[1]("ada");
    result.current.message[1]("d");
  });

  act(() => result.current.drop());

  const { chat, other, reply, to, message } = result.current;
  expect([chat[0], reply[0], to[0], message[0]]).toEqual([
    "",
    "",
    undefined,
    "",
  ]);
  expect(other[0]).toBe("b");
});
