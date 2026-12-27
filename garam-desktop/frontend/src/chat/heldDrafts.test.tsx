import { forgetHeld, HeldFor } from "@garam/design/hooks/use-held";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { LanguageProvider } from "../i18n";
import { Compose } from "../inbox/InboxThread";

afterEach(() => {
  cleanup();
  forgetHeld();
});

// A reply to `id`, as a screen that can be left and come back to.
function reply(send: (body: string) => Promise<void>, id: string | undefined) {
  return (
    <LanguageProvider
      core={{ language: async () => "en", setLanguage: async () => "en" }}
    >
      <HeldFor account="sam">
        {id && (
          <Compose
            key={id}
            about={{ org: "", screen: "inboxReply", id }}
            label="Reply"
            send={send}
          />
        )}
      </HeldFor>
    </LanguageProvider>
  );
}

const box = () => screen.getByRole<HTMLTextAreaElement>("textbox");
const write = (words: string) =>
  fireEvent.change(box(), { target: { value: words } });

test("keeps what was written to each through the screen being left", () => {
  const send = vi.fn(async () => {});
  const view = render(reply(send, "ada"));
  write("half a line");

  view.rerender(reply(send, "bo"));
  expect(box().value).toBe("");

  view.rerender(reply(send, undefined));
  view.rerender(reply(send, "ada"));
  expect(box().value).toBe("half a line");
});

test("sends once through a screen left mid-send, and holds nothing once sent", async () => {
  let sent = () => {};
  const send = vi.fn(
    () =>
      new Promise<void>((done) => {
        sent = done;
      }),
  );
  const view = render(reply(send, "ada"));
  write("once");
  fireEvent.keyDown(box(), { key: "Enter" });

  view.rerender(reply(send, undefined));
  view.rerender(reply(send, "ada"));
  fireEvent.keyDown(box(), { key: "Enter" });
  expect(send).toHaveBeenCalledTimes(1);

  await act(async () => sent());
  expect(box().value).toBe("");
});
