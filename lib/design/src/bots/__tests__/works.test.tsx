// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, test } from "vitest";

import type { Work } from "../../chat/work";
import { BotsProvider } from "../env";
import { BotsTable, type Row } from "../table";

afterEach(cleanup);

const work = (id: string, over: Partial<Work> = {}): Work => ({
  id,
  name: id,
  state: "running",
  startedAt: new Date().toISOString(),
  ...over,
});

const table = (all: Work[]) => {
  const row: Row = {
    id: "b1",
    name: "Roa",
    avatar: null,
    dot: null,
    word: "Working",
    works: { all, say: (word) => word, time: (at) => at },
  };
  return render(
    <BotsProvider env={{ t: (word) => word }}>
      <BotsTable groups={[{ rows: [row] }]} />
    </BotsProvider>,
  );
};

describe("a bot's works in the table", () => {
  test("opens as many rows as the number says", () => {
    table([work("Plan the week"), work("Answer the lease")]);
    const count = screen.getByRole("button", { name: "bots.works" });
    expect(count.textContent).toBe("2");
    expect(screen.queryByText("Plan the week")).toBeNull();
    fireEvent.click(count);
    expect(screen.getAllByRole("listitem")).toHaveLength(2);
  });

  test("has no number for one running and no other", () => {
    table([work("Plan the week")]);
    expect(screen.queryByRole("button", { name: "bots.works" })).toBeNull();
  });
});
