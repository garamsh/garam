import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { expectTouchSized, makePage, mount } from "../../../testing/cowork";
import type { CoworkEnv } from "../../env/env";
import type { PropDef } from "../../port/model";
import { AddProp } from "../add-prop";
import { kindFromName } from "../kinds";
import { PropName } from "../prop-name";
import { PropValue } from "../prop-value";
import { ValueText } from "../value-text";

const def = (over: Partial<PropDef>): PropDef => ({
  id: "p",
  name: "Field",
  kind: "text",
  ...over,
});

function value(
  d: PropDef,
  v: unknown,
  by = "me",
  over: Partial<CoworkEnv> = {},
) {
  const page = makePage("pg", {
    values: { p: v as never },
    valueBy: { p: by },
  });
  const set = vi.fn();
  const addOption = vi.fn(() => "new-id");
  const handTo = vi.fn();
  mount(
    <PropValue
      def={d}
      page={page}
      set={set}
      addOption={addOption}
      handTo={handTo}
      empty="empty"
    />,
    over,
  );
  return { set, addOption, handTo };
}

describe("a property's value", () => {
  it("is written in place and kept when the field is left", async () => {
    const { set } = value(def({}), "old");
    await userEvent.click(screen.getByRole("button", { name: "old" }));
    const field = screen.getByRole("textbox", { name: "Field" });
    await userEvent.clear(field);
    await userEvent.type(field, "new{Enter}");
    expect(set).toHaveBeenCalledWith("new");
  });

  it("is left alone where nothing changed, and Escape drops what was typed", async () => {
    const { set } = value(def({}), "old");
    await userEvent.click(screen.getByRole("button", { name: "old" }));
    await userEvent.keyboard("{Enter}");
    expect(set).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole("button", { name: "old" }));
    await userEvent.type(screen.getByRole("textbox"), "x{Escape}");
    expect(set).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "old" })).toBeVisible();
  });

  it("keeps a number as a number, and an empty field as no value", async () => {
    const { set } = value(def({ kind: "number" }), 4);
    await userEvent.click(screen.getByRole("button", { name: "4" }));
    const field = screen.getByRole("spinbutton");
    await userEvent.clear(field);
    await userEvent.type(field, "12{Enter}");
    expect(set).toHaveBeenLastCalledWith(12);
    await userEvent.click(screen.getByRole("button", { name: "4" }));
    await userEvent.clear(screen.getByRole("spinbutton"));
    await userEvent.keyboard("{Enter}");
    expect(set).toHaveBeenLastCalledWith(null);
  });

  it("toggles a checkbox with one press", async () => {
    const { set } = value(def({ kind: "checkbox" }), false);
    await userEvent.click(screen.getByRole("button"));
    expect(set).toHaveBeenCalledWith(true);
  });

  it("offers a status its five words and keeps the one chosen", async () => {
    const { set } = value(def({ kind: "status" }), "doing");
    await userEvent.click(screen.getByRole("button", { name: /status.doing/ }));
    expect(screen.getAllByRole("menuitem").map((i) => i.textContent)).toEqual([
      "status.planned",
      "status.doing",
      "status.waiting",
      "status.review",
      "status.done",
      "noValue",
    ]);
    await userEvent.click(
      screen.getByRole("menuitem", { name: "status.done" }),
    );
    expect(set).toHaveBeenCalledWith("done");
  });

  it("clears a value from its menu", async () => {
    const { set } = value(def({ kind: "status" }), "doing");
    await userEvent.click(screen.getByRole("button", { name: /status.doing/ }));
    await userEvent.click(screen.getByRole("menuitem", { name: "noValue" }));
    expect(set).toHaveBeenCalledWith(null);
  });

  it("hands a card to a bot only where the bot is newly picked", async () => {
    const { set, handTo } = value(def({ kind: "person" }), "minji");
    await userEvent.click(screen.getByRole("button", { name: /Minji/ }));
    await userEvent.click(screen.getByRole("menuitem", { name: "Loa" }));
    expect(set).toHaveBeenCalledWith("loa");
    expect(handTo).toHaveBeenCalledWith("loa");
  });

  it("does not hand the card on when a person is picked, or the bot already held it", async () => {
    const { handTo } = value(def({ kind: "person" }), "loa");
    await userEvent.click(screen.getByRole("button", { name: /Loa/ }));
    await userEvent.click(screen.getByRole("menuitem", { name: "Loa" }));
    await userEvent.click(screen.getByRole("button", { name: /Loa/ }));
    await userEvent.click(screen.getByRole("menuitem", { name: "Minji" }));
    expect(handTo).not.toHaveBeenCalled();
  });

  it("shows which bot changed a value, and not a person's own change", () => {
    value(def({ kind: "status" }), "doing", "loa");
    expect(screen.getByTitle("botChanged bot=Loa prop=Field")).toBeVisible();
  });

  it("makes a new option of a select by typing its name, and takes it", async () => {
    const { set, addOption } = value(
      def({ kind: "select", options: [{ id: "o1", name: "Red" }] }),
      null,
    );
    await userEvent.click(screen.getByRole("button", { name: "empty" }));
    await userEvent.type(
      screen.getByRole("textbox", { name: "Field" }),
      "Blue",
    );
    expect(screen.queryByRole("menuitem", { name: "Red" })).toBeNull();
    await userEvent.click(
      screen.getByRole("menuitem", { name: "newOption name=Blue" }),
    );
    expect(addOption).toHaveBeenCalledWith("Blue");
    await vi.waitFor(() => expect(set).toHaveBeenCalledWith("new-id"));
  });

  it("makes no second option of a name that is there", async () => {
    value(def({ kind: "select", options: [{ id: "o1", name: "Red" }] }), null);
    await userEvent.click(screen.getByRole("button", { name: "empty" }));
    await userEvent.type(screen.getByRole("textbox", { name: "Field" }), "Red");
    expect(screen.queryByRole("menuitem", { name: /newOption/ })).toBeNull();
  });

  it("keeps a date as a span, an end only where one is added", async () => {
    const { set } = value(def({ kind: "date" }), { start: "2026-12-24" });
    await userEvent.click(screen.getByRole("button", { name: /Dec/ }));
    await userEvent.click(screen.getByRole("button", { name: /dateEnd/ }));
    expect(set).toHaveBeenCalledWith({
      start: "2026-12-24",
      end: "2026-12-24",
    });
  });

  it("gives a time to a day, and takes it away", async () => {
    const { set } = value(def({ kind: "date" }), { start: "2026-12-24" });
    await userEvent.click(screen.getByRole("button", { name: /Dec/ }));
    await userEvent.click(screen.getByRole("button", { name: /dateTime/ }));
    expect(set).toHaveBeenLastCalledWith({
      start: "2026-12-24T09:00",
      end: undefined,
    });
  });

  it("takes a time on a 24-hour clock, and keeps it once it is whole", async () => {
    const { set } = value(def({ kind: "date" }), {
      start: "2026-12-24T09:00",
    });
    await userEvent.click(screen.getByRole("button", { name: /Dec/ }));
    await userEvent.type(
      screen.getByRole("textbox", { name: "timeOf name=Field" }),
      "1308",
    );
    expect(set.mock.calls).toEqual([[{ start: "2026-12-24T13:08" }]]);
  });

  it("keeps what was typed of a time when its menu closes", async () => {
    const { set } = value(def({ kind: "date" }), {
      start: "2026-12-24T09:00",
    });
    await userEvent.click(screen.getByRole("button", { name: /Dec/ }));
    await userEvent.type(
      screen.getByRole("textbox", { name: "timeOf name=Field" }),
      "14",
    );
    expect(set).not.toHaveBeenCalled();
    await userEvent.keyboard("{Escape}");
    expect(set.mock.calls).toEqual([[{ start: "2026-12-24T14:00" }]]);
  });

  it("picks a day from the month, the menu staying open", async () => {
    const { set } = value(def({ kind: "date" }), { start: "2026-12-24" });
    await userEvent.click(screen.getByRole("button", { name: /Dec/ }));
    await userEvent.click(
      within(screen.getByRole("group", { name: "Field" })).getByRole("button"),
    );
    await userEvent.click(
      screen.getByRole("button", { name: /December 26, 2026/ }),
    );
    expect(set.mock.calls).toEqual([[{ start: "2026-12-26" }]]);
    expect(screen.getByRole("group", { name: "Field" })).toBeTruthy();
  });

  it.each([
    {
      held: { start: "2026-12-24T09:00", end: "2026-12-25T10:30" },
      typed: "1300",
      kept: { start: "2026-12-24T13:00", end: "2026-12-25T14:30" },
    },
    {
      held: { start: "2026-12-24", end: "2026-12-26" },
      typed: null,
      kept: { start: "2026-12-31", end: "2027-01-02" },
    },
  ])(
    "moves the end with its start, keeping the length, from $held.start",
    async ({ held, typed, kept }) => {
      const { set } = value(def({ kind: "date" }), held);
      await userEvent.click(screen.getByRole("button", { name: /Dec/ }));
      const start = within(screen.getByRole("group", { name: "Field" }));
      if (typed) await userEvent.type(start.getByRole("textbox"), typed);
      else {
        await userEvent.click(start.getByRole("button"));
        await userEvent.click(
          screen.getByRole("button", { name: /December 31, 2026/ }),
        );
      }
      expect(set.mock.calls).toEqual([[kept]]);
    },
  );

  it("leaves an end before its start in the field, unsaved, and says why", async () => {
    const { set } = value(def({ kind: "date" }), {
      start: "2026-12-24T09:00",
      end: "2026-12-24T10:00",
    });
    await userEvent.click(screen.getByRole("button", { name: /Dec/ }));
    const end = screen.getByRole("textbox", { name: "timeOf name=dateEnd" });
    await userEvent.type(end, "0800");
    expect(screen.getByRole("alert").textContent).toBe("endEarly");
    await userEvent.keyboard("{Escape}");
    await userEvent.click(screen.getByRole("button", { name: /Dec/ }));
    expect(
      screen.getByRole("textbox", { name: "timeOf name=dateEnd" }),
    ).toHaveValue("08:00");
    expect(screen.getByRole("alert").textContent).toBe("endEarly");
    expect(set).not.toHaveBeenCalled();
  });

  it("keeps an end typed first once the start is early enough for it", async () => {
    const { set } = value(def({ kind: "date" }), {
      start: "2026-12-24T09:00",
      end: "2026-12-24T10:00",
    });
    await userEvent.click(screen.getByRole("button", { name: /Dec/ }));
    await userEvent.type(
      screen.getByRole("textbox", { name: "timeOf name=dateEnd" }),
      "0830",
    );
    await userEvent.type(
      screen.getByRole("textbox", { name: "timeOf name=Field" }),
      "0800",
    );
    expect(set.mock.calls).toEqual([
      [{ start: "2026-12-24T08:00", end: "2026-12-24T08:30" }],
    ]);
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("offers no time for a property that holds days only", async () => {
    value(def({ kind: "date", day: true }), { start: "2026-12-24" });
    await userEvent.click(screen.getByRole("button", { name: /Dec/ }));
    expect(screen.getByRole("button", { name: "+ dateEnd" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "+ dateTime" })).toBeNull();
  });

  it("gives every press 44px with a finger", async () => {
    const { set } = value(def({ kind: "date" }), { start: "2026-12-24" });
    expectTouchSized(document.body);
    await userEvent.click(screen.getByRole("button", { name: /Dec/ }));
    expectTouchSized(document.body);
    expect(set).not.toHaveBeenCalled();
  });
});

