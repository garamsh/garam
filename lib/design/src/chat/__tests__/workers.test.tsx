// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { WorkerList, WorkersLine } from "../workers/list";
import type { Worker, WorkerDetail } from "../workers/model";
import { WorkerView } from "../workers/view";
import { type WorkerSay, whyLine } from "../workers/words";
import type { Say } from "../words";

const say: Say = (word, values) =>
  values ? `${word} ${Object.values(values).join("/")}` : word;
const workerSay: WorkerSay = (word, values) =>
  values ? `${word} ${Object.values(values).join("/")}` : word;
const time = (at: string) => at.slice(11, 16);

const NOW = Date.parse("2026-12-01T09:10:00Z");
const ago = (seconds: number) => new Date(NOW - seconds * 1000).toISOString();

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const worker = (id: string, over: Partial<Worker> = {}): Worker => ({
  id,
  name: id,
  state: "working",
  since: ago(240),
  workedMs: 0,
  ...over,
});

const size = (bytes: number) => `${bytes}B`;
const words = { bot: "로아", say, workerSay, time, size };

function list(
  workers: Worker[],
  ways: { signIn?: (id: string) => void; seeStopSwitch?: () => void } = {},
) {
  const open = vi.fn();
  const stop = vi.fn();
  const stopAll = vi.fn();
  render(
    <WorkerList
      {...words}
      workers={workers}
      open={open}
      stop={stop}
      stopAll={stopAll}
      {...ways}
    />,
  );
  return { open, stop, stopAll };
}

const button = (name: string | RegExp) => screen.getByRole("button", { name });
const absent = (name: string | RegExp) =>
  expect(screen.queryByRole("button", { name })).toBeNull();

describe("the workers of a chat", () => {
  test("draws nothing with no worker", () => {
    list([]);
    expect(screen.queryByRole("region")).toBeNull();
  });

  test("offers a stop on those whose work is not over, and on no other", () => {
    const { stop, open } = list([
      worker("a"),
      worker("b", { state: "waiting", why: "room" }),
      worker("c", { state: "asking" }),
      worker("d", { state: "done" }),
      worker("e", { state: "failed", why: "memory" }),
      worker("f", { state: "stopped", why: "person" }),
      worker("g", { state: "dismissed", why: "lead" }),
    ]);
    for (const name of ["a", "b", "c"])
      expect(button(`worker.stopNamed ${name}`)).toBeTruthy();
    for (const name of ["d", "e", "f", "g"]) absent(`worker.stopNamed ${name}`);
    fireEvent.click(button("worker.stopNamed b"));
    expect(stop).toHaveBeenCalledWith("b");
    expect(open).not.toHaveBeenCalled();
    // The stop is a button of its own, which the keyboard reaches.
    expect(button("worker.stopNamed a").tabIndex).toBe(0);
  });

  test("shows five ended workers until the earlier ones are asked for", () => {
    list([1, 2, 3, 4, 5, 6, 7].map((n) => worker(`w${n}`, { state: "done" })));
    expect(screen.queryByText("w6")).toBeNull();
    fireEvent.click(button("worker.more"));
    expect(screen.getByText("w7")).toBeTruthy();
    absent("worker.more");
  });

  test("stops all only after the person says so a second time", () => {
    const { stopAll } = list([worker("a"), worker("b")]);
    fireEvent.click(button("worker.stopAllNamed"));
    expect(stopAll).not.toHaveBeenCalled();
    expect(screen.getByText("worker.stopAll.title 2")).toBeTruthy();
    fireEvent.click(button("worker.cancel"));
    expect(stopAll).not.toHaveBeenCalled();
    fireEvent.click(button("worker.stopAllNamed"));
    fireEvent.click(button("worker.stopAll"));
    expect(stopAll).toHaveBeenCalledTimes(1);
  });

  test("offers the way out of a wait where the app has one", () => {
    const signIn = vi.fn();
    const seeStopSwitch = vi.fn();
    const { open } = list(
      [
        worker("a", { state: "waiting", why: "sign_in" }),
        worker("b", { state: "waiting", why: "stop_switch" }),
        worker("c", { state: "waiting", why: "room" }),
      ],
      { signIn, seeStopSwitch },
    );
    fireEvent.click(button("worker.signIn"));
    expect(signIn).toHaveBeenCalledWith("a");
    fireEvent.click(button("worker.seeStopSwitch"));
    expect(seeStopSwitch).toHaveBeenCalledTimes(1);
    expect(open).not.toHaveBeenCalled();
  });

  test("offers none where the app has no way", () => {
    list([worker("a", { state: "waiting", why: "sign_in" })]);
    absent("worker.signIn");
  });

  test("counts a working time in whole minutes", () => {
    list([worker("a", { workedMs: 30_000 })]);
    expect(screen.getByText("work.minutes 4")).toBeTruthy();
    expect(screen.queryByText(/work\.seconds/)).toBeNull();
  });
});

