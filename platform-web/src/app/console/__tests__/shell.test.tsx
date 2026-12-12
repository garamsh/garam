import { render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ReportOrgShell } from "@/app/console/_components/org-shell";
import { ShellList } from "@/app/console/_components/shell-list";
import { ShellRail } from "@/app/console/_components/shell-rail";
import { LocaleProvider } from "@/lib/messages/locale-context";
import type { OrgRole } from "@/app/console/_components/org-role";

const path = vi.hoisted(() => ({ current: "/console/orgs/acme" }));

vi.mock("next/navigation", () => ({
  usePathname: () => path.current,
  useRouter: () => ({ push: () => {} }),
}));
vi.mock("@/features/auth/actions", () => ({ logOut: vi.fn() }));
vi.mock("@/lib/set-locale", () => ({ setLocale: vi.fn() }));

const orgs = [
  { slug: "acme", name: "Acme" },
  { slug: "beta", name: "Beta" },
];

function renderList(
  role: OrgRole | null,
  hidden: readonly string[] = [],
  locale: "en" | "ko" = "en",
) {
  return render(
    <LocaleProvider locale={locale}>
      <ReportOrgShell
        org="acme"
        name="Acme"
        user={null}
        role={role}
        hidden={hidden}
      />
      <ShellList orgs={orgs} />
    </LocaleProvider>,
  );
}

beforeEach(() => {
  path.current = "/console/orgs/acme";
});

describe("the rail", () => {
  it("links each organization and marks the one on screen", () => {
    path.current = "/console/orgs/beta/people";
    render(
      <LocaleProvider locale="en">
        <ShellRail orgs={orgs} nickname="sauce" />
      </LocaleProvider>,
    );

    expect(screen.getByRole("link", { name: "Beta" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(screen.getByRole("link", { name: "Acme" })).not.toHaveAttribute(
      "aria-current",
    );
    expect(
      screen.getByRole("link", { name: "Join or create an organization" }),
    ).toHaveAttribute("href", "/console/orgs");
  });

  it("keeps the account reachable when the organizations were not read", () => {
    render(
      <LocaleProvider locale="ko">
        <ShellRail orgs={null} nickname={null} />
      </LocaleProvider>,
    );

    expect(screen.getByRole("button", { name: "내 계정" })).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "조직 참여 또는 만들기" }),
    ).toBeInTheDocument();
  });
});

describe("the list column", () => {
  it("opens on the organization's menu with Admin for an administrator", () => {
    renderList("admin");

    const menu = screen.getByRole("list", { name: "Menu" });
    expect(
      within(menu)
        .getAllByRole("link")
        .map((link) => link.textContent),
    ).toEqual(["Bots", "People", "Admin"]);
    expect(within(menu).getByRole("link", { name: "Bots" })).toHaveAttribute(
      "href",
      "/console/orgs/acme/agents",
    );
  });

  it("leaves Admin out for a member", () => {
    renderList("member");

    expect(
      screen.queryByRole("link", { name: "Admin" }),
    ).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "People" })).toBeInTheDocument();
  });

  it("drills into an entry and goes back to the menu", async () => {
    path.current = "/console/orgs/acme/registered-bots";
    renderList("owner");

    const back = screen.getByRole("link", { name: "Back to the menu" });
    expect(back).toHaveTextContent("Bots");
    expect(back).toHaveAttribute("href", "/console/orgs/acme");
    expect(
      screen.getByRole("link", { name: "Registered bots" }),
    ).toHaveAttribute("aria-current", "page");
    expect(screen.getByRole("link", { name: "New bot" })).toHaveAttribute(
      "href",
      "/console/orgs/acme/agents/new",
    );
  });

  it("leaves out a list the server denies the caller", () => {
    path.current = "/console/orgs/acme/settings";
    renderList("owner", ["audit", "places"]);

    const list = screen.getByRole("list", { name: "Admin" });
    const labels = within(list)
      .getAllByRole("link")
      .map((l) => l.textContent);
    expect(labels).not.toContain("Access log");
    expect(labels).not.toContain("Places");
    expect(labels).toContain("Groups");
  });

  it("is worded in Korean", () => {
    renderList("admin", [], "ko");

    expect(screen.getByRole("link", { name: "봇" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "관리" })).toBeInTheDocument();
  });

  it("is absent outside an organization", () => {
    path.current = "/console/orgs";
    renderList("owner");

    expect(screen.queryByRole("complementary")).not.toBeInTheDocument();
  });
});

describe("the list column of an organization the caller does not hold", () => {
  it("offers no menu", () => {
    path.current = "/console/orgs/gone";
    renderList("owner");

    expect(
      screen.queryByRole("link", { name: "Bots" }),
    ).not.toBeInTheDocument();
  });
});
