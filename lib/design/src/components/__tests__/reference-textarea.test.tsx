import { fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";

import { ReferenceText } from "../reference-text";
import { ReferenceTextarea } from "../reference-textarea";

const labels = { linkPage: "Link a page", mention: "Mention", bot: "bot" };

function Editor({ start = "", keyDown = vi.fn() }) {
  const [text, setText] = useState(start);
  return (
    <ReferenceTextarea
      aria-label="Body"
      value={text}
      onChange={setText}
      onKeyDown={keyDown}
      labels={labels}
      pages={[
        { id: "n1", name: "Deploy recovery", where: "Ops" },
        { id: "n2", name: "Release notes" },
      ]}
      people={[
        { id: "grn:u/ada", name: "Ada" },
        { id: "grn:b/ops", name: "Ops", bot: true },
      ]}
    />
  );
}

const type = (box: HTMLElement, value: string) =>
  fireEvent.change(box, {
    target: { value, selectionStart: value.length, selectionEnd: value.length },
  });

describe("ReferenceTextarea", () => {
  it("links a page picked after #", () => {
    render(<Editor />);
    const box = screen.getByRole("combobox", { name: "Body" });
    type(box, "Fix by #dep");
    expect(screen.getByRole("listbox", { name: "Link a page" })).toBeDefined();
    fireEvent.click(screen.getByRole("option", { name: /Deploy recovery/ }));
    expect((box as HTMLTextAreaElement).value).toBe(
      "Fix by [Deploy recovery](node:n1) ",
    );
    expect(screen.queryByRole("listbox")).toBeNull();
  });

  it("mentions someone with the keyboard, which the composer does not see", () => {
    const keyDown = vi.fn();
    render(<Editor keyDown={keyDown} />);
    const box = screen.getByRole("combobox", { name: "Body" });
    type(box, "ask @");
    expect(screen.getByRole("listbox", { name: "Mention" })).toBeDefined();
    fireEvent.keyDown(box, { key: "ArrowDown" });
    fireEvent.keyDown(box, { key: "Enter" });
    expect((box as HTMLTextAreaElement).value).toBe(
      "ask [@Ops](person:grn:b/ops) ",
    );
    expect(keyDown).not.toHaveBeenCalled();
    fireEvent.keyDown(box, { key: "Enter" });
    expect(keyDown).toHaveBeenCalledOnce();
  });

  it("keeps # then a space at a line's start as a heading, and Escape closes", () => {
    render(<Editor />);
    const box = screen.getByRole("combobox", { name: "Body" });
    type(box, "# ");
    expect(screen.queryByRole("listbox")).toBeNull();
    type(box, "# Plan\n#Re");
    expect(screen.getByRole("listbox")).toBeDefined();
    fireEvent.keyDown(box, { key: "Escape" });
    expect(screen.queryByRole("listbox")).toBeNull();
  });
});

describe("ReferenceText", () => {
  it("draws references as chips and keeps the rest as text", () => {
    render(
      <ReferenceText
        text="See [Deploy](node:n1) with [@Ops](person:grn:b/ops)"
        chip={(r) => <b>{`${r.kind}:${r.name}`}</b>}
      />,
    );
    expect(screen.getByText("node:Deploy").tagName).toBe("B");
    expect(screen.getByText("person:Ops")).toBeDefined();
    expect(screen.getByText("See")).toBeDefined();
  });
});
