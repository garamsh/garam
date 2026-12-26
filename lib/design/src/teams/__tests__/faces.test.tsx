import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { TeamsProvider, type TeamsEnv } from "../env";
import { Face } from "../faces";

const env = {
  t: (word: string) => word,
  looks: new Map(),
} as unknown as TeamsEnv;

const show = (statusLabel?: string) =>
  render(
    <TeamsProvider env={env}>
      <Face
        person={{
          id: "b1",
          name: "Desk",
          bot: true,
          status: "offline",
          statusLabel,
        }}
        size={34}
      />
    </TeamsProvider>,
  );

describe("a face's status mark", () => {
  it("is called what the app says of why it stands", () => {
    show("Stopped");

    expect(screen.getByRole("img", { name: "Stopped" })).toBeInTheDocument();
  });

  it("is called the status's word otherwise", () => {
    show();

    expect(
      screen.getByRole("img", { name: "team.status.offline" }),
    ).toBeInTheDocument();
  });
});
