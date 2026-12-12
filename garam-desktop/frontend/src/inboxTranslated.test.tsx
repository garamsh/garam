import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { HeldMail } from "./HeldMail";
import { type HubCore, ItemState, type Item, Kind, type Process } from "./hub";
import { LanguageProvider } from "./i18n";
import { Inbox } from "./Inbox";
import { ItemForm, ItemView } from "./ItemView";
import { MailForm } from "./MailForm";
import { MailList } from "./MailList";
import { ProcessFlow, ProcessForm, StateBadge } from "./ProcessFlow";
import { Products } from "./Products";
import { productHub, stubHub } from "./stubHub";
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

const process: Process = {
  id: "pr1",
  product: "p1",
  name: "Draft",
  owner: "owner",
  next: null,
};

test("the inbox is in Korean", async () => {
  korean(<Inbox core={core} />);

  expect(await screen.findByRole("combobox", { name: "편지함" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "확인 필요" })).toBeTruthy();
  expect(await screen.findByText("아직 메일이 없습니다.")).toBeTruthy();
});

test("a mail form is in Korean", () => {
  korean(<MailForm label="답장" send={async () => {}} />);

  expect(screen.getByRole("button", { name: "메일 보내기" })).toBeTruthy();
});

test("a mail form's failure is told in Korean", async () => {
  korean(
    <MailForm
      label="답장"
      send={async () => {
        throw new Error("offline");
      }}
    />,
  );
  fireEvent.change(screen.getByRole("textbox", { name: "답장" }), {
    target: { value: "hi" },
  });
  fireEvent.click(screen.getByRole("button", { name: "메일 보내기" }));

  await waitFor(() =>
    expect(screen.getByRole("alert").textContent).toContain(
      "메일을 보내지 못했습니다",
    ),
  );
});

test("a held mail is in Korean", () => {
  korean(
    <HeldMail
      core={core}
      held={{ id: "h1", sender: "ada", recipient: "bo", body: "hi" } as never}
      names={names}
      done={vi.fn()}
      leave={vi.fn()}
    />,
  );

  expect(screen.getByText("이 메일을 허용하는 규칙이 없습니다.")).toBeTruthy();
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

test("the Store is in Korean", async () => {
  korean(<Products org="acme" core={core as never} />);

  expect(await screen.findByRole("heading", { name: "스토어" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "새 제품" })).toBeTruthy();
  expect(await screen.findByText("아직 제품이 없습니다.")).toBeTruthy();
});

test("a process flow is in Korean", () => {
  const item = {
    id: "i1",
    product: "p1",
    process: "pr1",
    title: "Brief",
    state: ItemState.StateOpen,
  } as Item;
  korean(
    <ProcessFlow
      processes={[process]}
      items={[item]}
      names={names}
      openItem={vi.fn()}
      newItem={vi.fn()}
      change={vi.fn()}
      remove={vi.fn()}
    />,
  );

  expect(screen.getByRole("list", { name: "흐름" })).toBeTruthy();
  expect(screen.getByRole("listitem", { name: "1단계" })).toBeTruthy();
  expect(screen.getByText("마지막")).toBeTruthy();
  expect(screen.getByText("진행 중")).toBeTruthy();
  expect(screen.getByRole("button", { name: "Draft 삭제" })).toBeTruthy();
});

test("the process and item forms are in Korean", () => {
  korean(
    <>
      <ProcessForm core={core} product="p1" processes={[]} done={vi.fn()} />
      <ItemForm core={core} process={process} done={vi.fn()} />
    </>,
  );

  expect(screen.getByRole("heading", { name: "새 프로세스" })).toBeTruthy();
  expect(screen.getByRole("heading", { name: "Draft에 새 항목" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "항목 만들기" })).toBeTruthy();
});

test("an item's page is in Korean", async () => {
  const hub = productHub([
    {
      id: "owner",
      kind: Kind.KindPerson,
      name: "Sam",
      role: "",
      look: "",
    },
  ]);
  const made = await hub.createProduct({ name: "Site", manager: "owner" });
  const first = await hub.addProcess(made.id, {
    name: "Draft",
    owner: "owner",
    next: [],
  });
  const item = await hub.createItem({
    product: made.id,
    process: first.id,
    title: "Brief",
    content: "",
  });
  korean(
    <ItemView
      core={hub}
      id={item.id}
      names={names}
      open={vi.fn()}
      back={vi.fn()}
    />,
  );

  expect(await screen.findByRole("button", { name: "변경" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "끝내기" })).toBeTruthy();
  expect(screen.getByText("이동 기록")).toBeTruthy();
  expect(screen.getByText("Site의 Draft")).toBeTruthy();
});

test("an item's state is in Korean", () => {
  korean(<StateBadge state={ItemState.StateDone} />);

  expect(screen.getByText("완료")).toBeTruthy();
});

test("a held mail's conversation is in Korean", async () => {
  korean(
    <HeldMail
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

test("a mail list is in Korean", () => {
  korean(<MailList label="메일" mails={[mail("m1")]} names={names} />);

  expect(screen.getByText("읽지 않음")).toBeTruthy();
});

test("a mail's date shows the 24-hour clock in Korean and English", () => {
  korean(<MailList label="메일" mails={[mail("m1")]} names={names} />);
  const korean24 = document.querySelector("time")?.textContent ?? "";
  cleanup();
  localStorage.setItem("garam-desktop:language", "en");
  render(
    <LanguageProvider
      core={{ language: async () => "en", setLanguage: async () => "en" }}
    >
      <MailList label="Mail" mails={[mail("m1")]} names={names} />
    </LanguageProvider>,
  );
  const english24 = document.querySelector("time")?.textContent ?? "";

  expect(korean24).not.toMatch(/오전|오후/);
  expect(english24).not.toMatch(/AM|PM/);
  const at = new Date("2026-12-11T15:30:00Z");
  const hour = String(at.getHours()).padStart(2, "0");
  expect(korean24).toContain(`${at.getHours()}시 30분`);
  expect(english24).toContain(`${hour}:30`);
});
