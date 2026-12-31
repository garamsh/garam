import type { Core } from "../core/place";
import { stubAccount } from "../testing/stubAccount";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Groups } from "../orgs/Groups";
import { LanguageProvider } from "../i18n";
import { JoinOrg } from "../orgs/JoinOrg";
import { Membership } from "../orgs/Membership";
import { OrgHere } from "../orgs/OrgHere";
import { Profile } from "../auth/Profile";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const korean = (screen: React.ReactNode) => {
  localStorage.setItem("garam-desktop:language", "ko");
  return render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      {screen}
    </LanguageProvider>,
  );
};

test("Profile is in Korean", () => {
  korean(
    <Profile
      core={stubAccount as Core}
      openAccount={async () => {}}
      signedIn
      person={{ name: "Ada" } as never}
      signIn={vi.fn()}
      signOut={vi.fn()}
      rename={async () => {}}
    />,
  );

  expect(screen.getByRole("heading", { name: "프로필" })).toBeTruthy();
  expect(screen.getByRole("heading", { name: "Ada" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "이름 변경" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "로그아웃" })).toBeTruthy();
});

test("Your membership is in Korean, with the date in Korean order", () => {
  korean(
    <Membership
      org={{ id: "o", name: "Acme", joinedAt: "2026-03-04T00:00:00Z" } as never}
      role="admin"
    />,
  );

  expect(screen.getByRole("heading", { name: "내 멤버십" })).toBeTruthy();
  expect(screen.getByText("관리자")).toBeTruthy();
  expect(screen.getByText(/2026\. 3\. 4\./)).toBeTruthy();
  // The organization is the space shown, so its name is not said again.
  expect(screen.queryByText("Acme")).toBeNull();
});

test("joining an organization is in Korean", () => {
  korean(
    <JoinOrg
      core={{} as never}
      overview={{ signedIn: false } as never}
      changed={vi.fn()}
      signIn={vi.fn()}
    />,
  );

  expect(
    screen.getByRole("heading", { name: "조직 참여 또는 만들기" }),
  ).toBeTruthy();
  expect(screen.getByText("조직을 보려면 로그인해 주세요.")).toBeTruthy();
  expect(screen.getByRole("button", { name: "로그인" })).toBeTruthy();
});

test("Groups on this PC is in Korean", () => {
  korean(
    <Groups
      core={
        {
          participants: async () => [],
          groups: async () => [],
        } as never
      }
    />,
  );

  expect(screen.getByRole("heading", { name: "이 PC의 그룹" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "새 그룹" })).toBeTruthy();
});

test("This PC here is in Korean, with the leaving question", async () => {
  korean(
    <OrgHere
      core={{} as never}
      org={{ id: "o", name: "Acme", registered: [] } as never}
      changed={vi.fn()}
    />,
  );

  expect(screen.getByRole("heading", { name: "위험 구역" })).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Acme에서 탈퇴" }));
  expect(await screen.findByText("Acme에서 탈퇴하시겠습니까?")).toBeTruthy();
});