describe("why a worker stands so", () => {
  const line = (over: Partial<Worker>) =>
    whyLine(worker("a", over), "로아", workerSay, time, size);

  test.each([
    ["room", "worker.waits.room 로아/가"],
    ["usage_limit", "worker.waits.usage_limit 로아/가"],
    ["sign_in", "worker.waits.sign_in 로아/가"],
    ["stop_switch", "worker.waits.stop_switch 로아/가"],
    ["lead_stopped", "worker.waits.lead_stopped 로아/가"],
    ["copying", "worker.waits.copying 로아/가"],
  ] as const)("says what a worker waits for: %s", (why, said) => {
    expect(line({ state: "waiting", why })).toBe(said);
  });

  test("names the engine to sign in to where it is known", () => {
    expect(line({ state: "waiting", why: "sign_in", engine: "Claude" })).toBe(
      "worker.waits.sign_in_to Claude",
    );
  });

  test("says until when a usage limit holds where that is known", () => {
    expect(
      line({
        state: "waiting",
        why: "usage_limit",
        until: "2026-12-01T15:00:00Z",
      }),
    ).toBe("worker.waits.usage_limit_until 15:00");
  });

  test("says a failure by garam's name for it, by its words, or plainly", () => {
    expect(line({ state: "failed", why: "engine", said: "raw" })).toBe(
      "worker.failed.said worker.failed.engine",
    );
    expect(line({ state: "failed", said: "도면을 못 열었습니다" })).toBe(
      "worker.failed.said 도면을 못 열었습니다",
    );
    expect(line({ state: "failed" })).toBe("worker.failed.unknown");
  });

  test("says who stopped or let a worker go", () => {
    expect(line({ state: "stopped", why: "person" })).toBe(
      "worker.stopped.person 로아/가",
    );
    expect(line({ state: "dismissed", why: "idle" })).toBe(
      "worker.dismissed.idle 로아/가",
    );
    expect(line({ state: "done" })).toBeUndefined();
  });
});

const detail = (over: Partial<WorkerDetail> = {}): WorkerDetail => ({
  ...worker("안내문", { workedMs: 12_000 }),
  work: "행사 안내문을 씁니다.",
  steps: [
    {
      id: "s2",
      label: "초안 쓰기",
      state: "running",
      startedAt: ago(100),
    },
    {
      id: "s1",
      label: "작년 글 읽기",
      state: "done",
      startedAt: ago(200),
      endedAt: ago(197),
    },
  ],
  questions: [
    { id: "q", text: "몇 시인가요?", asked: ago(150), answer: "11시" },
  ],
  given: [
    { id: "1", kind: "secret", name: "사진 저장소" },
    { id: "2", kind: "connector", name: "메일" },
  ],
  ...over,
});

function view(over: Partial<WorkerDetail> = {}) {
  const props = {
    stop: vi.fn(),
    tell: vi.fn(),
    removeFiles: vi.fn(),
    close: vi.fn(),
  };
  render(
    <WorkerView
      {...words}
      {...props}
      worker={detail(over)}
      closeLabel="close"
      size={(bytes) => `${bytes}B`}
    />,
  );
  return props;
}

describe("a worker opened", () => {
  test("lists steps and questions in the order they came, and what it was given by name", () => {
    view();
    const progress = screen.getByRole("region", { name: "worker.progress" });
    const text = progress.textContent ?? "";
    expect(text.indexOf("작년 글 읽기")).toBeLessThan(
      text.indexOf("몇 시인가요?"),
    );
    expect(text.indexOf("몇 시인가요?")).toBeLessThan(
      text.indexOf("초안 쓰기"),
    );
    expect(
      screen.getByRole("region", { name: "worker.secrets" }).textContent,
    ).toContain("사진 저장소");
    expect(
      screen.getByRole("region", { name: "worker.connectors" }).textContent,
    ).toContain("메일");
  });

  test("stops a worker at work and puts it over the next message", () => {
    const { stop, tell } = view();
    fireEvent.click(button("worker.stop"));
    fireEvent.click(button("worker.tell 로아/가"));
    expect(stop).toHaveBeenCalledTimes(1);
    expect(tell).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("textbox")).toBeNull();
  });

  test("offers neither stop nor word about one that was let go", () => {
    view({ state: "dismissed", why: "lead" });
    absent("worker.stop");
    absent(/worker\.tell/);
  });

  test("deletes the unsaved work of an ended one only after asking", () => {
    const { removeFiles } = view({
      state: "dismissed",
      why: "lead",
      kept: 42,
    });
    absent("worker.stop");
    fireEvent.click(button("worker.delete"));
    expect(removeFiles).not.toHaveBeenCalled();
    expect(screen.getByText("worker.delete.line 42B")).toBeTruthy();
    fireEvent.click(button("worker.delete"));
    expect(removeFiles).toHaveBeenCalledTimes(1);
  });

  test("offers no delete for one still at work", () => {
    view({ kept: 42 });
    absent("worker.delete");
  });
});

describe("what a dismissed worker left", () => {
  test("is said with its size after who let it go", () => {
    expect(
      whyLine(
        worker("a", { state: "dismissed", why: "lead", kept: 240 }),
        "로아",
        workerSay,
        time,
        size,
      ),
    ).toBe("worker.kept.after worker.dismissed.lead 로아/가/240B");
  });
});

describe("the line of a work card", () => {
  test("says how many of the workers are done and opens them", () => {
    const open = vi.fn();
    render(
      <WorkersLine
        say={workerSay}
        open={open}
        workers={[worker("a"), worker("b", { state: "done" })]}
      />,
    );
    const line = button(/worker\.split/);
    expect(line.textContent).toContain("worker.split.count 2/1");
    fireEvent.click(line);
    expect(open).toHaveBeenCalledTimes(1);
  });

  test("is not drawn with no worker", () => {
    const { container } = render(
      <WorkersLine say={workerSay} open={() => {}} workers={[]} />,
    );
    expect(container.textContent).toBe("");
  });
});
