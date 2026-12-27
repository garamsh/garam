import {
  act,
  cleanup,
  fireEvent,
  render,
  renderHook,
  screen,
} from "@testing-library/react";
import { afterEach, describe, expect, test, vi } from "vitest";

import { BotsProvider } from "../env";
import { PlaceTag, ProfilePanel } from "../profile";
import { BotsTable, type Row, usePicked } from "../table";

afterEach(cleanup);

const env = {
  t: (word: string, values?: Record<string, string | number>) =>
    values ? `${word}:${Object.values(values).join()}` : word,
};

const row = (id: string, more?: Partial<Row>): Row => ({
  id,
  name: id,
  avatar: null,
  dot: null,
  word: "ready",
  place: <PlaceTag place="pc" label="Owner's PC" />,
  ...more,
});

const columns = () =>
  screen.getAllByRole("columnheader").map((cell) => cell.textContent);

describe("BotsTable", () => {
  test("draws the AI column only where a bot names one, and no boxes where nothing is done with several", () => {
    render(
      <BotsProvider env={env}>
        <BotsTable groups={[{ rows: [row("loa")] }]} choose={() => {}} />
      </BotsProvider>,
    );
    expect(columns()).toEqual(["bots.name", "bots.state", "bots.where"]);
    expect(screen.queryByRole("checkbox")).toBeNull();
  });

  test("picks every bot that may be picked and says what is done with them", () => {
    const pick = vi.fn();
    render(
      <BotsProvider env={env}>
        <BotsTable
          groups={[
            {
              rows: [
                row("loa", { pickable: true, ai: "one" }),
                row("placed", { ai: "two" }),
              ],
            },
          ]}
          choose={() => {}}
          selection={{ picked: new Set(), pick, actions: null }}
        />
      </BotsProvider>,
    );
    expect(columns()).toContain("bots.ai");
    fireEvent.click(screen.getByRole("checkbox", { name: "bots.pickAll" }));
    expect(pick).toHaveBeenCalledWith(new Set(["loa"]));
    expect(screen.queryByRole("toolbar")).toBeNull();
  });

  test("holds the bar after the rows at one height, whatever the count", () => {
    const rows = Array.from({ length: 100 }, (_, at) =>
      row(`bot${at}`, { pickable: true }),
    );
    const table = (count: number) => (
      <BotsProvider env={env}>
        <BotsTable
          groups={[{ rows }]}
          selection={{
            picked: new Set(rows.slice(0, count).map((one) => one.id)),
            pick: () => {},
            actions: null,
          }}
        />
      </BotsProvider>
    );
    const shown = render(table(0));
    expect(screen.queryByRole("toolbar")).toBeNull();
    for (const count of [1, 2, 10, 100]) {
      shown.rerender(table(count));
      const bar = screen.getByRole("toolbar");
      expect(bar).toHaveClass("h-11", "shrink-0");
      expect(bar).not.toHaveClass("flex-wrap");
      expect(
        screen.getByRole("table").compareDocumentPosition(bar) &
          Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
    }
  });
});

test("a narrow screen leaves the AI to the profile, and a long name ends in an ellipsis", () => {
  render(
    <BotsProvider env={env}>
      <BotsTable groups={[{ rows: [row("loa", { ai: "one" })] }]} />
    </BotsProvider>,
  );
  for (const cell of [
    screen.getByRole("columnheader", { name: "bots.ai" }),
    screen.getByRole("cell", { name: "one" }),
  ]) {
    expect(cell.classList).toContain("max-md:hidden");
  }
  expect(screen.getByTitle("loa").classList).toContain("truncate");
});

// The name must not take all a wide table has to spare, which put
// what a bot is at more than half way across.
test("the name and what the bot is at keep their share of a wide table", () => {
  render(
    <BotsProvider env={env}>
      <BotsTable groups={[{ rows: [row("loa")] }]} choose={() => {}} />
    </BotsProvider>,
  );
  const head = (name: string) => screen.getByRole("columnheader", { name });
  expect(head("bots.name").classList).toContain("xl:w-[26%]");
  expect(head("bots.state").classList).toContain("xl:w-[38%]");
  expect(screen.getByRole("cell", { name: "loa" }).classList).not.toContain(
    "md:w-full",
  );
});

test.each([
  ["a window short of wide", true, null],
  ["a wide window", false, "bots.ai"],
])("the AI beside an open profile on %s", (_, matches, head) => {
  vi.stubGlobal("matchMedia", () => ({
    matches,
    addEventListener: () => {},
    removeEventListener: () => {},
  }));
  render(
    <BotsProvider env={env}>
      <BotsTable
        groups={[{ rows: [row("loa", { ai: "one" })] }]}
        chosen="loa"
        choose={() => {}}
      />
    </BotsProvider>,
  );
  expect(
    screen.queryByRole("columnheader", { name: "bots.ai" })?.textContent ??
      null,
  ).toBe(head);
  vi.unstubAllGlobals();
});

test("a row is no button where the app opens no profile from it", () => {
  render(
    <BotsProvider env={env}>
      <BotsTable groups={[{ rows: [row("loa")] }]} />
    </BotsProvider>,
  );
  expect(screen.getByRole("cell", { name: "loa" })).toBeTruthy();
  expect(screen.queryByRole("button", { name: "loa" })).toBeNull();
});

test("a bot no longer listed is no longer picked", () => {
  const { result, rerender } = renderHook(({ ids }) => usePicked(ids), {
    initialProps: { ids: ["loa", "rex"] },
  });
  act(() => result.current[1](new Set(["loa", "rex"])));
  rerender({ ids: ["rex"] });
  expect([...result.current[0]]).toEqual(["rex"]);
});

test("the profile panel names its bot and is closed from its bar", () => {
  const close = vi.fn();
  render(
    <BotsProvider env={env}>
      <ProfilePanel name="loa" close={close}>
        body
      </ProfilePanel>
    </BotsProvider>,
  );
  expect(
    screen.getByRole("complementary", { name: "botProfile.label:loa" }),
  ).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "botProfile.close" }));
  expect(close).toHaveBeenCalledOnce();
});

