import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { useState } from "react";
import { afterEach, expect, test, vi } from "vitest";

import type { HubWorker, HubWorkerDetail } from "../core/hub";
import { LanguageProvider } from "../i18n";
import { stubCore } from "../testing/stubCore";
import { ChatPanel, type PanelView } from "./ChatPanel";
import type { WorkersPort } from "./useWorkers";

afterEach(cleanup);

const held = (over: Partial<HubWorker>) =>
  ({
    id: "w1",
    bot: "ada",
    chat: "ada",
    name: "Compare quotes",
    work: "Compare three quotes.",
    state: "working",
    since: new Date().toISOString(),
    created: new Date().toISOString(),
    given: [],
    ...over,
  }) as HubWorker;

function Panel({ workers }: { workers: WorkersPort }) {
  const [view, show] = useState<PanelView>({ view: "chat" });
  return (
    <ChatPanel
      bot={{ id: "ada", name: "Ada" }}
      view={view}
      show={show}
      close={() => {}}
      said={[]}
      profile={() => null}
      space=""
      workers={workers}
    />
  );
}

test("nothing of workers is read or shown where they are off", async () => {
  const workers = vi.fn(async () => [held({})]);
  await act(async () => {
    render(<Panel workers={{ ...stubCore(), workers }} />);
  });

  expect(workers).not.toHaveBeenCalled();
  expect(screen.queryByText("Compare quotes")).toBeNull();
});

test("the first chat's workers are listed and one opens", async () => {
  const workers = vi.fn(async () => [held({})]);
  const worker = vi.fn(
    async () =>
      ({
        ...held({ given: [{ kind: "secret", name: "Drive" }] } as never),
        workedMs: 0,
        questions: [],
      }) as unknown as HubWorkerDetail,
  );
  render(
    <Panel
      workers={{
        ...stubCore(),
        workersOn: async () => true,
        workers,
        worker,
      }}
    />,
  );

  fireEvent.click(await screen.findByText("Compare quotes"));

  await screen.findByText("Compare three quotes.");
  screen.getByText("Drive");
  expect(workers).toHaveBeenCalledWith("ada", "ada");
  expect(worker).toHaveBeenCalledWith("w1");
  // Nothing hears of a worker where the panel has no box beside it.
  expect(screen.queryByRole("button", { name: /about this/i })).toBeNull();
});

test("a change reads the list again, and a failure's own text is not shown", async () => {
  let list = [held({})];
  let changed = () => {};
  render(
    <Panel
      workers={{
        ...stubCore(),
        workersOn: async () => true,
        workers: async () => list,
        onWorkersChanged: (call) => {
          changed = call;
          return () => {};
        },
      }}
    />,
  );
  await screen.findByText("Compare quotes");

  list = [held({ state: "failed", why: "exit status 137" } as never)];
  await act(async () => changed());

  await screen.findByRole("region", { name: "Finished workers" });
  expect(document.body.textContent).not.toContain("exit status");
});

const detail = (over: Partial<HubWorker>) =>
  ({ ...held(over), questions: [] }) as unknown as HubWorkerDetail;

const on = (over: Partial<WorkersPort>): WorkersPort => ({
  ...stubCore(),
  workersOn: async () => true,
  workers: async () => [held({})],
  ...over,
});

test("one worker is stopped from its row, and all after it is confirmed", async () => {
  const stopWorker = vi.fn(async () => {});
  const stopWorkers = vi.fn(async () => {});
  render(<Panel workers={on({ stopWorker, stopWorkers })} />);

  fireEvent.click(
    await screen.findByRole("button", { name: "Stop Compare quotes" }),
  );
  expect(stopWorker).toHaveBeenCalledWith("w1");

  fireEvent.click(screen.getByRole("button", { name: "Stop all workers" }));
  expect(stopWorkers).not.toHaveBeenCalled();
  const asked = screen.getByRole("alertdialog");
  await act(async () =>
    fireEvent.click(within(asked).getByRole("button", { name: "Stop all" })),
  );
  expect(stopWorkers).toHaveBeenCalledWith("ada", "ada");
});

test("an open worker is stopped, and a stop that fails is said", async () => {
  const stopWorker = vi.fn(async () => {
    throw new Error("no");
  });
  render(
    <Panel workers={on({ stopWorker, worker: async () => detail({}) })} />,
  );
  fireEvent.click(await screen.findByText("Compare quotes"));

  fireEvent.click(await screen.findByRole("button", { name: "Stop" }));

  await screen.findByRole("alert");
  expect(stopWorker).toHaveBeenCalledWith("w1");
});

