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
import { stubCore } from "./stubCore";
import { useVersionChange, VersionChange } from "./VersionChange";

vi.mock("./CloseGuard", () => ({
  writeAll: vi.fn(async () => true),
  stranded: vi.fn(async () => []),
}));
const writeAll = vi.mocked(guard.writeAll);

const core = () =>
  stubCore({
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
  rerender(page(false));
  await waitFor(() => expect(c.changeVersion).toHaveBeenCalledOnce());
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
