// @vitest-environment jsdom
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { listedWorks, rowCount, type Work, type WorkStep } from "../work";
import { WorkCard, WorkLine } from "../work-card";
import { WorkRecord, WorkRows } from "../work-rows";
import { WorkStepView } from "../work-step";
import type { Say } from "../words";

const say: Say = (word, values) =>
  values ? `${word} ${Object.values(values).join("/")}` : word;

const NOW = Date.parse("2026-12-01T09:10:00Z");
const ago = (seconds: number) => new Date(NOW - seconds * 1000).toISOString();

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(NOW);
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const work = (over: Partial<Work> = {}): Work => ({
  id: "w1",
  name: "Run the payment tests",
  state: "running",
  startedAt: ago(48),
  ...over,
});

const step = (id: string, over: Partial<WorkStep> = {}): WorkStep => ({
  id,
  kind: "read",
  subject: `/work/${id}.yaml`,
  state: "done",
  startedAt: ago(30),
  endedAt: ago(28),
  ...over,
});

describe("the card of a work in hand", () => {
  test("shows the newest five steps and counts those before", () => {
    const steps = ["a", "b", "c", "d", "e", "f"].map((id) => step(id));
    render(<WorkCard work={work()} steps={steps} total={9} say={say} />);
    expect(screen.queryByText("a.yaml")).toBeNull();
    expect(screen.getByText("b.yaml")).toBeTruthy();
    expect(screen.getByText("work.earlier 4")).toBeTruthy();
  });

  test("says a step by the call's phrase before the kind's word", () => {
    render(
      <WorkCard
        work={work()}
        steps={[
          step("a", { label: "Read the settings" }),
          step("b"),
          step("c", { kind: "other", title: "Lookup", subject: undefined }),
          step("d", { kind: undefined, subject: undefined }),
        ]}
        say={say}
      />,
    );
    expect(screen.getByText("Read the settings")).toBeTruthy();
    expect(screen.getByText("step.read")).toBeTruthy();
    expect(screen.getByText("Lookup")).toBeTruthy();
    expect(screen.getByText("work.working")).toBeTruthy();
  });

  test("names a work its bot did not by the person's first line", () => {
    render(
      <WorkCard
        work={work({ name: undefined })}
        steps={[]}
        asked="Why did payments fail?"
        say={say}
      />,
    );
    expect(screen.getByText("Why did payments fail?")).toBeTruthy();
  });

  test("says there is no news once three minutes have passed", () => {
    render(<WorkCard work={work({ newsAt: ago(179) })} steps={[]} say={say} />);
    expect(screen.getByRole("status").textContent).toBe("");
    act(() => vi.advanceTimersByTime(1000));
    expect(screen.getByRole("status").textContent).toBe("work.quiet 3");
    // The minutes shown go on; what was read aloud is not said again.
    act(() => vi.advanceTimersByTime(60_000));
    expect(screen.getByText("work.quiet 4")).toBeTruthy();
    expect(screen.getByRole("status").textContent).toBe("work.quiet 3");
  });

  test("says the place is gone rather than that there is no news", () => {
    render(
      <WorkCard
        work={work({ newsAt: ago(600) })}
        steps={[]}
        disconnected
        say={say}
      />,
    );
    expect(screen.getByRole("status").textContent).toBe("work.disconnected");
  });

  test("counts the time on, and folds its steps away", () => {
    render(<WorkCard work={work()} steps={[step("a")]} say={say} />);
    expect(screen.getByText("work.seconds 48")).toBeTruthy();
    act(() => vi.advanceTimersByTime(12_000));
    expect(screen.getByText("work.minutes 1")).toBeTruthy();
    fireEvent.click(
      screen.getByRole("button", { name: /Run the payment tests/ }),
    );
    expect(screen.getByText("a.yaml").closest("ul")?.hidden).toBe(true);
  });
});

describe("an ended work", () => {
  test("is a line that opens its steps", () => {
    const open = vi.fn();
    render(
      <WorkLine
        work={work({ state: "stopped", endedAt: ago(0) })}
        total={4}
        say={say}
        open={open}
      />,
    );
    fireEvent.click(screen.getByRole("button"));
    expect(open).toHaveBeenCalled();
    expect(screen.getByRole("button").textContent).toBe(
      "work.stoppedwork.stepCount 4work.seconds 48",
    );
  });
});

describe("a work of one step", () => {
  test("is counted in the word for one", () => {
    render(
      <WorkLine
        work={work({ state: "done", endedAt: ago(0) })}
        total={1}
        say={say}
      />,
    );
    expect(screen.getByText("work.stepCountOne 1")).toBeVisible();
  });
});

describe("what cannot be pressed or still waits", () => {
  test("has no arrow on a line that opens nothing", () => {
    const { container } = render(
      <WorkLine
        work={work({ state: "done", endedAt: ago(0) })}
        total={0}
        say={say}
        open={() => {}}
      />,
    );
    expect(screen.queryByRole("button")).toBeNull();
    // The state's mark alone.
    expect(container.querySelectorAll("svg")).toHaveLength(1);
  });

  test("counts on how long a work has waited", () => {
    render(<WorkCard work={work({ state: "waiting" })} steps={[]} say={say} />);
    act(() => vi.advanceTimersByTime(12_000));
    expect(screen.getByText("work.minutes 1")).toBeTruthy();
  });
});

