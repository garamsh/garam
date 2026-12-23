import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { InboxLetter } from "../reading";

describe("a message read beside the list", () => {
  it("is headed by its subject where it has one", () => {
    render(
      <InboxLetter subject="Holidays" when="Dec 23">
        The office is closed.
      </InboxLetter>,
    );
    expect(screen.getByRole("heading", { name: "Holidays" })).toBeDefined();
    expect(screen.getByRole("article").textContent).toContain(
      "The office is closed.",
    );
  });

  it("has no heading without one", () => {
    render(<InboxLetter when="Dec 23">Done.</InboxLetter>);
    expect(screen.queryByRole("heading")).toBeNull();
  });
});
