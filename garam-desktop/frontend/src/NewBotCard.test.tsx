import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { stubLocalStorage } from "@garam/design/testing/storage";

import { LanguageProvider } from "./i18n";
import { NewBotCard } from "./NewBotCard";
import { type Core, ListingState, LoginState } from "./place";
import { PlaceStateContext } from "./PlaceState";
import { stubCore } from "./stubCore";
import { catalog } from "./stubSettings";

stubLocalStorage();

afterEach(() => {
  cleanup();
  localStorage.clear();
});

test("words the worker model in Korean where the account speaks it", async () => {
  const core = stubCore({
    login: async () => ({
      state: LoginState.LoginRead,
      detail: "",
      login: { harness: "claude-code", state: "loggedIn", account: "a@b.c" },
    }),
  });
  const language = {
    language: vi.fn(async () => "ko"),
    setLanguage: vi.fn(async (kept: string) => kept),
  };
  render(
    <LanguageProvider core={language as never}>
      <NewBotCard core={core} created={() => {}} cancel={() => {}} />
    </LanguageProvider>,
  );

  expect(
    await screen.findByRole("heading", { level: 1, name: "새 봇" }),
  ).toBeDefined();
  for (const label of [
    "이름",
    "무엇을 위한 봇인가요?",
    "더 알려 줄 내용이 있나요? (선택)",
  ]) {
    expect(screen.getByLabelText(label)).toBeDefined();
  }
  expect(screen.getByRole("button", { name: "봇 만들기" })).toBeDefined();
  expect(screen.getByRole("button", { name: "취소" })).toBeDefined();

  fireEvent.click(screen.getByRole("button", { name: "추가 설정" }));

  expect(await screen.findByRole("combobox", { name: "모델" })).toBeDefined();
  expect(
    screen.getByRole("option", { name: "Claude Code 기본값" }),
  ).toBeDefined();
  expect(screen.getByLabelText("접속할 수 있는 다른 사이트")).toBeDefined();
  expect(
    screen.getByLabelText("작업 사이에도 파일과 기억을 유지합니다"),
  ).toBeDefined();
  const worker = screen.getByRole("combobox", { name: "작업에 쓸 모델" });
  expect(worker).toBeDefined();
  expect(
    screen.getByRole("option", { name: "봇의 모델과 같게 합니다" }),
  ).toBeDefined();
});

// A card on a PC whose only engine is Codex, in the language given.
function codexCard(core: Core, language = "en") {
  const languages = {
    language: vi.fn(async () => language),
    setLanguage: vi.fn(async (kept: string) => kept),
  };
  render(
    <LanguageProvider core={languages as never}>
      <NewBotCard core={core} created={() => {}} cancel={() => {}} />
    </LanguageProvider>,
  );
}

const codexOnly = async () => catalog.filter((each) => each.id === "codex");

test("says the bot runs on this PC's own Codex login, with nothing to hand over", async () => {
  codexCard(stubCore({ engines: codexOnly }));

  expect(
    await screen.findByText(
      "This bot uses this PC’s own Codex login, as you use it yourself. If you have not signed in yet, run “codex login” on this PC.",
    ),
  ).toBeDefined();
  expect(screen.queryByText(/engine-login/)).toBeNull();
  expect(screen.queryByRole("button", { name: /login$/ })).toBeNull();
});

test("says the same in Korean", async () => {
  codexCard(stubCore({ engines: codexOnly }), "ko");
  expect(
    await screen.findByText(
      "이 봇은 직접 쓰실 때와 같은 이 PC의 Codex 로그인을 씁니다. 아직 로그인하지 않았다면 이 PC에서 “codex login”를 실행하세요.",
    ),
  ).toBeDefined();
});

// The card in English over core, with the window's place state.
function card(core: Core, place?: ListingState, cancel?: () => void) {
  render(
    <PlaceStateContext.Provider value={place}>
      <NewBotCard core={core} created={() => {}} cancel={cancel} />
    </PlaceStateContext.Provider>,
  );
}

test("says beside a Create that is off why it is off", async () => {
  card(
    stubCore({
      login: async () => ({
        state: LoginState.LoginRead,
        detail: "",
        login: { harness: "claude-code", state: "missing" },
      }),
    }),
    ListingState.ListingRead,
  );
  const create = await screen.findByRole("button", { name: "Create bot" });

  expect(create.hasAttribute("disabled")).toBe(true);
  expect(
    screen.getByText("Give it a name and say what it is for."),
  ).toBeDefined();

  fireEvent.change(screen.getByLabelText("Name"), {
    target: { value: "Ada" },
  });
  fireEvent.change(screen.getByLabelText("What is it for?"), {
    target: { value: "Keeps my week" },
  });

  expect(
    await screen.findByText("Sign in to Claude above first."),
  ).toBeDefined();
  expect(create.hasAttribute("disabled")).toBe(true);
});

test("says the service must run first, where it does not", async () => {
  card(stubCore(), ListingState.ListingDown);

  expect(
    await screen.findByText("Turn the bot service back on first, from Bots."),
  ).toBeDefined();
});

// The control: with every field filled, a login and the service
// running, nothing is said and Create is on.
test("says nothing beside a Create that is on", async () => {
  card(stubCore(), ListingState.ListingRead);
  fireEvent.change(await screen.findByLabelText("Name"), {
    target: { value: "Ada" },
  });
  fireEvent.change(screen.getByLabelText("What is it for?"), {
    target: { value: "Keeps my week" },
  });

  await waitFor(() =>
    expect(
      screen
        .getByRole("button", { name: "Create bot" })
        .hasAttribute("disabled"),
    ).toBe(false),
  );
  expect(screen.queryByText(/first|Give it a name/)).toBeNull();
});

test("keeps what was written while another screen is shown, until cancelled", async () => {
  const cancel = vi.fn();
  card(stubCore(), ListingState.ListingRead, cancel);
  fireEvent.change(await screen.findByLabelText("Name"), {
    target: { value: "Ada" },
  });
  cleanup();

  card(stubCore(), ListingState.ListingRead, cancel);
  expect(
    ((await screen.findByLabelText("Name")) as HTMLInputElement).value,
  ).toBe("Ada");
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  cleanup();

  card(stubCore(), ListingState.ListingRead, cancel);
  expect(
    ((await screen.findByLabelText("Name")) as HTMLInputElement).value,
  ).toBe("");
});