describe("one step", () => {
  test("shows its command and output, and where the middle was left out", () => {
    render(
      <WorkStepView
        step={step("a", {
          kind: "command",
          command: "pnpm test",
          subject: undefined,
          output: "headtail",
          outputCut: { at: 4, bytes: 108 },
        })}
        say={say}
      />,
    );
    expect(document.querySelector("pre")?.textContent).toBe(
      "pnpm test\nhead\nwork.omitted 100\ntail",
    );
  });

  test("names its output box, which takes the focus", () => {
    render(<WorkStepView step={step("a", { output: "ok" })} say={say} />);
    const box = screen.getByRole("region", { name: "work.output" });
    expect(box.tabIndex).toBe(0);
  });

  test("shows a command once, in its box", () => {
    render(
      <WorkStepView
        step={step("a", { kind: "command", command: "pnpm test" })}
        say={say}
      />,
    );
    expect(screen.getAllByText("pnpm test")).toHaveLength(1);
  });

  test("says that a running command's output comes at its end", () => {
    render(
      <WorkStepView
        step={step("a", { state: "running", endedAt: undefined })}
        say={say}
      />,
    );
    expect(screen.getByText("work.outputAtEnd")).toBeTruthy();
  });

  test("says that an output is no longer kept", () => {
    render(
      <WorkStepView step={step("a", { outputCut: { bytes: 10 } })} say={say} />,
    );
    expect(screen.getByText("work.outputGone")).toBeTruthy();
  });
});

test("says a command step's time over its box", () => {
  const { container } = render(
    <WorkStepView
      step={step("a", { kind: "command", command: "pnpm test" })}
      say={say}
    />,
  );
  expect(container.textContent).toContain("work.seconds 2");
});

test("draws a record's first 50 works and the rest once asked", () => {
  const works = Array.from({ length: 52 }, (_, n) => work({ id: `w${n}` }));
  render(<WorkRecord works={works} say={say} open={() => {}} />);
  expect(screen.getAllByRole("listitem")).toHaveLength(50);
  fireEvent.click(screen.getByRole("button", { name: "work.more" }));
  expect(screen.getAllByRole("listitem")).toHaveLength(52);
  expect(screen.queryByRole("button", { name: "work.more" })).toBeNull();
});

describe("a bot's works in a list", () => {
  const listed = (works: Work[]) => listedWorks(works, NOW);

  test("lists what runs, what waits and what ended within the hour", () => {
    const rows = listed([
      work({ id: "run" }),
      work({ id: "wait", state: "waiting" }),
      work({ id: "new", state: "done", endedAt: ago(3599) }),
      work({ id: "old", state: "done", endedAt: ago(3600) }),
    ]);
    expect(rows.map((one) => one.id)).toEqual(["run", "wait", "new"]);
    expect(rowCount(rows)).toBe(3);
  });

  test("stands the ended works under those that run and wait", () => {
    const rows = listed([
      work({ id: "new", state: "done", endedAt: ago(1) }),
      work({ id: "run" }),
      work({ id: "wait", state: "waiting" }),
    ]);
    expect(rows.map((one) => one.id)).toEqual(["run", "wait", "new"]);
  });

  test("has no number for one running and no other", () => {
    expect(rowCount([work()])).toBe(0);
    expect(rowCount([work({ state: "done", endedAt: ago(1) })])).toBe(1);
  });

  test("says an ended work's time alone", () => {
    render(
      <WorkRows
        works={[work({ state: "done", endedAt: ago(1) })]}
        say={say}
        time={() => "14:29"}
      />,
    );
    expect(screen.getByRole("listitem").textContent).toBe(
      "Run the payment tests14:29",
    );
  });

  test("says of a waiting work that it waits", () => {
    render(
      <WorkRows
        works={[work({ name: undefined, state: "waiting" })]}
        say={say}
        time={(at) => at}
      />,
    );
    expect(screen.getByRole("listitem").textContent).toBe("work.waiting");
  });
});

test("says there is no news once to a screen reader", () => {
  render(<WorkCard work={work({ newsAt: ago(240) })} steps={[]} say={say} />);
  const shown = screen.getByText("work.quiet 4");
  expect(shown.getAttribute("aria-hidden")).toBe("true");
});

test("lists every step where asked to", () => {
  const steps = ["a", "b", "c", "d", "e", "f"].map((id) => step(id));
  render(<WorkCard work={work()} steps={steps} say={say} all />);
  expect(screen.getByText("a.yaml")).toBeTruthy();
  expect(screen.queryByText(/work\.earlier/)).toBeNull();
});

test("says of a work being stopped that it is stopping, in a row and in the record", () => {
  render(
    <>
      <WorkRows
        works={[work({ state: "waiting", stopping: true })]}
        say={say}
        time={(at) => at}
      />
      <WorkRecord
        works={[work({ stopping: true })]}
        say={say}
        open={() => {}}
      />
    </>,
  );
  const [row, record] = screen.getAllByRole("listitem");
  expect(row.textContent).toContain("work.stopping");
  expect(record.textContent).toContain("work.stopping");
});
