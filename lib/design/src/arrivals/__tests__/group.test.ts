import { describe, expect, it } from "vitest";

import { row } from "../testing";
import { groupsOf, headOf, sectionsOf } from "../group";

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
  const read = {
    working: [
      {
        link: "task",
        at: "2026-12-28T13:05:00Z",
        from: { id: "b", name: "Loa", bot: true },
        title: "Check",
      },
    ],
    orgs: [],
    yours: 0,
    unread: [],
  };

  it("leaves out a row put away and one that has ended", () => {
    const sections = sectionsOf({
      ...read,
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
    expect(sections.yours.map((group) => group.key)).toEqual(["c"]);
    expect(sections.news.map((group) => group.key)).toEqual(["d"]);
  });

  it("does not list a task as being done while it waits for the reader", () => {
    const sections = sectionsOf({
      ...read,
      rows: [row({ link: "task", turn: true })],
    });
    expect(sections.working).toEqual([]);
  });
});
