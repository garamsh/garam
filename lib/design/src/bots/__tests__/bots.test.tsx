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
});

test("a narrow screen leaves the AI to the profile and gives a name two lines", () => {
  render(
    <BotsProvider env={env}>
      <BotsTable groups={[{ rows: [row("loa", { ai: "one" })] }]} />
    </BotsProvider>,
  );
  for (const cell of [
    screen.getByRole("columnheader", { name: "bots.ai" }),
    screen.getByRole("cell", { name: "one" }),
  ]) {
    expect(cell.classList).toContain("max-sm:hidden");
  }
  expect(screen.getByTitle("loa").classList).toContain("line-clamp-2");
});

test("a row is no button where the app opens no profile from it", () => {
  render(
    <BotsProvider env={env}>
      <BotsTable groups={[{ rows: [row("loa")] }]} />
    </BotsProvider>,
  );
  expect(screen.getByRole("cell", { name: "loa" })).toBeTruthy();
  expect(screen.queryByRole("button")).toBeNull();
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