const names = () =>
  screen
    .getAllByRole("row")
    .slice(1)
    .map((line) => line.querySelector("[title]")?.textContent);

test("a column heading sorts by what it says, and again the other way", () => {
  render(
    <BotsProvider env={env}>
      <BotsTable groups={[{ rows: [row("loa"), row("haru"), row("mina")] }]} />
    </BotsProvider>,
  );
  expect(names()).toEqual(["loa", "haru", "mina"]);
  const head = screen.getByRole("button", { name: "bots.name" });
  fireEvent.click(head);
  expect(names()).toEqual(["haru", "loa", "mina"]);
  fireEvent.click(head);
  expect(names()).toEqual(["mina", "loa", "haru"]);
  expect(
    screen
      .getByRole("columnheader", { name: "bots.name" })
      .getAttribute("aria-sort"),
  ).toBe("descending");
});

test("draws nothing over the list to filter it by place", () => {
  render(
    <BotsProvider env={env}>
      <BotsTable
        groups={[
          {
            rows: [
              row("loa", { where: "studio" }),
              row("haru", { where: "home" }),
            ],
          },
        ]}
      />
    </BotsProvider>,
  );
  expect(screen.queryByRole("combobox")).toBeNull();
  expect(names()).toEqual(["loa", "haru"]);
});

test("a row's own menu stands at the row's end, where one has one", () => {
  render(
    <BotsProvider env={env}>
      <BotsTable
        groups={[
          {
            rows: [
              row("loa", { menu: <button type="button">menu:loa</button> }),
              row("rex"),
            ],
          },
        ]}
      />
    </BotsProvider>,
  );
  const menu = screen.getByRole("button", { name: "menu:loa" });
  const cells = menu.closest("tr")!.cells;
  expect(cells[cells.length - 1]).toContain(menu);
  const bare = screen.getByText("rex").closest("tr")!.cells;
  // Still a cell, so a screen reader counts as many as there are heads.
  expect(bare[bare.length - 1].getAttribute("aria-hidden")).toBeNull();
  expect(bare).toHaveLength(screen.getAllByRole("columnheader").length);
});

test("a right click or a held finger on a row opens that row's menu", () => {
  vi.useFakeTimers();
  const opened = vi.fn();
  render(
    <BotsProvider env={env}>
      <BotsTable
        groups={[
          {
            rows: [
              row("loa", {
                menu: (
                  <button type="button" data-more onKeyDown={opened}>
                    menu:loa
                  </button>
                ),
              }),
              row("kai"),
            ],
          },
        ]}
      />
    </BotsProvider>,
  );
  const line = screen.getByText("loa").closest("tr")!;
  fireEvent.contextMenu(line);
  expect(opened).toHaveBeenCalledTimes(1);
  fireEvent.pointerDown(line, { pointerType: "touch" });
  act(() => vi.advanceTimersByTime(600));
  expect(opened).toHaveBeenCalledTimes(2);
  // A row with no menu of its own leaves the browser's.
  expect(fireEvent.contextMenu(screen.getByText("kai").closest("tr")!)).toBe(
    true,
  );
  expect(columns()).toContain("bots.menu");
  vi.useRealTimers();
});
