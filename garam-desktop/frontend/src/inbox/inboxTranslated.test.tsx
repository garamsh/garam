import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { HeldMessage } from "./HeldMessage";
import { WaitingAnswer } from "./WaitingAnswer";
import type { HubCore } from "../core/hub";
import { LanguageProvider } from "../i18n";
import { stubHub } from "../testing/stubHub";
import { stubOrganization } from "../testing/stubOrganization";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const korean = (screen: React.ReactNode) => {
  localStorage.setItem("garam-desktop:language", "ko");
  return render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      {screen}
    </LanguageProvider>,
  );
};

const core = { ...stubHub, ...stubOrganization } as HubCore;
const names = (id: string) => id;

test("a held message is in Korean", () => {
  korean(
    <HeldMessage
      core={core}
      held={{ id: "h1", sender: "ada", recipient: "bo", body: "hi" } as never}
      names={names}
      done={vi.fn()}
      leave={vi.fn()}
    />,
  );

  expect(
    screen.getByText("이 메시지를 허용하는 규칙이 없습니다."),
  ).toBeTruthy();
  expect(screen.getByRole("button", { name: "한 번 허용" })).toBeTruthy();
  expect(
    screen.getByRole("button", { name: "이 둘은 항상 허용" }),
  ).toBeTruthy();
  expect(screen.getByRole("button", { name: "거부" })).toBeTruthy();
  expect(
    screen.getByRole("heading", {
      name: "ada → bo 메시지 승인 대기",
    }),
  ).toBeTruthy();
});

test("a held message's conversation is in Korean", async () => {
  korean(
    <HeldMessage
      core={core}
      held={{ id: "h1", sender: "ada", recipient: "bo", body: "hi" } as never}
      names={names}
      done={vi.fn()}
      leave={vi.fn()}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: "대화" }));

  expect(
    await screen.findByText("ada, bo 사이에는 아직 대화가 없습니다."),
  ).toBeTruthy();
});

test("an application a bot asks to send is answered in Korean", async () => {
  korean(
    <WaitingAnswer
      core={
        {
          ...core,
          ownerAsks: async () => [
            {
              id: "a2",
              bot: "ada",
              question: "Apply to acme for a seat named Painter?",
              choices: ["register", "leave"],
              state: "open",
              choice: "",
              offer: {
                organization: "acme",
                bot: "mira",
                name: "Painter",
                soul: "Paint what is asked.",
              },
              askedAt: "2026-12-13T09:00:00Z",
              answeredAt: "0001-01-01T00:00:00Z",
            },
          ],
        } as unknown as HubCore
      }
      held={{ source: "owner_ask", id: "a2" }}
      answered={() => {}}
    />,
  );

  expect(
    await screen.findByRole("button", { name: "신청 보내기" }),
  ).toBeTruthy();
});
