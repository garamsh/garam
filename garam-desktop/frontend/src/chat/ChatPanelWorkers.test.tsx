import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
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

test("the first chat's workers are listed and one opens, with nothing to stop it by", async () => {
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
  expect(screen.queryByRole("button", { name: /stop|tell/i })).toBeNull();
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
