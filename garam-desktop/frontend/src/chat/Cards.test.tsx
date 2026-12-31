import {
  act,
  cleanup,
  fireEvent,
  render,
  renderHook,
  screen,
  waitFor,
} from "@testing-library/react";
import { forgetHeld } from "@garam/design/hooks/use-held";
import { afterEach, expect, test, vi } from "vitest";

import {
  Kind as MessageKind,
  State,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
import { drawnCard, placeCards, waitsInInbox } from "./cardsPort";
import { Conversation } from "./Conversation";
import {
  type Entry,
  type HubCard,
  type HubCore,
  Kind,
  type OrgCard,
  type Participant,
} from "../core/hub";
import { Inbox } from "../inbox/Inbox";
import { stubCore } from "../testing/stubCore";
import { stubHub } from "../testing/stubHub";
import { stubOrganization } from "../testing/stubOrganization";
import { stubRegisteredBots } from "../testing/stubRegisteredBots";
import { useHeldCount } from "../inbox/waiting";

afterEach(() => {
  cleanup();
  forgetHeld();
});

const who = (id: string, kind: Participant["kind"], name: string) => ({
  id,
  kind,
  name,
  role: "",
  look: "",
});
const ada = who("ada", Kind.KindBot, "Ada");

const card = (over: Partial<HubCard> = {}): HubCard =>
  ({
    ID: "c1",
    Kind: "choose",
    Message: "Which day suits you?",
    Choices: [
      { Const: "0", Title: "Monday", Note: "" },
      { Const: "1", Title: "Friday", Note: "" },
    ],
    Facts: null,
    Revision: "r1",
    State: "open",
    Answer: null,
    AskedAt: "2026-12-11T10:00:05Z",
    Bot: "ada",
    Task: "m1",
    RefKind: "",
    Ref: "",
    gone: false,
    unread: false,
    ...over,
  }) as HubCard;

const CLUSTER = "grn:acme/iam/bot/b1";
const orgCard = (over: Partial<OrgCard> = {}): OrgCard =>
  ({
    ...card({ ID: "c2", Bot: CLUSTER, Message: "Ship it?" }),
    orgName: "Acme",
    botName: "Rex",
    ...over,
  }) as OrgCard;

const entry = (over: Partial<Entry>): Entry =>
  ({
    id: "m1",
    kind: MessageKind.KindChat,
    sender: "owner",
    recipient: "ada",
    group: "",
    body: "Plan the week",
    repliedTo: "",
    sentAt: "2026-12-11T10:00:00Z",
    state: State.StateSent,
    Card: "",
    ...over,
  }) as Entry;

const hubOf = (over: Partial<HubCore>) =>
  stubCore({
    ...stubHub,
    ...stubOrganization,
    ...stubRegisteredBots,
    participants: async () => [who("owner", Kind.KindPerson, "Sam"), ada],
    ...over,
  });

// A hub whose one card is answered once, for the chat and the Inbox.
function answering() {
  let now = card();
  const answerCard = vi.fn(async (...args: string[]) => {
    now = card({
      State: "answered" as never,
      Answer: {
        Action: args[2],
        Pick: args[3],
        Words: args[4],
        By: "owner",
        At: "2026-12-11T10:01:00Z",
      } as HubCard["Answer"],
    });
  });
  const core = hubOf({
    conversation: async () => [
      entry({}),
      entry({
        id: "m2",
        sender: "ada",
        recipient: "owner",
        body: "Two days work.",
        repliedTo: "m1",
        sentAt: "2026-12-11T10:00:10Z",
      }),
    ],
    cards: async () => [now],
    openCards: async () => (now.State === "open" ? [now] : []),
    answerCard,
  });
  return { core, answerCard };
}

const chat = (core: HubCore) => (
  <Conversation
    core={core}
    other={ada}
    draft=""
    setDraft={() => {}}
    sent={() => {}}
  />
);

const openCardRow = async () => {
  fireEvent.click(await screen.findByRole("tab", { name: /Notifications/ }));
  fireEvent.click(
    await screen.findByRole("button", { name: /Which day suits you/ }),
  );
};

test("answers a card in the chat, which takes it out of the Inbox", async () => {
  const { core, answerCard } = answering();
  const view = render(chat(core));
  fireEvent.click(await screen.findByRole("button", { name: /Friday/ }));
  expect(await screen.findByText("You chose: Friday")).toBeDefined();
  expect(answerCard).toHaveBeenCalledWith(
    "c1",
    "r1",
    "accept",
    "1",
    "",
    "Friday",
  );

  view.unmount();
  render(<Inbox core={core} />);
  expect(await screen.findByText("Nothing for you.")).toBeDefined();
});

test("answers a card in the Inbox, which the chat then shows as chosen", async () => {
  const { core } = answering();
  const view = render(<Inbox core={core} />);
  await openCardRow();
  fireEvent.click(await screen.findByRole("button", { name: /Monday/ }));
  expect(await screen.findByText("Nothing for you.")).toBeDefined();

  view.unmount();
  render(chat(core));
  expect(await screen.findByText("You chose: Monday")).toBeDefined();
});

test("says that a card was answered on another device", async () => {
  const core = hubOf({
    openCards: async () => [card()],
    answerCard: async () => {
      throw Object.assign(new Error("answered"), {
        cause: { code: "card.answered" },
      });
    },
  });
  render(<Inbox core={core} />);
  await openCardRow();
  fireEvent.click(screen.getByRole("button", { name: "Close" }));
  expect((await screen.findByRole("alert")).textContent).toBe(
    "This was already answered.",
  );
});

test("lists a cluster bot's card and answers it on the platform", async () => {
  const answerOrgCard = vi.fn(async () => {});
  const answerCard = vi.fn(async () => {});
  const core = hubOf({
    orgCards: async () => [orgCard()],
    answerOrgCard,
    answerCard,
  });
  render(<Inbox core={core} />);
  fireEvent.click(await screen.findByRole("tab", { name: /Notifications/ }));
  const row = await screen.findByRole("button", { name: /Ship it/ });
  expect(row.textContent).toContain("Rex");
  expect(row.textContent).toContain("Acme");
  fireEvent.click(row);
  fireEvent.click(await screen.findByRole("button", { name: "Close" }));
  await waitFor(() =>
    expect(answerOrgCard).toHaveBeenCalledWith(
      CLUSTER,
      "c2",
      "r1",
      "cancel",
      "",
      "",
    ),
  );
  expect(answerCard).not.toHaveBeenCalled();
});

test("counts each waiting card once beside the menu", async () => {
  const core = hubOf({
    openCards: async () => [
      card(),
      // Listed as the question it is.
      card({ ID: "c3", RefKind: "cowork_question" as never, Ref: "q" }),
      // Its asked text is unread, so what it points at is listed.
      card({
        ID: "c4",
        RefKind: "held_task" as never,
        Ref: "t",
        unread: true,
      }),
    ],
    orgCards: async () => [orgCard()],
  });
  const { result } = renderHook(() => useHeldCount(core, "bots"));
  await waitFor(() => expect(result.current).toBe(2));
  await act(async () => {});
  expect(result.current).toBe(2);
});

test("draws a card under the answer of the turn that asked, once it ended", () => {
  const cards = [drawnCard(card())];
  const said = entry({ id: "m2", sender: "ada", repliedTo: "m1" });
  expect([...placeCards(cards, [entry({})], "ada").keys()]).toEqual(["m1"]);
  expect([...placeCards(cards, [entry({}), said], "ada").keys()]).toEqual([
    "m2",
  ]);
  for (const task of ["pending", "given"] as const)
    expect(
      placeCards(cards, [entry({ task: task as never }), said], "ada").size,
    ).toBe(0);
  expect(waitsInInbox(drawnCard(card({ State: "answered" as never })))).toBe(
    false,
  );
});

test("hands the card the services whose content it shows, and how long it waited", () => {
  const contentFrom = [
    { name: "Asana", url: "https://asana.com", mark: "asana" },
  ];
  const drawn = drawnCard(card({ contentFrom } as Partial<HubCard>));
  expect(drawn.contentFrom).toEqual(contentFrom);
  const ended = (endedAt: string) =>
    drawnCard(
      card({
        State: "withdrawn" as never,
        AskedAt: "2026-12-01T00:00:00Z",
        endedAt,
      } as never),
    ).expired;
  expect(ended("2026-12-08T00:00:00Z")).toBe(true);
  expect(ended("2026-12-02T00:00:00Z")).toBe(false);
});

test("says in the chat and the Inbox that a listed skill is unchecked, and reads its text", async () => {
  const skillCardText = vi.fn(async () => "Answer within a day.");
  const offered = card({
    Kind: "skill",
    Message: "Shall I learn this?",
    Choices: [{ Const: "0", Title: "", Note: "" }],
    Facts: [
      { Name: "name", Value: "Mail replies", Of: "0" },
      { Name: "source", Value: "public", Of: "0" },
    ],
  } as Partial<HubCard>);
  const core = hubOf({
    conversation: async () => [entry({})],
    cards: async () => [offered],
    openCards: async () => [offered],
    skillCardText,
  });

  const view = render(chat(core));
  expect(
    await screen.findByText("garam has not checked this skill"),
  ).toBeDefined();
  view.unmount();

  render(<Inbox core={core} />);
  fireEvent.click(await screen.findByRole("tab", { name: /Notifications/ }));
  fireEvent.click(
    await screen.findByRole("button", { name: /Shall I learn this/ }),
  );
  expect(
    await screen.findByText("garam has not checked this skill"),
  ).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Read" }));
  expect(await screen.findByText("Answer within a day.")).toBeDefined();
  expect(skillCardText).toHaveBeenCalledWith("c1", "0");
});
