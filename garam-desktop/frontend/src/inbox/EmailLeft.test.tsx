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

const person = (id: string, name: string, since = "2026-03-02T01:00:00Z") => ({
  grn: `grn:root/iam/user/${id}`,
  name,
  you: false,
  since,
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
      person("mina", "Mina"),
      { ...person("", "Sales"), grn: "grn:seum/iam/group/sales" },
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

// Picks a person of the one row, which asks before anything is done.
async function pick(user: ReturnType<typeof userEvent.setup>, name: RegExp) {
  await user.click(
    await screen.findByRole("button", { name: "Choose who its asks go to" }),
  );
  await user.click(await screen.findByRole("menuitem", { name }));
  return within(await screen.findByRole("alertdialog"));
}

it("names a person whom its asks go to, and no team, once that is confirmed", async () => {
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
  const asked = await screen.findByRole("alertdialog");
  expect(asked.textContent).toContain(
    "Choose Mina?Mina can then read all past email of 로아. You may not be able to change this later.",
  );
  expect(core.answerForEmail).not.toHaveBeenCalled();
  await user.click(within(asked).getByRole("button", { name: "Choose" }));
  expect(core.answerForEmail).toHaveBeenCalledWith(
    "seum",
    "roa",
    "grn:root/iam/user/mina",
  );
  await waitFor(() => expect(core.unownedEmail).toHaveBeenCalledTimes(2));
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
});

it("gives nobody the email where the choice is taken back", async () => {
  const { core, user } = draw([roa]);
  const asked = await pick(user, /Mina/);
  await user.click(asked.getByRole("button", { name: "Cancel" }));
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
  expect(core.answerForEmail).not.toHaveBeenCalled();
});

it("tells people of one name, and of none, apart by when they joined", async () => {
  const { core, user } = draw([roa], {
    emailReaders: async () => [
      person("m1", "Mina", "2026-03-02T01:00:00Z"),
      person("m2", "Mina", "2026-11-20T01:00:00Z"),
      person("n1", "", "2026-05-04T01:00:00Z"),
      person("jin", "Jin"),
    ],
  });
  await user.click(
    await screen.findByRole("button", { name: "Choose who its asks go to" }),
  );
  await screen.findByRole("menuitem", { name: "Jin" });
  const shown = screen.getAllByRole("menuitem").map((one) => one.textContent);
  expect(shown[0]).toMatch(/^Minajoined .*2026/);
  expect(shown[1]).toMatch(/^Minajoined .*2026/);
  expect(shown[0]).not.toBe(shown[1]);
  expect(shown[2]).toMatch(/^Someone unnamedjoined /);
  expect(shown[3]).toBe("Jin");
  await user.click(screen.getAllByRole("menuitem")[1]!);
  const asked = await screen.findByRole("alertdialog");
  expect(asked.textContent).toContain(
    `Choose ${shown[1]!.replace(/^Mina/, "Mina (")})?`,
  );
  await user.click(within(asked).getByRole("button", { name: "Choose" }));
  expect(core.answerForEmail).toHaveBeenCalledWith(
    "seum",
    "roa",
    "grn:root/iam/user/m2",
  );
});

it("does one thing at a time, and reads again only once it is done", async () => {
  const ends: (() => void)[] = [];
  const wait = () => new Promise<void>((done) => ends.push(done));
  const { core, user } = draw([roa], {
    answerForEmail: wait,
    deleteUnownedEmail: wait,
  });
  const asked = await pick(user, /Mina/);
  await user.click(asked.getByRole("button", { name: "Choose" }));
  for (const one of asked.getAllByRole<HTMLButtonElement>("button"))
    expect(one.disabled).toBe(true);
  expect(core.unownedEmail).toHaveBeenCalledTimes(1);
  ends[0]!();
  await waitFor(() => expect(core.unownedEmail).toHaveBeenCalledTimes(2));
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());

  await user.click(screen.getByRole("button", { name: "Delete" }));
  const second = await screen.findByRole("alertdialog");
  await user.click(within(second).getByRole("button", { name: "Delete" }));
  expect(ends).toHaveLength(2);
  expect(core.unownedEmail).toHaveBeenCalledTimes(2);
  ends[1]!();
  await waitFor(() => expect(core.unownedEmail).toHaveBeenCalledTimes(3));
});

it("says how many threads are left only where garam does", async () => {
  draw([{ ...roa, threads: null }]);
  expect((await screen.findByRole("listitem")).textContent).not.toMatch(
    /thread/,
  );
});

it("offers the people again where they were not read at first", async () => {
  let down = true;
  const { user } = draw([roa], {
    emailReaders: async () => {
      if (down) throw new Error("no connection");
      return [person("mina", "Mina")];
    },
  });
  const button = await screen.findByRole("button", {
    name: "Choose who its asks go to",
  });
  await user.click(button);
  expect(
    await screen.findByText(/Couldn’t read who may be chosen/),
  ).toBeTruthy();
  down = false;
  await user.keyboard("{Escape}");
  await user.click(button);
  await screen.findByRole("menuitem", { name: "Mina" });
  expect(screen.queryByText(/Couldn’t read who may be chosen/)).toBeNull();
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

it.each([
  [
    "email.has_responsible",
    "Who answers for it may be suspended. Lift the suspension, or end the bot’s registration, and then choose.",
  ],
  [
    "email.answer_unknown",
    "The connection was lost, so it isn’t known whether that was done. Read it again before you answer.",
  ],
])("says of %s what may be done, and reads again", async (code, words) => {
  const { core, user } = draw([roa], {
    answerForEmail: async () => {
      throw Object.assign(new Error("no"), { cause: { code } });
    },
  });
  const asked = await pick(user, /Mina/);
  await user.click(asked.getByRole("button", { name: "Choose" }));
  expect((await asked.findByRole("alert")).textContent).toBe(words);
  await waitFor(() => expect(core.unownedEmail).toHaveBeenCalledTimes(2));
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
