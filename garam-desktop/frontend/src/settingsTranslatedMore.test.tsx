import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { Connectors } from "./Connectors";
import { LanguageProvider } from "./i18n";
import { Secrets } from "./Secrets";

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

test("Secrets is in Korean", async () => {
  korean(
    <Secrets
      core={
        {
          participants: async () => [],
          secrets: async () => [],
        } as never
      }
    />,
  );

  expect(screen.getByRole("heading", { name: "비밀 값" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "새 비밀 값" })).toBeTruthy();
  expect(await screen.findByText("아직 비밀 값이 없습니다.")).toBeTruthy();
});

test("Connectors is in Korean", async () => {
  korean(
    <Connectors
      core={
        {
          participants: async () => [],
          connectors: async () => [],
        } as never
      }
    />,
  );

  expect(screen.getByRole("heading", { name: "커넥터" })).toBeTruthy();
  expect(await screen.findByText("아직 커넥터가 없습니다.")).toBeTruthy();
  expect(
    screen.getByRole("button", { name: "고급: MCP 서버를 직접 추가" }),
  ).toBeTruthy();
});
