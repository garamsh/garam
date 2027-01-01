import { describe, expect, it } from "vitest";

import { row } from "../testing";
import { doneOf, groupsOf, headOf, sectionsOf } from "../group";

describe("groupsOf", () => {
  it("draws the rows of one link as one, the newest on top", () => {
    const groups = groupsOf([
      row({ id: "a", link: "page", at: "2026-12-28T14:25:00Z" }),
      row({ id: "b", link: "other", at: "2026-12-28T14:30:00Z" }),
      row({ id: "c", link: "page", at: "2026-12-28T14:40:00Z" }),
    ]);
    expect(groups.map((group) => group.rows.map((one) => one.id))).toEqual([
      ["a", "c"],
      ["b"],
    ]);
  });

  it("keeps two open questions of one link apart", () => {
    const ask = { buttons: [] };
    const groups = groupsOf([
      row({ id: "a", link: "task", ask, at: "2026-12-28T14:00:00Z" }),
      row({ id: "b", link: "task", ask, at: "2026-12-28T15:00:00Z" }),
    ]);
    expect(groups).toHaveLength(2);
  });

  it("heads a group with its open question, over later news", () => {
    const [group] = groupsOf([
      row({ id: "q", ask: { buttons: [] }, at: "2026-12-28T14:00:00Z" }),
      row({ id: "n", at: "2026-12-28T15:00:00Z" }),
    ]);
    expect(headOf(group).id).toBe("q");
  });
});

describe("sectionsOf", () => {
  const own = {
    link: "task",
    at: "2026-12-28T13:05:00Z",
    from: { id: "h", name: "Hana", bot: false },
    title: "Check",
    begun: "doing" as const,
  };
  const read = { mine: [own], orgs: [], yours: 0, unread: [] };
  const keys = (turns: readonly { key: string }[]) =>
    turns.map((turn) => turn.key);

  it("leaves out a row put away and one that has ended", () => {
    const sections = sectionsOf({
      ...read,
      mine: [],
      rows: [
        row({ id: "a", link: "a", done: true }),
        row({
          id: "b",
          link: "b",
          outcome: { at: "2026-12-28T14:00:00Z", takenBack: true },
        }),
        row({ id: "c", link: "c", turn: true }),
        row({ id: "d", link: "d" }),
      ],
    });
    expect(keys(sections.yours)).toEqual(["c"]);
    expect(sections.news.map((group) => group.key)).toEqual(["d"]);
  });

  it("lists the reader's own task by itself where no row stands for it", () => {
    const sections = sectionsOf({
      ...read,
      rows: [
        row({ link: "later", turn: true, at: "2026-12-28T15:00:00Z" }),
        row({ link: "task", done: true }),
      ],
    });
    expect(keys(sections.yours)).toEqual(["later", "task"]);
    expect(sections.yours[1]).toMatchObject({ task: own });
    expect(sections.yours[1].group).toBeUndefined();
  });

  it("lists it once, by its rows, where it has one", () => {
    const sections = sectionsOf({
      ...read,
      rows: [row({ link: "task", what: "comment" })],
    });
    expect(keys(sections.yours)).toEqual(["task"]);
    expect(sections.yours[0].group).toBeDefined();
    expect(sections.news).toEqual([]);
  });

  it("leaves out a task the reader put off until its time", () => {
    const sections = sectionsOf({
      ...read,
      rows: [row({ link: "task", turn: true, later: "2999-01-01T00:00:00Z" })],
    });
    expect(sections.yours).toEqual([]);
    expect(keys(sections.news)).toEqual(["task"]);
  });
});

describe("doneOf", () => {
  const rows = [
    row({ id: "away", link: "task", done: true }),
    row({
      id: "answered",
      link: "task",
      done: true,
      outcome: { at: "2026-12-28T14:00:00Z", takenBack: false },
    }),
    row({ id: "other", link: "page", done: true }),
  ];
  const own = {
    link: "task",
    at: "2026-12-28T13:05:00Z",
    from: { id: "h", name: "Hana", bot: false },
    title: "Check",
    begun: undefined,
  };

  it("does not list a task still the reader's as done by hand", () => {
    expect(doneOf({ rows, mine: [own] }).map((one) => one.id)).toEqual([
      "answered",
      "other",
    ]);
    expect(doneOf({ rows, mine: [] })).toHaveLength(3);
  });
});
