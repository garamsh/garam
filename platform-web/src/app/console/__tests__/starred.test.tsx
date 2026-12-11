import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { StarButton } from "@/app/console/_components/star-button";
import { StarredGroup } from "@/app/console/_components/starred-group";
import { SidebarProvider } from "@garam/design/ui/sidebar";
import { TooltipProvider } from "@garam/design/ui/tooltip";
import { stubLocalStorage } from "@garam/design/testing/storage";

vi.mock("next/navigation", () => ({
  usePathname: () => "/console/orgs/acme/agents/a1",
}));

function renderStarred() {
  render(
    <TooltipProvider>
      <SidebarProvider>
        <StarButton org="acme" id="a1" name="Reviewer" />
        <StarredGroup orgs={[{ slug: "acme", name: "Acme" }]} />
      </SidebarProvider>
    </TooltipProvider>,
  );
}

describe("starred bots", () => {
  beforeEach(() => {
    stubLocalStorage();
    window.localStorage.clear();
  });

  it("lists a starred bot in the sidebar and takes it out again", async () => {
    const user = userEvent.setup();
    renderStarred();
    expect(screen.getByText("Star a bot to keep it here.")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Star Reviewer" }));

    expect(screen.getByRole("link", { name: /Reviewer/ })).toHaveAttribute(
      "href",
      "/console/orgs/acme/agents/a1",
    );
    expect(screen.queryByText("Star a bot to keep it here.")).toBeNull();

    await user.click(screen.getByRole("button", { name: "Unstar Reviewer" }));

    expect(screen.queryByRole("link", { name: /Reviewer/ })).toBeNull();
  });

  it("folds the group away", async () => {
    const user = userEvent.setup();
    renderStarred();

    await user.click(screen.getByRole("button", { name: "Starred" }));

    expect(screen.queryByText("Star a bot to keep it here.")).toBeNull();
  });
});
