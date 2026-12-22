import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Standing } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
import { HeldMessage } from "./HeldMessage";
import type { HubCore } from "./hub";
import { LanguageProvider } from "./i18n";
import { Inbox } from "./Inbox";
import type { OrgMail } from "./orgMail";
import { Compose, InboxThread } from "./InboxThread";
import { stubHub } from "./stubHub";
import { stubOrganization } from "./stubOrganization";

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

test("the inbox is in Korean", async () => {
  korean(<Inbox core={core} />);

  expect(await screen.findByRole("tab", { name: "메시지" })).toBeTruthy();
  expect(screen.getByRole("tab", { name: "알림" })).toBeTruthy();
  expect(await screen.findByText("아직 메시지가 없습니다.")).toBeTruthy();
  // With nothing to choose, the pane beside the list stays blank.
  expect(screen.queryByText("메시지를 고르세요")).toBeNull();
});

test("a message being written and its failure are in Korean", async () => {
  korean(
    <Compose
      label="답장"
      send={async () => {
        throw new Error("offline");
      }}
    />,
  );
  fireEvent.change(screen.getByRole("textbox", { name: "답장" }), {
    target: { value: "hi" },
  });
  fireEvent.click(screen.getByRole("button", { name: "보내기" }));

  await waitFor(() =>
    expect(screen.getByRole("alert").textContent).toContain(
      "메시지를 보내지 못했습니다",
    ),
  );
});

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
      name: "ada이(가) bo에게 메시지를 보내려 합니다",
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
    await screen.findByText("ada와(과) bo은(는) 아직 대화한 적이 없습니다."),
  ).toBeTruthy();
});

const mail = (id: string) =>
  ({
    id,
    sender: "ada",
    recipient: "owner",
    body: "hi",
    read: false,
    sentAt: "2026-12-11T15:30:00Z",
  }) as never;

const thread = (
  <InboxThread
    other={{ id: "ada", name: "Ada", bot: true, who: "" }}
    head={null}
    mails={[mail("m1")]}
    reader="owner"
    organizationsOf={() => []}
    reply={async () => {}}
  />
);

test("a thread is in Korean", () => {
  korean(thread);

  expect(screen.queryByText("나중에 확인")).toBeNull();
  expect(screen.getByRole("textbox", { name: "Ada에게 답장" })).toBeTruthy();
  expect(screen.getByText(/^Ada은\(는\) 다음에 일할 때 읽습니다/)).toBeTruthy();
});

test("a message's date shows the 24-hour clock in Korean and English", () => {
  korean(thread);
  const korean24 = document.querySelector("time")?.getAttribute("title") ?? "";
  cleanup();
  localStorage.setItem("garam-desktop:language", "en");
  render(
    <LanguageProvider
      core={{ language: async () => "en", setLanguage: async () => "en" }}
    >
      {thread}
    </LanguageProvider>,
  );
  const english24 = document.querySelector("time")?.getAttribute("title") ?? "";

  expect(korean24).not.toMatch(/오전|오후/);
  expect(english24).not.toMatch(/AM|PM/);
  const at = new Date("2026-12-11T15:30:00Z");
  const hour = String(at.getHours()).padStart(2, "0");
  expect(korean24).toContain(`${at.getHours()}시 30분`);
  expect(english24).toContain(`${hour}:30`);
});

test("a choice a bot asks is in Korean", async () => {
  korean(
    <Inbox
      core={
        {
          ...core,
          ownerAsks: async () => [
            {
              id: "a1",
              bot: "ada",
              task: "",
              question: "빌드가 두 번 실패했습니다.",
              choices: ["retry", "leave", "reply"],
              state: "open",
              choice: "",
              askedAt: "2026-12-13T09:00:00Z",
              answeredAt: "0001-01-01T00:00:00Z",
            },
          ],
        } as unknown as HubCore
      }
      openChat={() => {}}
    />,
  );
  fireEvent.click(await screen.findByRole("tab", { name: /알림/ }));
  fireEvent.click(await screen.findByRole("button", { name: /빌드가 두 번/ }));

  expect(screen.getByText("ada이(가) 묻습니다")).toBeTruthy();
  for (const word of ["다시 시도", "그대로 두기", "채팅으로 답하기"]) {
    expect(screen.getByRole("button", { name: word })).toBeTruthy();
  }
});

test("an organization's mail is in Korean", async () => {
  korean(
    <Inbox
      core={core}
      orgMail={async () => ({
        mail: [
          {
            id: "om1",
            organization: "acme",
            organizationName: "Acme",
            senderName: "Sam",
            subject: "휴무 안내",
            body: "금요일은 쉽니다.",
            sentAt: new Date("2026-12-13T09:00:00Z"),
          } as unknown as OrgMail,
        ],
      })}
    />,
  );
  fireEvent.click(await screen.findByRole("tab", { name: "알림" }));
  fireEvent.click(await screen.findByRole("button", { name: /휴무 안내/ }));

  expect(
    await screen.findByRole("heading", { name: "휴무 안내" }),
  ).toBeTruthy();
  const opened = within(screen.getByRole("region", { name: "열린 항목" }));
  expect(opened.getByText("Sam")).toBeTruthy();
  expect(opened.getByText("Acme")).toBeTruthy();
  expect(screen.getByText("조직 메일")).toBeTruthy();
  expect(screen.getByText(/답장할 수 없습니다/)).toBeTruthy();
});

test("an application a bot asks to send is in Korean in the list and opened", async () => {
  korean(
    <Inbox
      core={
        {
          ...core,
          ownerAsks: async () => [
            {
              id: "a2",
              bot: "ada",
              task: "",
              question:
                "Apply to register mira with acme as Painter? The organization reads this SOUL, and nothing else of the bot.",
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
      openChat={() => {}}
    />,
  );
  fireEvent.click(await screen.findByRole("tab", { name: /알림/ }));
  const line = await screen.findByRole("button", {
    name: /mira을\(를\) Painter\(이\)라는 이름으로 acme에 등록 신청/,
  });
  expect(line.textContent).not.toContain("Apply to register");
  fireEvent.click(line);

  expect(screen.getByRole("button", { name: "신청 보내기" })).toBeTruthy();
});

test("a row says why it came and marks an unverified sender in Korean", async () => {
  korean(
    <Inbox
      core={{
        ...core,
        exchanged: async () => [
          {
            ...(mail("m1") as object),
            standing: Standing.StandingUnknown,
          } as never,
        ],
      }}
    />,
  );

  const row = await screen.findByRole("button", { name: /메시지 보기/ });
  expect(within(row).getByText("확인 안 됨")).toBeTruthy();
  expect(within(row).getByText("메시지")).toBeTruthy();
});
