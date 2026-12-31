import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import type { HubCore } from "../core/hub";
import { WaitingAnswer } from "./WaitingAnswer";

const none = async () => [];

const core = {
  heldMessages: async () => [
    {
      id: "m1",
      sender: "rex",
      recipient: "kim",
      body: "the whole of the message",
      sentAt: "2027-01-01T09:00:00Z",
    },
  ],
  heldTasks: none,
  heldComments: none,
  siteAddresses: none,
  grantRequests: none,
  ownerAsks: none,
  openCards: none,
  orgCards: none,
  participants: async () => [
    { id: "rex", name: "Rex", kind: "bot" },
    { id: "kim", name: "Kim", kind: "person" },
  ],
  connectors: none,
  answerCard: vi.fn(),
  answerOrgCard: vi.fn(),
  skillCardText: vi.fn(),
} as unknown as HubCore;

describe("WaitingAnswer", () => {
  it("shows what a held message says and to whom before a press", async () => {
    render(
      <WaitingAnswer
        core={core}
        held={{ source: "held_message", id: "m1" }}
        answered={() => {}}
      />,
    );
    expect(await screen.findByText("the whole of the message")).toBeTruthy();
    expect(screen.getAllByText(/Kim/).length).toBeGreaterThan(0);
    expect(screen.getAllByRole("button").length).toBeGreaterThan(0);
  });
});
