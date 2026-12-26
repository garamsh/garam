import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { StatusFace, StatusMark } from "../status-mark";

function mark(container: HTMLElement): HTMLElement | null {
  return container.querySelector("[data-slot=status-mark]");
}

describe("StatusMark", () => {
  it.each([
    ["online", "bg-ok"],
    ["offline", "bg-input"],
  ] as const)("draws %s as a dot", (status, colour) => {
    const { container } = render(
      <StatusMark kind="bot" status={status} label={status} />,
    );
    expect(mark(container)?.classList).toContain(colour);
    expect(container.querySelector("svg")).toBeNull();
  });

  it("draws work as a ring that stops turning for less motion", () => {
    const { container } = render(
      <StatusMark kind="bot" status="working" label="Working" />,
    );
    const ring = container.querySelector("svg");
    expect(ring?.classList).toContain("animate-spin");
    expect(ring?.classList).toContain("motion-reduce:animate-none");
  });

  it("draws away as online", () => {
    const { container } = render(
      <StatusMark kind="person" status="away" label="Online" />,
    );
    expect(mark(container)?.dataset.status).toBe("online");
  });

  it("says the status in the caller's words", () => {
    const { getByRole } = render(
      <StatusMark kind="person" status="online" label="Online" />,
    );
    expect(getByRole("img", { name: "Online" })).toBeTruthy();
  });

  it.each([undefined, null])("draws nothing for a status %s", (status) => {
    const { container } = render(
      <StatusMark kind="bot" status={status} label="Unknown" />,
    );
    expect(container.innerHTML).toBe("");
  });

  it.each([
    [20, "size-2"],
    [24, "size-2"],
    [28, "size-2.5"],
    [36, "size-2.5"],
    [40, "size-3"],
    [48, "size-3"],
    [64, "size-4"],
  ])("sizes the mark on a %ipx face", (face, size) => {
    const { container } = render(
      <StatusMark kind="bot" status="online" label="Online" face={face} />,
    );
    expect(mark(container)?.classList).toContain(size);
  });

  it("cannot say a person is at work", () => {
    render(
      // @ts-expect-error only a bot is ever at work
      <StatusMark kind="person" status="working" label="Working" />,
    );
  });
});

describe("StatusFace", () => {
  it("keeps the face where the status is not known", () => {
    const { container, getByText } = render(
      <StatusFace kind="person" size={32} label="Unknown">
        Kim
      </StatusFace>,
    );
    expect(getByText("Kim")).toBeTruthy();
    expect(mark(container)).toBeNull();
  });

  it("puts the mark on the face's corner", () => {
    const { container } = render(
      <StatusFace kind="bot" status="offline" size={32} label="Offline">
        face
      </StatusFace>,
    );
    expect(mark(container)?.classList).toContain("size-2.5");
    expect(mark(container)?.classList).toContain("absolute");
  });
});
