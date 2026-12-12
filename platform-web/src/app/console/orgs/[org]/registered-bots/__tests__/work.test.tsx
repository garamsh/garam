import { screen, within } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { describe, expect, it, vi } from "vitest";

import RegisteredBotPage from "@/app/console/orgs/[org]/registered-bots/[bot]/page";
import { LocaleProvider } from "@/lib/messages/locale-context";
import { TooltipProvider } from "@garam/design/ui/tooltip";
import { API_URL, answerPermissionChecks } from "@/testing/mocks/handlers";
import { renderServerComponent } from "@/testing/render";
import { server } from "@/testing/setup";

import { ACTIVE, REQUESTED } from "./fixtures";

vi.mock("@/lib/locale-server", () => ({ readLocale: async () => "en" }));
vi.mock("next/cache", () => ({ revalidatePath: () => {} }));
vi.mock("next/navigation", () => ({
  usePathname: () => "/console/orgs/acme/registered-bots/rex",
  useRouter: () => ({ push: () => {}, refresh: () => {} }),
}));

const item = (id: string, title: string) => ({
  id,
  assignee: ACTIVE.grn,
  givenBy: "grn:root/iam/user/someone-else",
  title,
  state: "working",
  createdAt: "2026-12-13T00:00:00Z",
  updatedAt: "2026-12-13T00:00:00Z",
});

const renderOne = (bot: string) =>
  renderServerComponent(
    RegisteredBotPage({ params: Promise.resolve({ org: "acme", bot }) }),
    {
      wrapper: ({ children }) => (
        <LocaleProvider locale="en">
          <TooltipProvider>{children}</TooltipProvider>
        </LocaleProvider>
      ),
    },
  );

describe("a registered bot's presence and Working on", () => {
  it("shows the bot's dot and what it was given, asking for it alone", async () => {
    let asked = "";
    server.use(
      http.get(`${API_URL}/orgs/acme/registered-bots/rex`, () =>
        HttpResponse.json(ACTIVE),
      ),
      http.get(`${API_URL}/orgs/acme/work-items`, ({ request }) => {
        asked = new URL(request.url).searchParams.get("assignee") ?? "";
        return HttpResponse.json({ items: [item("w1", "Review the release")] });
      }),
      http.get(`${API_URL}/orgs/acme/presence`, () =>
        HttpResponse.json({
          entries: [
            {
              who: ACTIVE.grn,
              status: "online",
              seenAt: "2026-12-13T00:00:00Z",
            },
          ],
        }),
      ),
      answerPermissionChecks(() => "allow"),
    );
    await renderOne("rex");

    expect(asked).toBe(ACTIVE.grn);
    expect(screen.getByText("Online")).toBeInTheDocument();
    const section = screen.getByRole("region", { name: "Working on" });
    expect(within(section).getByText("Review the release")).toBeVisible();
    expect(
      within(section).getByRole("button", { name: "Give work" }),
    ).toBeVisible();
  });

  it("says a refused presence read, never offline", async () => {
    server.use(
      http.get(`${API_URL}/orgs/acme/registered-bots/rex`, () =>
        HttpResponse.json(ACTIVE),
      ),
      http.get(`${API_URL}/orgs/acme/work-items`, () =>
        HttpResponse.json({ items: [] }),
      ),
      http.get(`${API_URL}/orgs/acme/presence`, () =>
        HttpResponse.json(
          { kind: "permission_denied", message: "no" },
          { status: 403 },
        ),
      ),
      answerPermissionChecks(() => "allow"),
    );
    await renderOne("rex");

    expect(screen.getByText("You can't see who is online.")).toBeVisible();
    expect(screen.queryByText("Offline")).toBeNull();
  });

  it("asks for neither where the registration is not active yet", async () => {
    const asked: string[] = [];
    server.use(
      http.get(`${API_URL}/orgs/acme/registered-bots/ivy`, () =>
        HttpResponse.json(REQUESTED),
      ),
      http.get(`${API_URL}/orgs/acme/work-items`, () => {
        asked.push("work");
        return HttpResponse.json({ items: [] });
      }),
      http.get(`${API_URL}/orgs/acme/presence`, () => {
        asked.push("presence");
        return HttpResponse.json({ entries: [] });
      }),
      answerPermissionChecks(() => "allow"),
    );
    await renderOne("ivy");

    expect(asked).toEqual([]);
    expect(screen.queryByRole("region", { name: "Working on" })).toBeNull();
  });
});
