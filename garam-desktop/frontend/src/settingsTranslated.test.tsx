import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Groups } from "./Groups";
import { Kind } from "./hub";
import { LanguageProvider } from "./i18n";
import { JoinOrg } from "./JoinOrg";
import { Membership } from "./Membership";
import { OrgHere } from "./OrgHere";
import { Profile } from "./Profile";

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
      signedIn
      person={{ name: "Ada" } as never}
      signIn={vi.fn()}
      signOut={vi.fn()}
      rename={async () => {}}
    />,
  );

  expect(screen.getByRole("heading", { name: "프로필" })).toBeTruthy();
  expect(screen.getByText("이름")).toBeTruthy();
  expect(screen.getByRole("button", { name: "변경" })).toBeTruthy();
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
});

test("Join / Create is in Korean", () => {
  korean(
    <JoinOrg
      core={{} as never}
      overview={{ signedIn: false } as never}
      changed={vi.fn()}
    />,
  );

  expect(screen.getByRole("heading", { name: "참여 / 만들기" })).toBeTruthy();
  expect(screen.getByText("조직에 참여하려면 로그인해야 합니다.")).toBeTruthy();
  expect(screen.getByRole("button", { name: "계정 만들기" })).toBeTruthy();
});

test("Groups and leads is in Korean", () => {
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

  expect(screen.getByRole("heading", { name: "그룹과 리더" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "새 그룹" })).toBeTruthy();
});

test("This PC here is in Korean, with the leaving question", async () => {
  korean(
    <OrgHere
      core={
        {
          participants: async () => [
            { id: "b1", name: "Bot", kind: Kind.KindBot },
          ],
        } as never
      }
      org={
        { id: "o", name: "Acme", representative: "b1", registered: [] } as never
      }
      owner="Sam"
      changed={vi.fn()}
    />,
  );

  expect(screen.getByRole("heading", { name: "이 PC" })).toBeTruthy();
  expect(await screen.findByText("대표 봇")).toBeTruthy();
  expect(screen.getByText("조직에 등록한 봇")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Acme 나가기" }));
  expect(await screen.findByText("Acme에서 나가시겠습니까?")).toBeTruthy();
});
