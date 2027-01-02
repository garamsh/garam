import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";

import type { UnownedEmail } from "../core/botEmail";
import { LanguageProvider } from "../i18n";
import { EmailLeft } from "./EmailLeft";

Element.prototype.hasPointerCapture = () => false;
Element.prototype.scrollIntoView = () => {};

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const roa: UnownedEmail = {
  bot: "roa",
  name: "로아",
  addresses: ["roa@agents.seum.kr"],
  threads: 4,
};

// An organization whose bots' email is left, as `left` then is.
function draw(left: UnownedEmail[], over = {}, language: "en" | "ko" = "en") {
  localStorage.setItem("garam-desktop:language", language);
  const core = {
    unownedEmail: vi.fn(async () => left),
    emailReaders: vi.fn(async () => [
      { grn: "grn:root/iam/user/mina", name: "Mina", you: false },
      { grn: "grn:seum/iam/group/sales", name: "Sales", you: false },
    ]),
    answerForEmail: vi.fn(async () => {}),
    deleteUnownedEmail: vi.fn(async () => {}),
    ...over,
  };
  render(
    <LanguageProvider
      core={{
        language: async () => language,
        setLanguage: async () => language,
      }}
    >
      <EmailLeft core={core} org="seum" />
    </LanguageProvider>,
  );
  return { core, user: userEvent.setup() };
}

it("names a person whom its asks go to, and no team", async () => {
  const { core, user } = draw([roa, { ...roa, bot: "old", name: "" }]);
  const [first, second] = await screen.findAllByRole("listitem");
  expect(first!.textContent).toContain("로아roa@agents.seum.kr4 threads");
  expect(second!.textContent).toContain("old");
  await user.click(
    within(first!).getByRole("button", { name: "Choose who its asks go to" }),
  );
  const mina = await screen.findByRole("menuitem", { name: "Mina" });
  expect(screen.getAllByRole("menuitem")).toEqual([mina]);
  await user.click(mina);
  expect(core.answerForEmail).toHaveBeenCalledWith(
    "seum",
    "roa",
    "grn:root/iam/user/mina",
  );
  await waitFor(() => expect(core.unownedEmail).toHaveBeenCalledTimes(2));
});

it("is chosen for once at a time, and read again only once it is done", async () => {
  const ends: (() => void)[] = [];
  const wait = () => new Promise<void>((done) => ends.push(done));
  const { core, user } = draw([roa], {
    answerForEmail: wait,
    deleteUnownedEmail: wait,
  });
  const button = await screen.findByRole<HTMLButtonElement>("button", {
    name: "Choose who its asks go to",
  });
  await user.click(button);
  await user.click(await screen.findByRole("menuitem", { name: "Mina" }));
  expect(button.disabled).toBe(true);
  expect(core.unownedEmail).toHaveBeenCalledTimes(1);
  ends[0]!();
  await waitFor(() => expect(button.disabled).toBe(false));
  await waitFor(() => expect(core.unownedEmail).toHaveBeenCalledTimes(2));

  await user.click(screen.getByRole("button", { name: "Delete" }));
  const asked = await screen.findByRole("alertdialog");
  await user.click(within(asked).getByRole("button", { name: "Delete" }));
  expect(ends).toHaveLength(2);
  expect(core.unownedEmail).toHaveBeenCalledTimes(2);
  ends[1]!();
  await waitFor(() => expect(core.unownedEmail).toHaveBeenCalledTimes(3));
});

it("says that it reads until it has read", async () => {
  let end: (left: UnownedEmail[]) => void = () => {};
  draw([], {
    unownedEmail: () =>
      new Promise<UnownedEmail[]>((done) => {
        end = done;
      }),
  });
  expect(screen.getByText("Reading the Inbox")).toBeTruthy();
  end([roa]);
  await screen.findByRole("listitem");
  expect(screen.queryByText("Reading the Inbox")).toBeNull();
});

it("says why nobody could be named", async () => {
  const { user } = draw([roa], {
    answerForEmail: async () => {
      throw Object.assign(new Error("no"), {
        cause: { code: "email.has_responsible" },
      });
    },
  });
  await user.click(
    await screen.findByRole("button", { name: "Choose who its asks go to" }),
  );
  await user.click(await screen.findByRole("menuitem", { name: "Mina" }));
  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t do that: Somebody answers for this email already.",
  );
});

it("deletes all of it once that is confirmed", async () => {
  const { core, user } = draw([roa]);
  await user.click(await screen.findByRole("button", { name: "Delete" }));
  const asked = await screen.findByRole("alertdialog");
  expect(asked.textContent).toContain("Delete all email of 로아 for good?");
  expect(core.deleteUnownedEmail).not.toHaveBeenCalled();
  await user.click(within(asked).getByRole("button", { name: "Delete" }));
  expect(core.deleteUnownedEmail).toHaveBeenCalledWith("seum", "roa");
  await waitFor(() => expect(core.unownedEmail).toHaveBeenCalledTimes(2));
});

it("says that none is left, and why it could not be read", async () => {
  draw([]);
  expect(
    await screen.findByText("No bot’s email is left behind anymore."),
  ).toBeTruthy();
  expect(screen.queryByRole("list")).toBeNull();
  cleanup();
  draw([], {
    unownedEmail: async () => {
      throw new Error("no connection");
    },
  });
  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t read the emails: no connection",
  );
});

it("is in Korean", async () => {
  draw([roa], {}, "ko");
  expect(
    await screen.findByText(
      /물음을 받을 사람을 정할 때까지 아무도 볼 수 없습니다/,
    ),
  ).toBeTruthy();
  expect(
    screen.getByRole("button", { name: "물음을 받을 사람 고르기" }),
  ).toBeTruthy();
  expect(screen.getByRole("listitem").textContent).toContain("스레드 4개");
});
