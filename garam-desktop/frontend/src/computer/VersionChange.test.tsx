import {
  forgetHanded,
  restore,
  unpack,
  useBusyHands,
  useHanded,
} from "@garam/design/hooks/use-handed";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import * as guard from "./CloseGuard";
import { stubCore } from "../testing/stubCore";
import { useVersionChange, VersionChange } from "./VersionChange";

vi.mock("./CloseGuard", () => ({
  writeAll: vi.fn(async () => true),
  stranded: vi.fn(async () => []),
}));
const writeAll = vi.mocked(guard.writeAll);

const core = () =>
  stubCore({
    installUpdate: vi.fn(async () => {}),
    prepareChange: vi.fn(async () => {}),
    stayOnVersion: vi.fn(async () => {}),
    changeVersion: vi.fn(() => new Promise<void>(() => {})),
  });

function Page({ busy = false }: { busy?: boolean }) {
  const { changing, change, stay } = useVersionChange();
  const [text, setText] = useHanded("note", "");
  useBusyHands(busy);
  return (
    <div data-testid="page" ref={(at) => void (at && (at.scrollTop = 40))}>
      <textarea value={text} onChange={(e) => setText(e.target.value)} />
      <p>stands {changing.at}</p>
      <button onClick={() => change("1.2.0")}>update</button>
      <button onClick={() => change("1.2.0", true)}>install</button>
      <button onClick={stay}>later</button>
      <div data-slot="toaster">a notice</div>
    </div>
  );
}

const press = () => {
  fireEvent.change(screen.getByRole("textbox"), {
    target: { value: "half a wo" },
  });
  fireEvent.click(screen.getByText("update"));
};
const still = () => document.querySelector<HTMLElement>("body > [inert]");

beforeEach(() => writeAll.mockReset().mockResolvedValue(true));
afterEach(() => {
  cleanup();
  forgetHanded();
});

test("the page is given to the new version, and stays on the screen as it was", async () => {
  const c = core();
  render(
    <VersionChange core={c}>
      <Page />
    </VersionChange>,
  );
  press();
  await waitFor(() => expect(c.changeVersion).toHaveBeenCalledOnce());
  const [version, page] = vi.mocked(c.changeVersion).mock.calls[0]!;
  expect(version).toBe("1.2.0");
  // What the picture shows, which nobody reaches.
  expect(still()!.querySelector("textarea")!.value).toBe("half a wo");
  expect(still()!.querySelector('[data-testid="page"]')).not.toBeNull();
  expect(screen.getByRole("status").textContent).toContain("1.2.0");
  // The notices would lie under those words.
  expect(still()!.textContent).not.toContain("a notice");

  cleanup();
  restore(unpack(page));
  render(<Page />);
  expect(screen.getByRole<HTMLTextAreaElement>("textbox").value).toBe(
    "half a wo",
  );
});

test("it waits for what the person has in hand, and lets them stay", async () => {
  const c = core();
  const page = (busy: boolean) => (
    <VersionChange core={c}>
      <Page busy={busy} />
    </VersionChange>
  );
  const { rerender } = render(page(true));
  press();
  await screen.findByText("stands waiting");
  fireEvent.click(screen.getByText("later"));
  await screen.findByText("stands none");
  expect(c.stayOnVersion).toHaveBeenCalledOnce();

  press();
  await screen.findByText("stands waiting");
  expect(c.changeVersion).not.toHaveBeenCalled();
  // The bots work on for as long as it waits.
  expect(c.prepareChange).not.toHaveBeenCalled();
  rerender(page(false));
  await waitFor(() => expect(c.changeVersion).toHaveBeenCalledOnce());
  expect(c.prepareChange).toHaveBeenCalledOnce();
});

test("the bots go on where the person is busy again as they were stopped", async () => {
  const c = core();
  const said: string[] = [];
  let ready = () => {};
  vi.mocked(c.prepareChange).mockImplementation(() => {
    said.push("prepare");
    return new Promise((done) => (ready = done));
  });
  vi.mocked(c.stayOnVersion).mockImplementation(async () => {
    said.push("take back");
  });
  vi.mocked(c.changeVersion).mockImplementation(() => {
    said.push("change");
    return new Promise(() => {});
  });
  const page = (busy: boolean) => (
    <VersionChange core={c}>
      <Page busy={busy} />
    </VersionChange>
  );
  const { rerender } = render(page(false));
  press();
  await waitFor(() => expect(said).toEqual(["prepare"]));
  rerender(page(true));
  ready();
  await screen.findByText("stands waiting");
  await waitFor(() => expect(said).toEqual(["prepare", "take back"]));
  rerender(page(false));
  await waitFor(() => expect(said).toHaveLength(3));
  ready();
  await waitFor(() =>
    expect(said).toEqual(["prepare", "take back", "prepare", "change"]),
  );
});

test("staying while the bots are being stopped leaves them stopped by nothing", async () => {
  const c = core();
  const said: string[] = [];
  let ready = () => {};
  vi.mocked(c.prepareChange).mockImplementation(
    () =>
      new Promise((done) => {
        ready = () => {
          said.push("prepared");
          done();
        };
      }),
  );
  vi.mocked(c.stayOnVersion).mockImplementation(async () => {
    said.push("take back");
  });
  render(
    <VersionChange core={c}>
      <Page />
    </VersionChange>,
  );
  press();
  await waitFor(() => expect(c.prepareChange).toHaveBeenCalled());
  fireEvent.click(screen.getByText("later"));
  ready();
  await waitFor(() => expect(said.at(-1)).toBe("take back"));
  expect(said).toContain("prepared");
  expect(c.changeVersion).not.toHaveBeenCalled();
});