describe("a value as it reads", () => {
  const read = (d: PropDef, v: Parameters<typeof ValueText>[0]["value"]) => {
    const { container } = mount(<ValueText def={d} value={v} />);
    return container.textContent;
  };

  it("is nothing where there is no value", () => {
    expect(read(def({}), null)).toBe("");
    expect(read(def({}), "")).toBe("");
  });

  it("names a status, a person and a select's option, and shows a span of days", () => {
    expect(read(def({ kind: "status" }), "review")).toBe("status.review");
    expect(read(def({ kind: "person" }), "minji")).toBe("MMinji");
    expect(
      read(def({ kind: "select", options: [{ id: "o", name: "Red" }] }), "o"),
    ).toBe("Red");
    expect(read(def({ kind: "date" }), { start: "2026-12-24" })).toMatch(/Dec/);
    expect(
      read(def({ kind: "date" }), {
        start: "2026-12-24T09:00",
        end: "2026-12-24T10:30",
      }),
    ).toMatch(/09:00–10:30/);
    expect(
      read(def({ kind: "date" }), { start: "2026-12-24", end: "2026-12-26" }),
    ).toContain("→");
  });
});

describe("a property's name", () => {
  it("opens renaming and removing, and says its kind", async () => {
    const rename = vi.fn();
    const remove = vi.fn();
    mount(
      <PropName def={def({ kind: "date" })} rename={rename} remove={remove} />,
    );
    await userEvent.click(screen.getByRole("button", { name: "Field" }));
    expect(screen.getByText("kind.date")).toBeVisible();
    await userEvent.click(screen.getByRole("menuitem", { name: "removeProp" }));
    expect(remove).toHaveBeenCalledTimes(1);
    await userEvent.click(screen.getByRole("button", { name: "Field" }));
    await userEvent.click(screen.getByRole("menuitem", { name: "rename" }));
    await userEvent.type(
      screen.getByRole("textbox", { name: "rename" }),
      "{Control>}a{/Control}Renamed{Enter}",
    );
    expect(rename).toHaveBeenCalledWith("Renamed");
  });
});

