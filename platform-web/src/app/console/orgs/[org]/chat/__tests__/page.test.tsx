import { screen, within } from "@testing-library/react";
import { HttpResponse, http, type JsonBodyType } from "msw";
import { describe, expect, it, vi } from "vitest";

import ChatPage from "@/app/console/orgs/[org]/chat/page";
import { renderServerComponent } from "@/testing/render";
import { API_URL } from "@/testing/mocks/handlers";
import { server } from "@/testing/setup";

const language = vi.hoisted(() => ({ value: "en" as "en" | "ko" }));
vi.mock("@/lib/locale-server", () => ({
  readLocale: async () => language.value,
}));
vi.mock("next/navigation", () => ({
  notFound: () => {
    throw new Error("NEXT_NOT_FOUND");
  },
  redirect: (url: string) => {
    throw new Error(`NEXT_REDIRECT:${url}`);
  },
  useRouter: () => ({ refresh: () => {} }),
}));

const ALICE = "grn:root/iam/user/alice";
const BOT = "grn:acme/iam/registered-bot/helper";
const ENG = "grn:acme/iam/group/eng";

const message = (
  id: string,
  sender: string,
  recipient: string,
  body: string,
) => ({
  id,
  kind: "chat",
  sender,
  recipient,
  toGroup: recipient === ENG,
  body,
  sentAt: "2026-12-13T09:00:00Z",
});

const denied = () =>
  HttpResponse.json(
    { kind: "permission_denied", message: "no" },
    { status: 403 },
  );

/** The chat reads of one organization; the registered bots are none. */
function answer(
  chat: JsonBodyType | "denied",
  thread?: JsonBodyType | "denied",
) {
  server.use(
    http.get(`${API_URL}/orgs/acme/chat`, () =>
      chat === "denied" ? denied() : HttpResponse.json(chat),
    ),
    http.get(`${API_URL}/orgs/acme/chat/messages`, () =>
      thread === "denied"
        ? denied()
        : HttpResponse.json(thread ?? { messages: [] }),
    ),
    http.get(`${API_URL}/orgs/acme/registered-bots`, () =>
      HttpResponse.json({ bots: [] }),
    ),
  );
}

const render = (withGrn?: string) =>
  renderServerComponent(
    ChatPage({
      params: Promise.resolve({ org: "acme" }),
      searchParams: Promise.resolve({ with: withGrn }),
    }),
  );

describe("the organization's Chat", () => {
  it("tells a first visitor where to begin", async () => {
    language.value = "en";
    answer({ conversations: [], unread: 0 });
    await render();

    expect(screen.getByRole("heading", { name: "Chat" })).toBeInTheDocument();
    expect(
      screen.getByText("No chat yet. Start one with New chat."),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Choose a chat from the list."),
    ).toBeInTheDocument();
  });

  it("lists groups and direct chats with an unread count on each", async () => {
    answer({
      conversations: [
        {
          with: ENG,
          group: true,
          last: message("1", BOT, ENG, "build is green"),
          unread: 2,
        },
        {
          with: BOT,
          group: false,
          last: message("2", BOT, ALICE, "done"),
          unread: 0,
        },
      ],
      unread: 2,
    });
    await render();

    const list = screen.getByRole("navigation", { name: "Chat list" });
    const group = within(list).getByRole("link", { name: /Engineering|eng/ });
    expect(group).toHaveAttribute(
      "href",
      `/console/orgs/acme/chat?with=${encodeURIComponent(ENG)}`,
    );
    expect(within(group).getByLabelText("2 unread")).toHaveTextContent("2");
    expect(within(list).getByText("Groups")).toBeInTheDocument();
    expect(within(list).getByText("Direct")).toBeInTheDocument();
    expect(
      within(list).getByRole("link", { name: /helper/ }),
    ).toBeInTheDocument();
  });

  it("opens a conversation with its messages and a place to write", async () => {
    answer(
      {
        conversations: [
          {
            with: BOT,
            group: false,
            last: message("2", BOT, ALICE, "done"),
            unread: 1,
          },
        ],
        unread: 1,
      },
      {
        messages: [
          message("1", ALICE, BOT, "please build"),
          message("2", BOT, ALICE, "done"),
        ],
      },
    );
    await render(BOT);

    const thread = screen.getByRole("region", { name: "Messages" });
    expect(within(thread).getByText("please build")).toBeInTheDocument();
    expect(within(thread).getByText("done")).toBeInTheDocument();
    expect(within(thread).getByText("You")).toBeInTheDocument();
    expect(
      within(thread).getByRole("textbox", { name: /helper/ }),
    ).toBeInTheDocument();
    expect(
      within(thread).getByRole("button", { name: "Send" }),
    ).toBeInTheDocument();
  });

  it("says a conversation with nothing said yet", async () => {
    answer({ conversations: [], unread: 0 }, { messages: [] });
    await render(BOT);

    expect(screen.getByText("No message yet.")).toBeInTheDocument();
  });

  it("says a refused read, never an empty chat", async () => {
    answer("denied");
    await render();

    expect(
      screen.getByText("You can't view this organization's chat"),
    ).toBeInTheDocument();
    expect(
      screen.queryByText("No chat yet. Start one with New chat."),
    ).toBeNull();
  });

  it("says a conversation that was refused apart from the list", async () => {
    answer({ conversations: [], unread: 0 }, "denied");
    await render(BOT);

    expect(
      screen.getByText("You can't view this organization's chat"),
    ).toBeInTheDocument();
  });

  it("says an unanswered read as unreachable", async () => {
    server.use(
      http.get(`${API_URL}/orgs/acme/chat`, () => HttpResponse.error()),
      http.get(`${API_URL}/orgs/acme/registered-bots`, () =>
        HttpResponse.json({ bots: [] }),
      ),
    );
    await render();

    expect(
      screen.queryByText("No chat yet. Start one with New chat."),
    ).toBeNull();
    expect(screen.getByRole("alert")).toBeInTheDocument();
  });

  it("speaks Korean when the request does", async () => {
    language.value = "ko";
    answer({ conversations: [], unread: 0 });
    await render();

    expect(screen.getByRole("heading", { name: "채팅" })).toBeInTheDocument();
    expect(screen.getByText("목록에서 채팅을 선택하세요.")).toBeInTheDocument();
    language.value = "en";
  });
});
