// @vitest-environment jsdom
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";

import { BotSettings } from "./BotSettings";
import type { BotEmail, BotEmailChange } from "../core/botEmail";
import type { Bot, Core } from "../core/place";
import { RegistrationState } from "../core/registeredBots";
import { LanguageProvider } from "../i18n";
import { emailOf } from "../testing/stubBotEmail";
import { stubCore } from "../testing/stubCore";
import { registrationOf } from "../testing/stubRegisteredBots";

afterEach(() => {
  cleanup();
  localStorage.clear();
});
Element.prototype.hasPointerCapture = () => false;
Element.prototype.scrollIntoView = () => {};

const address = "painter@agents.seum.kr";
const on = (over: Partial<BotEmail> = {}) =>
  emailOf({ on: true, addresses: [address], version: 3, ...over });

// The settings of the bot of a registration, whose server keeps what is
// set.
const draw = async (
  email: BotEmail,
  over: Partial<Core> = {},
  language: "en" | "ko" = "en",
) => {
  localStorage.setItem("garam-desktop:language", language);
  const set = vi.fn(
    async (_org: string, _bot: string, change: BotEmailChange) => ({
      ...email,
      on: change.on,
      value: change.value,
      version: change.version + 1,
      addresses: change.name
        ? [`${change.name}@agents.seum.kr`]
        : email.addresses,
      readers:
        change.readers?.map((grn) => ({
          grn,
          name: grn,
          you: false,
          since: null,
        })) ?? [],
    }),
  );
  const core = stubCore({
    registrations: async () => [
      registrationOf({ bot: "ada", state: RegistrationState.StateActive }),
    ],
    botEmail: async () => email,
    setBotEmail: set,
    ...over,
  });
  render(
    <LanguageProvider
      core={{
        language: async () => language,
        setLanguage: async () => language,
      }}
    >
      <BotSettings
        core={core}
        bot={{ name: "ada", activity: {} } as Bot}
        called="Ada"
        now={0}
        changed={() => {}}
        restart={() => {}}
        remove={() => {}}
      />
    </LanguageProvider>,
  );
  const user = userEvent.setup();
  return { set, user };
};

const open = async (
  user: ReturnType<typeof userEvent.setup>,
  title = "Email",
) => await user.click(await screen.findByRole("button", { name: title }));