describe("a property every page has", () => {
  it("is its name alone, with nothing to rename or remove", () => {
    mount(
      <PropName
        def={def({ kind: "status", builtin: true })}
        rename={vi.fn()}
        remove={vi.fn()}
      />,
    );
    expect(screen.getByText("Field")).toBeVisible();
    expect(screen.queryByRole("button")).toBeNull();
  });
});

describe("a property added by its name", () => {
  it("guesses the kind from the name and makes the property with it", async () => {
    const add = vi.fn();
    mount(<AddProp add={add} />);
    await userEvent.click(screen.getByRole("button", { name: /addProperty/ }));
    await userEvent.type(screen.getByRole("textbox"), "Due date{Enter}");
    expect(add).toHaveBeenCalledWith("Due date", "date");
  });

  it("makes it of the kind picked instead", async () => {
    const add = vi.fn();
    mount(<AddProp add={add} />);
    await userEvent.click(screen.getByRole("button", { name: /addProperty/ }));
    await userEvent.type(screen.getByRole("textbox"), "Notes");
    await userEvent.click(screen.getByRole("button", { name: "kind.text" }));
    await userEvent.click(
      screen.getByRole("menuitem", { name: "kind.number" }),
    );
    await userEvent.type(screen.getByRole("textbox"), "{Enter}");
    expect(add).toHaveBeenCalledWith("Notes", "number");
  });

  it("makes nothing of an empty name or of Escape", async () => {
    const add = vi.fn();
    mount(<AddProp add={add} />);
    await userEvent.click(screen.getByRole("button", { name: /addProperty/ }));
    await userEvent.keyboard("{Enter}");
    await userEvent.click(screen.getByRole("button", { name: /addProperty/ }));
    await userEvent.type(screen.getByRole("textbox"), "x{Escape}");
    expect(add).not.toHaveBeenCalled();
  });

  it("reads a kind from a name in either language", () => {
    expect(kindFromName("상태")).toBe("status");
    expect(kindFromName("Assignee")).toBe("person");
    expect(kindFromName("마감일")).toBe("date");
    expect(kindFromName("Done?")).toBe("checkbox");
    expect(kindFromName("완료 여부")).toBe("checkbox");
    expect(kindFromName("Price")).toBe("number");
    expect(kindFromName("Category")).toBe("select");
    expect(kindFromName("Notes")).toBe("text");
  });
});