test("a press after staying gives back what the one before stops at last", async () => {
  const c = core();
  const said: string[] = [];
  const ready: (() => void)[] = [];
  vi.mocked(c.prepareChange).mockImplementation(
    () =>
      new Promise((done) => {
        said.push("prepare");
        ready.push(done);
      }),
  );
  vi.mocked(c.stayOnVersion).mockImplementation(async () => {
    said.push("take back");
  });
  const page = (busy: boolean) => (
    <VersionChange core={c}>
      <Page busy={busy} />
    </VersionChange>
  );
  const { rerender } = render(page(false));
  press();
  await waitFor(() => expect(said).toEqual(["prepare"]));
  fireEvent.click(screen.getByText("later"));
  rerender(page(true));
  press();
  await screen.findByText("stands waiting");
  ready[0]!();
  await waitFor(() =>
    expect(said).toEqual(["prepare", "take back", "take back"]),
  );
  rerender(page(false));
  await waitFor(() => expect(said.at(-1)).toBe("prepare"));
  ready[1]!();
  await waitFor(() => expect(c.changeVersion).toHaveBeenCalledOnce());
  expect(said).toHaveLength(4);
});

test("a second press stops the bots once the first gave them back", async () => {
  const c = core();
  const said: string[] = [];
  const ready: (() => void)[] = [];
  vi.mocked(c.prepareChange).mockImplementation(
    () =>
      new Promise((done) => {
        said.push("prepare");
        ready.push(done);
      }),
  );
  vi.mocked(c.stayOnVersion).mockImplementation(async () => {
    said.push("take back");
  });
  render(
    <VersionChange core={c}>
      <Page />
    </VersionChange>,
  );
  press();
  await waitFor(() => expect(said).toEqual(["prepare"]));
  fireEvent.click(screen.getByText("later"));
  press();
  await act(() => new Promise((next) => setTimeout(next, 50)));
  expect(said).toEqual(["prepare", "take back"]);
  ready[0]!();
  await waitFor(() =>
    expect(said).toEqual(["prepare", "take back", "take back", "prepare"]),
  );
});

test("the password is asked before anything is stopped", async () => {
  const c = core();
  vi.mocked(c.installUpdate).mockRejectedValueOnce(new Error("no password"));
  let installed = () => {};
  render(
    <VersionChange core={c}>
      <Page />
    </VersionChange>,
  );
  fireEvent.click(screen.getByText("install"));
  await waitFor(() => expect(c.stayOnVersion).toHaveBeenCalledOnce());
  await screen.findByText("stands none");
  expect(c.prepareChange).not.toHaveBeenCalled();

  vi.mocked(c.installUpdate).mockImplementation(
    () => new Promise((done) => (installed = done)),
  );
  fireEvent.click(screen.getByText("install"));
  await screen.findByText("stands installing");
  expect(c.prepareChange).not.toHaveBeenCalled();
  installed();
  await waitFor(() => expect(c.changeVersion).toHaveBeenCalledOnce());
  expect(c.installUpdate).toHaveBeenCalledWith("1.2.0");
});

test("staying with what cannot be kept changes nothing", async () => {
  writeAll.mockResolvedValue(false);
  const c = core();
  render(
    <VersionChange core={c}>
      <Page />
    </VersionChange>,
  );
  press();
  fireEvent.click(await screen.findByRole("button", { name: "Stay" }));
  await screen.findByText("stands none");
  expect(c.prepareChange).not.toHaveBeenCalled();

  press();
  fireEvent.click(await screen.findByRole("button", { name: "Update anyway" }));
  await waitFor(() => expect(c.changeVersion).toHaveBeenCalledOnce());
});

test("what was typed at the last and is not kept brings the page back", async () => {
  writeAll.mockResolvedValueOnce(true).mockResolvedValue(false);
  const c = core();
  render(
    <VersionChange core={c}>
      <Page />
    </VersionChange>,
  );
  press();
  fireEvent.click(await screen.findByRole("button", { name: "Stay" }));
  await screen.findByText("stands none");
  expect(screen.getByRole<HTMLTextAreaElement>("textbox").value).toBe(
    "half a wo",
  );
  expect(still()).toBeNull();
  expect(c.changeVersion).not.toHaveBeenCalled();
});

test("where no version comes up the window says what to do", async () => {
  const c = core();
  vi.mocked(c.changeVersion).mockRejectedValue(new Error("open it again"));
  render(
    <VersionChange core={c}>
      <Page />
    </VersionChange>,
  );
  await act(async () => press());
  await waitFor(() =>
    expect(screen.getByRole("status").textContent).toBe("open it again"),
  );
});

test("says that the data is being copied, while it is", async () => {
  let tell: (on: boolean) => void = () => {};
  const c = {
    ...core(),
    onDataCopying: (copying: (on: boolean) => void) => {
      tell = copying;
      return () => {};
    },
  };
  render(
    <VersionChange core={c}>
      <Page />
    </VersionChange>,
  );
  press();
  await waitFor(() => expect(c.changeVersion).toHaveBeenCalledOnce());

  const said = () => screen.getAllByRole("status")[0]!.textContent;
  act(() => tell(true));
  expect(said()).toBe("Copying your data…");
  act(() => tell(false));
  expect(said()).toBe("Changing to garam 1.2.0…");
});
