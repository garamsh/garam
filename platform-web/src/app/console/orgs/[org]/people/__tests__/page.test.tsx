import { screen, within } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { describe, expect, it, vi } from "vitest";

import PeoplePage from "@/app/console/orgs/[org]/people/page";
import { renderServerComponent } from "@/testing/render";
import { API_URL, answerPermissionChecks } from "@/testing/mocks/handlers";
import { server } from "@/testing/setup";

const language = vi.hoisted(() => ({ value: "en" as "en" | "ko" }));
vi.mock("@/lib/locale-server", () => ({
  readLocale: async () => language.value,
}));
vi.mock("next/navigation", () => ({
  notFound: () => {
    throw new Error("NEXT_NOT_FOUND");
  },
  redirect: (url: string) => {
    throw new Error(`NEXT_REDIRECT:${url}`);
  },
}));

const render = (kind?: string) =>
  renderServerComponent(
    PeoplePage({
      params: Promise.resolve({ org: "acme" }),
      searchParams: Promise.resolve({ kind }),
    }),
  );

describe("the People directory", () => {
  it("lists the people and the bots, each linked to their page", async () => {
    language.value = "en";
    await render();

    const list = screen.getByRole("list");
    const person = within(list).getAllByRole("link")[0];
    expect(person).toHaveAttribute(
      "href",
      expect.stringMatching(/^\/console\/orgs\/acme\/people\//),
    );
    expect(
      within(list)
        .getAllByRole("link")
        .some((link) =>
          link.getAttribute("href")?.startsWith("/console/orgs/acme/agents/"),
        ),
    ).toBe(true);
    expect(within(list).getByText("Bot")).toBeInTheDocument();
  });

  it("shows people alone, or bots alone, by the address", async () => {
    await render("people");
    expect(screen.queryByText("Bot")).toBeNull();
  });

  it("shows bots alone", async () => {
    await render("bots");
    const hrefs = within(screen.getByRole("list"))
      .getAllByRole("link")
      .map((link) => link.getAttribute("href"));
    expect(
      hrefs.every((href) => href?.startsWith("/console/orgs/acme/agents/")),
    ).toBe(true);
  });

  it("says a refused list of people, never an empty one", async () => {
    server.use(
      http.get(`${API_URL}/orgs/acme/members`, () =>
        HttpResponse.json(
          { kind: "permission_denied", message: "no" },
          { status: 403 },
        ),
      ),
    );
    await render();

    expect(
      screen.getByText("You can't view this organization's people"),
    ).toBeInTheDocument();
  });

  it("says where the bots could not be read, and lists the people", async () => {
    server.use(
      http.get(`${API_URL}/orgs/acme/agents`, () =>
        HttpResponse.json(
          { kind: "permission_denied", message: "no" },
          { status: 403 },
        ),
      ),
    );
    await render();

    expect(
      screen.getByText("You can't view this organization's bots."),
    ).toBeInTheDocument();
    expect(screen.queryByText("Bot")).toBeNull();
  });

  it("leads to member management only where the server lets the caller invite", async () => {
    server.use(answerPermissionChecks(() => "deny"));
    await render();
    expect(screen.queryByText(/Invite or manage members/)).toBeNull();

    server.use(answerPermissionChecks(() => "allow"));
    await render();
    expect(
      screen.getByRole("link", { name: /Invite or manage members/ }),
    ).toHaveAttribute("href", "/console/orgs/acme/members");
  });

  it("words the page in Korean", async () => {
    language.value = "ko";
    await render();
    expect(
      screen.getByRole("heading", { level: 1, name: /사람/ }),
    ).toBeInTheDocument();
  });
});