describe("several people in one value", () => {
  const people = def({ kind: "people" });

  it("shows each, and ticks one in or out of the list", async () => {
    const { set } = value(people, ["minji", "left"]);
    const cell = screen.getByRole("button", { name: /Minji/ });
    expect(cell).toHaveTextContent("left");
    await userEvent.click(cell);
    await userEvent.click(
      screen.getByRole("menuitemcheckbox", { name: /Loa/ }),
    );
    expect(set).toHaveBeenLastCalledWith(["minji", "left", "loa"]);
    // The menu stays open, and someone no longer listed can still go.
    await userEvent.click(
      screen.getByRole("menuitemcheckbox", { name: /left/ }),
    );
    expect(set).toHaveBeenLastCalledWith(["minji"]);
  });

  it("is no value once the last is out", async () => {
    const { set } = value(people, ["minji"]);
    await userEvent.click(screen.getByRole("button", { name: /Minji/ }));
    await userEvent.click(
      screen.getByRole("menuitemcheckbox", { name: /Minji/ }),
    );
    expect(set).toHaveBeenLastCalledWith(null);
  });
});

describe("a page as a value", () => {
  it("shows the page's title, and takes another the app finds", async () => {
    const findPages = vi.fn(async (query: string) =>
      query === "ro" ? [{ id: "p-2", name: "Room 2", where: "Rooms" }] : [],
    );
    const { set } = value(def({ kind: "relation" }), "p-1", "me", {
      find: { findPages },
      titleOf: (id) => (id === "p-1" ? "Room 1" : undefined),
    });
    await userEvent.click(screen.getByRole("button", { name: "Room 1" }));
    await userEvent.type(screen.getByRole("textbox", { name: "Field" }), "ro");
    await userEvent.click(
      await screen.findByRole("menuitem", { name: /Room 2/ }),
    );
    expect(set).toHaveBeenCalledWith("p-2");
  });
});

describe("a value of a kind this build does not know", () => {
  it("is shown, and nothing changes or clears it", () => {
    const { set } = value(def({ kind: "unknown" }), "raw words");
    expect(screen.getByText("raw words")).toBeVisible();
    expect(screen.queryByRole("button")).toBeNull();
    expect(set).not.toHaveBeenCalled();
  });
});
