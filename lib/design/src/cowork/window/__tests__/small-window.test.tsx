import { fireEvent, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { mount } from "../../../testing/cowork";
import { type Opener, SmallWindow } from "../small-window";
import { useUnsent } from "../unsent";

function Reply({ about }: { about: string }) {
  const { text, setText } = useUnsent(about);
  return (
    <textarea
      aria-label="reply"
      value={text}
      onChange={(e) => setText(e.target.value)}
    />
  );
}

function Page({ about = "one", extra }: { about?: string; extra?: boolean }) {
  const [opener, setOpener] = useState<Opener | null>(null);
  return (
    <article>
      <button
        type="button"
        onClick={(e) => setOpener({ element: e.currentTarget })}
      >
        line
      </button>
      <p>words of the page</p>
      <input aria-label="another line" />
      {opener && (
        <SmallWindow
          label="a task"
          opener={opener}
          close={() => setOpener(null)}
        >
          <button type="button">first</button>
          <Reply about={about} />
          {extra && (
            <input role="combobox" aria-expanded aria-controls="x" readOnly />
          )}
        </SmallWindow>
      )}
    </article>
  );
}

const line = () => screen.getByRole("button", { name: "line" });
const shown = () => screen.queryByRole("dialog", { name: "a task" });

afterEach(() => vi.restoreAllMocks());

describe("the small window", () => {
  it("opens with the focus in it and leaves the page as it is", async () => {
    const user = userEvent.setup();
    const { container } = mount(<Page />);
    const before = container.innerHTML;
    await user.click(line());
    expect(shown()).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "first" })).toHaveFocus();
    // Nothing of the page is dimmed, moved, hidden or shut off.
    expect(container.innerHTML).toBe(before);
    expect(document.querySelector("[data-slot=dialog-overlay]")).toBeNull();
    expect(document.body.style.pointerEvents).toBe("");
  });

  it("is put beside the page's column once it is drawn", async () => {
    const user = userEvent.setup();
    mount(<Page />);
    vi.spyOn(
      screen.getByRole("article"),
      "getBoundingClientRect",
    ).mockReturnValue(new DOMRect(100, 0, 400, 600));
    await user.click(line());
    expect(shown()).toHaveStyle({ left: "516px", top: "16px" });
  });

  it("is opened, walked and closed from the keyboard alone, and gives the focus back", async () => {
    const user = userEvent.setup();
    mount(<Page />);
    line().focus();
    await user.keyboard("{Enter}");
    await user.tab();
    expect(screen.getByLabelText("reply")).toHaveFocus();
    await user.keyboard("{Escape}");
    expect(shown()).toBeNull();
    await waitFor(() => expect(line()).toHaveFocus());
  });

  it("closes on a press outside it, and not on one inside", async () => {
    const user = userEvent.setup();
    mount(<Page />);
    await user.click(line());
    await user.click(screen.getByLabelText("reply"));
    expect(shown()).toBeInTheDocument();
    await user.click(screen.getByText("words of the page"));
    expect(shown()).toBeNull();
    await waitFor(() => expect(line()).toHaveFocus());
  });

  it("leaves the focus where a press outside put it", async () => {
    const user = userEvent.setup();
    mount(<Page />);
    await user.click(line());
    await user.click(screen.getByLabelText("another line"));
    expect(shown()).toBeNull();
    // The window gives the focus back a turn after it closes.
    await new Promise((done) => setTimeout(done, 20));
    expect(screen.getByLabelText("another line")).toHaveFocus();
  });

  it("stays open while the page beside it is written in", async () => {
    const user = userEvent.setup();
    mount(<Page />);
    await user.click(line());
    screen.getByLabelText("another line").focus();
    await user.keyboard("typed");
    expect(screen.getByLabelText("another line")).toHaveValue("typed");
    expect(shown()).toBeInTheDocument();
  });

  it("holds what was being written when it is opened again, for that thing alone", async () => {
    const user = userEvent.setup();
    const { unmount } = mount(<Page about="kept" />);
    await user.click(line());
    await user.type(screen.getByLabelText("reply"), "half a rep");
    await user.keyboard("{Escape}");
    await user.click(line());
    expect(screen.getByLabelText("reply")).toHaveValue("half a rep");
    unmount();
    mount(<Page about="another" />);
    await user.click(line());
    expect(screen.getByLabelText("reply")).toHaveValue("");
  });

  it("leaves Escape to a character being composed and to a list open in it", async () => {
    const user = userEvent.setup();
    mount(<Page extra />);
    await user.click(line());
    fireEvent.keyDown(screen.getByLabelText("reply"), {
      key: "Escape",
      isComposing: true,
    });
    expect(shown()).toBeInTheDocument();
    fireEvent.keyDown(screen.getByRole("combobox"), { key: "Escape" });
    expect(shown()).toBeInTheDocument();
    fireEvent.keyDown(screen.getByLabelText("reply"), { key: "Escape" });
    expect(shown()).toBeNull();
  });

  it("fills a narrow screen and has a button to close it there", async () => {
    const wide = window.matchMedia("");
    vi.spyOn(window, "matchMedia").mockReturnValue({ ...wide, matches: true });
    const user = userEvent.setup();
    mount(<Page />);
    await user.click(line());
    expect(shown()).toHaveClass("inset-0");
    const button = screen.getByRole("button", { name: "close" });
    expect(button).toHaveClass("touch:size-11");
    await user.click(button);
    expect(shown()).toBeNull();
    await waitFor(() => expect(line()).toHaveFocus());
  });
});