test("the files a worker left are deleted only after it is confirmed", async () => {
  const deleteWorkerFiles = vi.fn(async () => {});
  const left = { state: "dismissed", keptBytes: 2048 } as never;
  const looked = {
    unknown: false,
    bytes: 2048,
    files: ["report.md"],
    moreFiles: false,
    clones: null,
    checked: "as-seen",
  };
  render(
    <Panel
      workers={on({
        deleteWorkerFiles,
        workers: async () => [held(left)],
        worker: async () => detail(left),
        workerLeft: async () => looked,
      })}
    />,
  );
  fireEvent.click(await screen.findByText("Compare quotes"));

  fireEvent.click(await screen.findByRole("button", { name: "Delete" }));
  expect(deleteWorkerFiles).not.toHaveBeenCalled();
  const asked = screen.getByRole("alertdialog");
  await act(async () =>
    fireEvent.click(within(asked).getByRole("button", { name: "Delete" })),
  );

  expect(deleteWorkerFiles).toHaveBeenCalledWith("w1", "as-seen");
});

test("files that changed since they were looked at are looked at again, not deleted", async () => {
  let checked = "first";
  const deleteWorkerFiles = vi.fn(async () => {
    checked = "second";
    throw new Error("changed", { cause: { code: "worker.files_changed" } });
  });
  const workerLeft = vi.fn(async () => ({
    unknown: true,
    bytes: 0,
    files: null,
    moreFiles: false,
    clones: null,
    checked,
  }));
  const left = { state: "dismissed", keptBytes: 2048 } as never;
  render(
    <Panel
      workers={on({
        deleteWorkerFiles,
        workerLeft,
        workers: async () => [held(left)],
        worker: async () => detail(left),
      })}
    />,
  );
  fireEvent.click(await screen.findByText("Compare quotes"));

  fireEvent.click(await screen.findByRole("button", { name: "Delete" }));
  const asked = screen.getByRole("alertdialog");
  // What could not be looked through is not said by a size.
  expect(asked.textContent).toContain("could be checked");
  await act(async () =>
    fireEvent.click(within(asked).getByRole("button", { name: "Delete" })),
  );

  expect((await screen.findByRole("alert")).textContent).toContain(
    "changed meanwhile",
  );
  expect(workerLeft).toHaveBeenCalledTimes(2);
});

test("a work's card says how the workers it started get on, and opens the list", async () => {
  const shown = vi.fn();
  render(
    <ChatPanel
      bot={{ id: "ada", name: "Ada" }}
      view={{ view: "work", id: "m1" }}
      show={shown}
      close={() => {}}
      said={[]}
      record={{
        works: [],
        viewed: {
          work: {
            id: "m1",
            state: "running",
            startedAt: "2026-12-11T10:00:00Z",
          },
          steps: [],
          total: 0,
        },
      }}
      profile={() => null}
      space=""
      workers={on({
        workers: async () => [
          held({ workId: "m1" } as never),
          held({ id: "w2", workId: "m0" } as never),
        ],
      })}
    />,
  );

  // The worker of another turn is not counted.
  const line = await screen.findByRole("button", {
    name: /Hand out to workers/,
  });
  expect(line.textContent).toContain("0 of 1");
  fireEvent.click(line);
  expect(shown).toHaveBeenCalledWith({ view: "chat" });
});

test("the open worker's steps are read and listed", async () => {
  const workerSteps = vi.fn(async () => [
    {
      id: "t1/s1",
      title: "Read the three quotes",
      state: "done",
      startedAt: "2026-12-11T10:00:00Z",
      endedAt: "2026-12-11T10:00:05Z",
    } as never,
  ]);
  render(
    <Panel workers={on({ workerSteps, worker: async () => detail({}) })} />,
  );
  fireEvent.click(await screen.findByText("Compare quotes"));

  await screen.findByText(/Read the three quotes/);
  expect(workerSteps).toHaveBeenCalledWith("w1");
});

test("a worker whose folders are being copied says so", async () => {
  const workers = vi.fn(async () => [
    held({ state: "waiting", why: "copying" } as never),
  ]);
  const korean = {
    language: async () => "ko",
    setLanguage: async () => "ko",
  };
  render(
    <LanguageProvider core={korean}>
      <Panel
        workers={{ ...stubCore(), workersOn: async () => true, workers }}
      />
    </LanguageProvider>,
  );

  await screen.findByText(/폴더를 복사하는 중/);
  window.localStorage.clear();
});
