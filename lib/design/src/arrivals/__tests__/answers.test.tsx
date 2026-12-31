import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { HeldFor } from "../../hooks/use-held";
import { Answers } from "../answers";

const drawn = (row: string | undefined, send = vi.fn(async () => {})) => (
  <HeldFor account="sam">
    {row && (
      <Answers
        key={row}
        about={row}
        line={{ label: "Reply", send }}
        why={String}
        sent={() => {}}
      />
    )}
  </HeldFor>
);

const box = () => screen.getByRole<HTMLInputElement>("textbox");

describe("a line written to a row", () => {
  it("is kept while the screen is left, and dropped once sent", async () => {
    const view = render(drawn("a"));
    await userEvent.type(box(), "half a line");

    view.rerender(drawn("b"));
    expect(box().value).toBe("");

    view.rerender(drawn(undefined));
    view.rerender(drawn("a"));
    expect(box().value).toBe("half a line");

    await userEvent.type(box(), "{Enter}");
    view.rerender(drawn(undefined));
    view.rerender(drawn("a"));
    expect(box().value).toBe("");
  });
});
