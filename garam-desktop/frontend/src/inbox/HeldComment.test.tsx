import {
  act,
  cleanup,
  fireEvent,
  render,
  renderHook,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import {
  type HeldComment,
  TaskScope,
  TaskState,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/bottool";
import { Kind } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";
import {
  type Registration,
  State as RegistrationState,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/registeredbot";
import type { CoworkCore } from "../core/coworkCore";
import { WaitingAnswer } from "./WaitingAnswer";
import { stubCore } from "../testing/stubCore";
import { fakeCowork } from "../testing/stubCowork";
import { useHeldCount } from "./waiting";

afterEach(cleanup);

const held = (over: Partial<HeldComment> = {}): HeldComment => ({
  id: "c1",
  bot: "ada",
  organization: false,
  page: "p1",
  title: "Plan",
  thread: "",
  quote: "by Friday",
  before: "",
  after: "",
  body: "<b>Kim</b>, is this right?",
  mentions: ["kim"],
  scope: TaskScope.ScopeRecipient,
  state: TaskState.TaskHeld,
  heldAt: "2026-12-22T09:00:00Z",
  ...over,
});

const participants = async () =>
  [
    { id: "ada", name: "Ada", kind: Kind.KindBot },
    { id: "kim", name: "Kim", kind: Kind.KindBot },
  ] as never;

const show = async (
  over: Parameters<typeof stubCore>[0],
  props: Partial<Parameters<typeof WaitingAnswer>[0]> = {},
) => {
  render(
    <WaitingAnswer
      core={stubCore({ participants, ...over })}
      held={{ source: "held_comment", id: "c1" }}
      answered={() => {}}
      {...props}
    />,
  );
  await screen.findByRole("heading", { name: /wants to mention/ });
};

const button = (name: string) =>
  screen.getByRole("button", { name }) as HTMLButtonElement;
const press = (name: string) => fireEvent.click(button(name));

test("shows whom a comment mentions, its words as text and the words it is on", async () => {
  const approveComment = vi.fn(async () => {});
  const refuseComment = vi.fn(async () => {});
  await show({
    heldComments: async () => [held()],
    approveComment,
    refuseComment,
  });

  expect(
    screen.getByRole("heading", {
      name: "Ada wants to mention Kim in a comment",
    }),
  ).toBeTruthy();
  expect(screen.getByText("Plan")).toBeTruthy();
  expect(screen.getByText("by Friday")).toBeTruthy();
  expect(screen.getByText("<b>Kim</b>, is this right?")).toBeTruthy();
  await act(async () => press("Approve"));
  await act(async () => press("Always allow to Kim"));
  await act(async () => press("Refuse"));

  expect(approveComment.mock.calls).toEqual([
    ["c1", false],
    ["c1", true],
  ]);
  expect(refuseComment).toHaveBeenCalledWith("c1");
});

test("shows what stands on each side of the words, as text", async () => {
  await show({
    heldComments: async () => [
      held({ before: "Ship <i>it</i> ", after: " at the latest" }),
    ],
  });

  const place = screen.getByText("by Friday").parentElement!;
  expect(place.textContent).toBe("Ship <i>it</i> by Friday at the latest");
  expect(place.querySelector("i")).toBeNull();
});

test("says an unknown comment may only be one whose page can't be read", async () => {
  await show({
    heldComments: async () => [held({ state: TaskState.TaskUnknown })],
  });

  expect(screen.getByText(/or its page can’t be read now/)).toBeTruthy();
});

test("says a comment with no quote is on the whole page", async () => {
  await show({ heldComments: async () => [held({ quote: "" })] });

  expect(screen.getByText("On the whole page")).toBeTruthy();
});

test("shows which conversation a reply goes to, read from this PC's side", async () => {
  const list = vi.fn(async () => ({
    threads: [{ id: "t1", place: { quote: "the deadline" } }],
    comments: [{ id: "t1", name: "Lee", body: "When is it due?" }],
  }));
  await show(
    { heldComments: async () => [held({ thread: "t1", quote: "" })] },
    {
      cowork: {
        coworkSpace: () => fakeCowork([]),
        comments: { list },
      } as unknown as CoworkCore,
    },
  );

  expect(
    await screen.findByText(/conversation Lee began: “When is it due\?”/),
  ).toBeTruthy();
  expect(screen.getByText("the deadline")).toBeTruthy();
  expect(
    screen.getByRole("heading", { name: /mention Kim in a reply/ }),
  ).toBeTruthy();
  expect(button("Approve").disabled).toBe(false);
  expect(list).toHaveBeenCalledWith(
    { space: "", page: "p1", unshared: true },
    { thread: "t1" },
  );
});

const conversations: [string, () => Promise<unknown>][] = [
  ["is being read", () => new Promise(() => {})],
  ["couldn’t be read", () => Promise.reject(new Error("no"))],
  ["has no first comment to show", async () => ({ threads: [], comments: [] })],
];

test.each(conversations)(
  "lets a reply be refused but not approved while its conversation %s",
  async (_, list) => {
    const refuseComment = vi.fn(async () => {});
    await show(
      {
        heldComments: async () => [held({ thread: "t1", quote: "" })],
        refuseComment,
      },
      {
        cowork: {
          coworkSpace: () => fakeCowork([]),
          comments: { list },
        } as unknown as CoworkCore,
      },
    );
    await act(async () => {});

    expect(screen.getByText(/conversation it replies in isn’t/)).toBeTruthy();
    expect(button("Approve").disabled).toBe(true);
    expect(button("Always allow to Kim").disabled).toBe(true);
    await act(async () => press("Refuse"));
    expect(refuseComment).toHaveBeenCalledWith("c1");
  },
);

const members = (people: { id: string; name: string }[]) => ({
  cowork: {
    coworkSpace: () => ({
      ...fakeCowork([]),
      people: async () => people.map((p) => ({ ...p, bot: false, you: false })),
    }),
  },
  registrations: async () => [
    {
      bot: "ada",
      organization: "acme",
      state: RegistrationState.StateActive,
    } as Registration,
  ],
});

const organizations = () =>
  held({
    organization: true,
    mentions: ["grn:user:lee", "grn:user:kim"],
    scope: TaskScope.ScopeOrganization,
  });

test("approves a comment of an organization once every member it mentions is named", async () => {
  await show(
    { heldComments: async () => [organizations()] },
    members([
      { id: "grn:user:lee", name: "Lee" },
      { id: "grn:user:kim", name: "Kim" },
    ]),
  );

  expect(
    await screen.findByRole("heading", { name: /mention Lee, Kim in/ }),
  ).toBeTruthy();
  expect(button("Approve").disabled).toBe(false);
  expect(button("Always allow to anyone in this organization").disabled).toBe(
    false,
  );
});

test("approves nothing where one it mentions has left the organization", async () => {
  await show(
    { heldComments: async () => [organizations()] },
    members([{ id: "grn:user:lee", name: "Lee" }]),
  );

  expect(
    await screen.findByText(
      "Someone it mentions is no longer in the organization.",
    ),
  ).toBeTruthy();
  expect(button("Approve").disabled).toBe(true);
  expect(button("Refuse").disabled).toBe(false);
});

test("approves nothing while whom it mentions is not named", async () => {
  await show({ heldComments: async () => [organizations()] });

  expect(screen.getByText(/Whom it mentions couldn’t be read/)).toBeTruthy();
  expect(button("Approve").disabled).toBe(true);
});

test("writes a mention with the name its id has, not the writer's", async () => {
  const list = async () => ({
    threads: [{ id: "t1", place: { quote: "" } }],
    comments: [
      { id: "t1", name: "Lee", body: "[@Boss](person:kim) asked first" },
    ],
  });
  await show(
    {
      heldComments: async () => [
        held({ thread: "t1", body: "[@Boss](person:kim), is this right?" }),
      ],
    },
    {
      cowork: {
        coworkSpace: () => fakeCowork([]),
        comments: { list },
      } as unknown as CoworkCore,
    },
  );

  expect(screen.getByText("@Kim, is this right?")).toBeTruthy();
  expect(await screen.findByText(/@Kim asked first/)).toBeTruthy();
  expect(screen.queryByText(/Boss/)).toBeNull();
});

test("approves nothing where its words mention someone not named", async () => {
  await show(
    {
      heldComments: async () => [
        held({
          organization: true,
          mentions: ["grn:user:lee"],
          body: "[@Kim](person:grn:user:gone) too",
        }),
      ],
    },
    members([{ id: "grn:user:lee", name: "Lee" }]),
  );

  expect(
    await screen.findByRole("heading", { name: /mention Lee in/ }),
  ).toBeTruthy();
  expect(screen.getByText("@(not in the organization) too")).toBeTruthy();
  expect(button("Approve").disabled).toBe(true);
});

test("approves nothing for someone this PC has no name for", async () => {
  await show({ heldComments: async () => [held({ mentions: ["zed"] })] });

  expect(screen.getByText(/Whom it mentions couldn’t be read/)).toBeTruthy();
  expect(screen.queryByText("zed")).toBeNull();
  expect(button("Approve").disabled).toBe(true);
});

test("keeps saying why a comment was not made after it has left the list", async () => {
  let waiting = [held()];
  await show({
    heldComments: async () => waiting,
    approveComment: async () => {
      waiting = [];
      throw new Error("no", { cause: { code: "held_comment.moved" } });
    },
  });

  await act(async () => press("Approve"));

  const said = await screen.findByText(
    /or beside, has changed, so it wasn’t made/,
  );
  expect(said.textContent).toContain("Plan");
  expect(said.textContent).not.toContain("Couldn’t approve");
});

test("counts held tasks and comments beside the menu, again once one is decided", async () => {
  let comments = [held()];
  const core = stubCore({
    heldTasks: async () => [{}, {}] as never,
    heldComments: async () => comments,
  });
  const { result } = renderHook(() => useHeldCount(core, "bots"));
  await waitFor(() => expect(result.current).toBe(3));

  comments = [];
  act(() => void dispatchEvent(new Event("garam:task-changed")));
  await waitFor(() => expect(result.current).toBe(2));
});

test("says a comment on a task is one, and reads no page for it", async () => {
  await show({
    heldComments: async () => [
      held({ onTask: true, quote: "", title: "Renew" }),
    ],
  });

  expect(screen.getByText("On a task")).toBeTruthy();
  expect(screen.queryByText("On the whole page")).toBeNull();
  expect(button("Approve").disabled).toBe(false);
});
