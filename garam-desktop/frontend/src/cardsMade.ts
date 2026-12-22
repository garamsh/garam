import type { TaskCalls } from "./tasks";

// A task as a chat's card draws it.
export interface Card {
  page: string;
  title: string;
  stage: string;
}

interface Made {
  space: string;
  account: string;
  cards: Map<string, Card[]>;
}

const held = new WeakMap<TaskCalls, Made[]>();

// The tasks made from messages in this run of the app, which an
// organization's task names no message to find again by. They are one
// account's, and are forgotten as it is left.
export const cardsMade = {
  of(calls: TaskCalls, space: string, account = "") {
    const all = held.get(calls) ?? [];
    held.set(calls, all);
    const by = space === "" ? "" : account;
    let found = all.find((one) => one.space === space && one.account === by);
    if (!found) {
      found = { space, account: by, cards: new Map() };
      all.push(found);
    }
    const { cards } = found;
    return {
      on: (message: string) => cards.get(message) ?? [],
      add: (message: string, { page, title, stage }: Card) =>
        cards.set(message, [
          ...(cards.get(message) ?? []),
          { page, title, stage },
        ]),
      change: ({ page, title, stage }: Card) => {
        for (const [message, on] of cards)
          cards.set(
            message,
            on.map((one) => (one.page === page ? { page, title, stage } : one)),
          );
      },
    };
  },
  forgetOrganizations(calls: TaskCalls) {
    held.set(
      calls,
      (held.get(calls) ?? []).filter((one) => one.space === ""),
    );
  },
};
