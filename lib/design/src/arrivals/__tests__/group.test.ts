import { describe, expect, it } from "vitest";

import { row } from "../testing";
import { doneOf, groupsOf, headOf, sectionsOf, yoursCount } from "../group";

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

  it("takes the places of one thing as one link", () => {
    const groups = groupsOf([
      row({ id: "q", link: "task#question=1", ask: { buttons: [] } }),
      row({ id: "c", link: "task#comment=2" }),
    ]);
    expect(groups.map((group) => group.rows.length)).toEqual([2]);
    expect(groups[0].key).toBe("task");
  });

  it("keeps two open questions of one thing apart by their places", () => {
    const ask = { buttons: [] };
    const groups = groupsOf([
      row({ id: "a", link: "task#question=1", ask }),
      row({ id: "b", link: "task#question=2", ask }),
    ]);
    expect(groups).toHaveLength(2);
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
    stands: "doing" as const,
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

  it("makes one line of a question, a comment and the reader's task", () => {
    const sections = sectionsOf({
      ...read,
      rows: [
        row({ id: "q", link: "task#question=1", ask: { buttons: [] } }),
        row({ id: "c", link: "task#comment=2" }),
      ],
    });
    expect(sections.yours).toHaveLength(1);
    expect(sections.yours[0]).toMatchObject({ task: own });
    expect(sections.yours[0].group?.rows).toHaveLength(2);
    expect(sections.news).toEqual([]);
  });

  it("keeps a question that ended unseen among the news", () => {
    const outcome = { at: "2026-12-28T14:00:00Z", takenBack: true };
    const rows = [
      row({ id: "a", link: "a", outcome, read: false, turn: true }),
      row({ id: "b", link: "b", outcome }),
    ];
    const sections = sectionsOf({ ...read, mine: [], rows });
    expect(sections.yours).toEqual([]);
    expect(keys(sections.news)).toEqual(["a"]);
    expect(doneOf({ rows, mine: [] }).map((one) => one.id)).toEqual(["b"]);
  });

  it("leaves out a task put off by a row that names a place in it", () => {
    const later = "2999-01-01T00:00:00Z";
    const sections = sectionsOf({
      ...read,
      rows: [row({ link: "task#comment=2", turn: true, later })],
    });
    expect(sections.yours).toEqual([]);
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
    stands: undefined,
  };

  it("does not list one by a place in it either", () => {
    const placed = [row({ link: "task#comment=2", done: true })];
    expect(doneOf({ rows: placed, mine: [own] })).toEqual([]);
  });

  it("does not list a task still the reader's as done by hand", () => {
    expect(doneOf({ rows, mine: [own] }).map((one) => one.id)).toEqual([
      "answered",
      "other",
    ]);
    expect(doneOf({ rows, mine: [] })).toHaveLength(3);
  });
});

describe("yoursCount", () => {
  const here = (one: { id: string }) => one.id.startsWith("pc:");
  // One line of a page: garam's news or turn of it, and this PC's
  // comment that a bot waits to add there.
  const count = (turn: boolean, garam: number) =>
    yoursCount(
      garam,
      {
        mine: [],
        rows: [
          row({ id: "garam", link: "page#comment=1", turn }),
          row({ id: "pc:held", link: "page", turn: true }),
        ],
      },
      here,
    );

  it("adds a line garam did not count, though a row of it is garam's", () => {
    expect(count(false, 0)).toBe(1);
  });

  it("adds nothing for a line garam counted", () => {
    expect(count(true, 1)).toBe(1);
  });
});
