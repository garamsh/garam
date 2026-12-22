import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import { InboxRowBody } from "../inbox";

afterEach(cleanup);

describe("a row of the Inbox", () => {
  it("says a sender that is its own organization once", () => {
    render(
      <InboxRowBody
        avatar={null}
        title="Notice"
        sender="Acme"
        organization="Acme"
      />,
    );
    expect(screen.getAllByText("Acme")).toHaveLength(1);
  });

  it("names the organization beside another sender", () => {
    render(
      <InboxRowBody
        avatar={null}
        title="Notice"
        sender="Loa"
        organization="Acme"
      />,
    );
    expect(screen.getByText("Acme")).toBeInTheDocument();
  });
});