test("chooses an address as email is turned on", async () => {
  const { set, user } = await draw(emailOf());
  await open(user);

  const toggle = screen.getByRole("switch", { name: "Use email" });
  expect((toggle as HTMLInputElement).checked).toBe(false);
  expect(screen.queryByLabelText("Domain")).toBeNull();
  await user.click(toggle);

  const name = screen.getByLabelText("Name before the @");
  expect((name as HTMLInputElement).value).toBe("painter");
  expect((screen.getByLabelText("Sending") as HTMLSelectElement).value).toBe(
    "allow",
  );
  await user.clear(name);
  await user.type(name, "pa..int");
  expect(screen.getByRole("alert").textContent).toMatch(/up to 40/);
  expect(
    (screen.getByRole("button", { name: "Turn on" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
  await user.clear(name);
  await user.type(name, "art");
  await user.selectOptions(screen.getByLabelText("Sending"), "Always ask");
  expect(set).not.toHaveBeenCalled();
  await user.click(screen.getByRole("button", { name: "Turn on" }));

  await screen.findByText("art@agents.seum.kr");
  expect(set.mock.calls).toEqual([
    [
      "o1",
      "painter",
      {
        on: true,
        value: "ask",
        version: 0,
        name: "art",
        domain: "d1",
        readers: [],
      },
    ],
  ]);
});

test("turns an address the bot has on and off at once", async () => {
  const { set, user } = await draw(on());
  await open(user);
  const toggle = screen.getByRole("switch", { name: "Use email" });

  await user.click(toggle);
  await waitFor(() => expect(screen.queryByText(address)).toBeNull());
  await user.click(toggle);
  await screen.findByText(address);
  expect(set.mock.calls.map(([, , c]) => [c.on, c.version, c.name])).toEqual([
    [false, 3, ""],
    [true, 4, ""],
  ]);
});

test("sets whether a send asks, and who else reads it", async () => {
  const { set, user } = await draw(on(), {
    emailReaders: async () => [
      {
        grn: "grn:root/iam/user/seoyeon",
        name: "박서연",
        you: true,
        since: null,
      },
      {
        grn: "grn:acme/iam/group/sales",
        name: "Sales",
        you: false,
        since: null,
      },
      { grn: "grn:root/iam/user/jun", name: "Jun", you: false, since: null },
    ],
  });
  await open(user);

  expect(screen.getByText("Only you can read it")).toBeTruthy();
  expect(screen.getByText(/always asks before it writes/)).toBeTruthy();
  await user.selectOptions(screen.getByLabelText("Sending"), "Always ask");
  await user.click(screen.getByRole("button", { name: "Add" }));
  // Who answers reads it already.
  await screen.findByRole("menuitem", { name: "Jun" });
  expect(screen.queryByRole("menuitem", { name: "박서연" })).toBeNull();
  await user.click(screen.getByRole("menuitem", { name: "Sales" }));
  const list = await screen.findByRole("list", {
    name: "Who else can read this mail",
  });
  expect(within(list).getAllByRole("listitem")).toHaveLength(1);
  expect(screen.queryByText("Only you can read it")).toBeNull();
  await user.click(screen.getByRole("button", { name: /^Remove / }));
  await screen.findByText("Only you can read it");

  expect(set.mock.calls.map(([, , c]) => [c.value, c.readers])).toEqual([
    ["ask", []],
    ["ask", ["grn:acme/iam/group/sales"]],
    ["ask", []],
  ]);
});

test("says why a name or a change is refused", async () => {
  const refuse = (code: string) =>
    Object.assign(new Error("the server's own words"), { cause: { code } });
  let code = "email.address_used";
  let email = emailOf();
  const { user } = await draw(email, {
    botEmail: async () => email,
    setBotEmail: async () => {
      throw refuse(code);
    },
  });
  await open(user);
  await user.click(screen.getByRole("switch", { name: "Use email" }));
  await user.click(screen.getByRole("button", { name: "Turn on" }));
  expect((await screen.findByRole("alert")).textContent).toBe(
    "This name has been used already. Choose another.",
  );

  // What somebody else set meanwhile is shown.
  code = "email.settings_changed";
  email = on({ addresses: ["other@agents.seum.kr"] });
  await user.click(screen.getByRole("button", { name: "Turn on" }));
  await screen.findByText("other@agents.seum.kr");
  expect(screen.getByRole("alert").textContent).toMatch(/Somebody else/);
});

test("says that email stopped", async () => {
  const { user } = await draw(on({ domains: [], available: false }));
  await open(user);
  expect(screen.getByRole("status").textContent).toMatch(/Email has stopped/);
  cleanup();

  const other = await draw(on({ sendingStopped: true }));
  await open(other.user);
  expect(screen.getByRole("status").textContent).toMatch(/Email has stopped/);
  cleanup();

  const works = await draw(on());
  await open(works.user);
  expect(screen.queryByRole("status")).toBeNull();
});

test("asks an administrator for a domain where there is none", async () => {
  const askForEmailDomain = vi.fn(async () => true);
  const { user } = await draw(
    emailOf({ available: false, domains: [] }),
    { askForEmailDomain },
    "ko",
  );
  await open(user, "메일");
  expect(screen.queryByRole("switch", { name: "메일 쓰기" })).toBeNull();
  expect(
    screen.getByText("관리자가 회사 도메인을 연결하면 켤 수 있습니다."),
  ).toBeTruthy();
  await user.click(screen.getByRole("button", { name: "관리자에게 부탁" }));
  await screen.findByText("부탁했습니다");
  expect(askForEmailDomain).toHaveBeenCalledWith("o1");
  expect(screen.queryByRole("button", { name: "관리자에게 부탁" })).toBeNull();
});

test("offers no request a server does not know", async () => {
  const { user } = await draw(emailOf({ available: false, domains: [] }), {
    askForEmailDomain: async () => false,
  });
  await open(user);
  const ask = screen.getByRole("button", { name: "Ask an administrator" });
  await user.click(ask);
  await waitFor(() => expect(ask.isConnected).toBe(false));
  expect(screen.queryByText("Asked")).toBeNull();
});

test("shows what is set to a person who may not change it", async () => {
  const { user } = await draw(
    on({
      mayConfigure: false,
      value: "ask",
      domains: [],
      responsible: { grn: "g", name: "Seoyeon Park", you: false, since: null },
    }),
  );
  await open(user);
  expect(screen.getByText(address)).toBeTruthy();
  expect(screen.getByText("Sending: Always ask")).toBeTruthy();
  expect(screen.getByText("Only Seoyeon Park can read it")).toBeTruthy();
  expect(screen.queryByRole("status")).toBeNull();
  expect(screen.queryByRole("switch", { name: "Use email" })).toBeNull();
  expect(screen.queryByLabelText("Sending")).toBeNull();
  expect(screen.queryByRole("button", { name: "Add" })).toBeNull();
  expect(
    screen.getByRole("button", { name: "Ask an administrator" }),
  ).toBeTruthy();
});

test("has no line for a personal bot or a server with no email", async () => {
  const botEmail = vi.fn(async () => on());
  await draw(on(), {
    botEmail,
    registrations: async () => [
      registrationOf({ bot: "ada", state: RegistrationState.StateEnded }),
      registrationOf({ bot: "eve", state: RegistrationState.StateActive }),
    ],
  });
  await screen.findByRole("button", { name: "Connectors" });
  expect(botEmail).not.toHaveBeenCalled();
  expect(screen.queryByRole("button", { name: "Email" })).toBeNull();
  cleanup();

  const unknown = vi.fn(async () => emailOf({ known: false }));
  await draw(on(), { botEmail: unknown });
  await waitFor(() => expect(unknown).toHaveBeenCalledWith("o1", "painter"));
  await unknown.mock.results[0]?.value;
  expect(screen.queryByRole("button", { name: "Email" })).toBeNull();
  cleanup();

  // One that did not answer says so.
  const { user } = await draw(on(), {
    botEmail: async () => {
      throw new Error("down");
    },
  });
  await open(user);
  expect(screen.getByRole("alert").textContent).toMatch(/down/);
});
