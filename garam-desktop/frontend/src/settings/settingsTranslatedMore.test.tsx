import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { AutomationForm } from "../bots/AutomationForm";
import { Automations } from "../bots/Automations";
import { ClaudeLogin } from "../auth/ClaudeLogin";
import { Connectors } from "./Connectors";
import { HubSettings } from "./HubSettings";
import { EngineSetting } from "../bots/EngineSetting";
import { LanguageProvider } from "../i18n";
import { ModelSetting } from "../chat/ModelSetting";
import { Secrets } from "./Secrets";
import { stubWorkspace } from "../bots/workspaceKind";
import { WorkspaceKindSetting } from "../bots/WorkspaceKindSetting";
import { WorkspaceDefault } from "../bots/WorkspaceDefault";
import { stubOrganization } from "../testing/stubOrganization";
import { stubRegisteredBots } from "../testing/stubRegisteredBots";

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
          ...stubWorkspace,
          ...stubOrganization,
          ...stubRegisteredBots,
          participants: async () => [],
          secrets: async () => [],
          siteAddresses: async () => [],
          orgKeys: async () => [{ org: "acme", orgName: "Acme", keys: [] }],
        } as never
      }
    />,
  );

  expect(screen.getByRole("heading", { name: "비밀 값" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "새 비밀 값" })).toBeTruthy();
  expect(await screen.findByText("아직 비밀 값이 없습니다.")).toBeTruthy();
  expect(await screen.findByRole("heading", { name: "조직 키" })).toBeTruthy();
  expect(screen.getByText(/^아직 키가 없습니다\./)).toBeTruthy();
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

  expect(screen.getByRole("heading", { name: "서비스" })).toBeTruthy();
  expect(await screen.findByText("아직 커넥터가 없습니다.")).toBeTruthy();
  expect(
    screen.getByRole("button", { name: "고급: MCP 서버를 직접 추가" }),
  ).toBeTruthy();
});

test("Automations is in Korean, with its schedule in Korean words", async () => {
  korean(
    <Automations
      core={
        {
          stopSwitch: async () => ({ on: false }),
          participants: async () => [{ id: "b", name: "Ada", kind: "bot" }],
          automations: async () => [
            {
              id: "a",
              spec: {
                bot: "b",
                on: true,
                schedule: {
                  every: "weekly",
                  interval: 0,
                  at: "09:00",
                  days: [1, 5],
                },
                when: { scope: "org", senders: null, contains: null },
                allow: { tools: null, outputs: null },
              },
              instruction: "Hi",
              status: {
                lastFiredAt: "",
                nextAt: "",
                error: "",
                held: false,
                unchecked: false,
                restart: false,
                checkKey: false,
              },
            },
          ],
          automationFolder: async () => "/자동화",
        } as never
      }
    />,
  );

  expect(screen.getByRole("heading", { name: "자동화" })).toBeTruthy();
  expect(await screen.findByText("매주 월요일 및 금요일 09:00")).toBeTruthy();
  expect(screen.getByRole("button", { name: "끄기" })).toBeTruthy();
  expect(screen.getByText("없음")).toBeTruthy();
});

test("Bot-to-bot limits is in Korean", async () => {
  korean(
    <HubSettings
      core={
        {
          settings: async () => ({
            mailsPerHour: 5,
            wakeDepth: 2,
            wakes: 3,
          }),
        } as never
      }
    />,
  );

  expect(
    screen.getByRole("heading", { name: "봇 간 메시지 한도" }),
  ).toBeTruthy();
  expect(
    await screen.findByText("발신자가 한 시간에 보낼 수 있는 메시지 수"),
  ).toBeTruthy();
  expect(screen.getByRole("button", { name: "저장" })).toBeTruthy();
});

test("the Claude login is in Korean", async () => {
  korean(
    <ClaudeLogin
      always
      core={
        {
          login: async () => ({ state: "read", login: { state: "missing" } }),
        } as never
      }
    />,
  );

  expect(await screen.findByText("로그인되어 있지 않습니다.")).toBeTruthy();
  expect(screen.getByRole("button", { name: "Claude에 로그인" })).toBeTruthy();
});

const settingsCore = {
  secrets: async () => [],
  readBot: async () => ({
    owner: "cluster",
    origin: "",
    settings: { definition: { harness: "claude", model: "" } },
  }),
  engines: async () => [
    {
      id: "claude",
      name: "Claude",
      installed: true,
      signIn: { kind: "", command: "" },
      models: [{ id: "m", name: "M" }],
    },
    {
      id: "other",
      name: "Other",
      installed: false,
      signIn: { kind: "", command: "" },
      models: [],
    },
  ],
  login: async () => ({}),
};

test("the model and engine settings are in Korean", async () => {
  korean(
    <>
      <ModelSetting
        core={settingsCore as never}
        bot={{ name: "ada" } as never}
        called="Ada"
        now={0}
        changed={() => {}}
      />
      <EngineSetting
        core={settingsCore as never}
        bot={{ name: "ada", stopping: false } as never}
        now={0}
        changed={() => {}}
      />
    </>,
  );

  expect(await screen.findByRole("combobox", { name: "모델" })).toBeTruthy();
  expect(screen.getByText("변경하면 봇이 다시 시작됩니다.")).toBeTruthy();
  expect(screen.getByText("엔진")).toBeTruthy();
  expect(
    screen.getByRole("option", { name: "Other (설치되지 않음)" }),
  ).toBeTruthy();
});

test("the default workspace is in Korean", async () => {
  korean(<WorkspaceDefault core={stubWorkspace} />);

  expect(
    screen.getByRole("heading", { name: "봇이 작업하는 곳" }),
  ).toBeTruthy();
  expect(
    await screen.findByText("봇은 이 PC의 OS 샌드박스에서 일합니다."),
  ).toBeTruthy();
  expect(screen.queryByRole("combobox")).toBeNull();
});

test("the automation form is in Korean", () => {
  korean(
    <AutomationForm
      about={{ org: "", screen: "automationForm" }}
      bots={[{ id: "b", name: "Ada" } as never]}
      save={async () => {}}
      cancel={() => {}}
      unusable={async () => ""}
    />,
  );

  expect(screen.getByRole("heading", { name: "새 자동화" })).toBeTruthy();
  expect(screen.getByLabelText("봇")).toBeTruthy();
  expect(screen.getByLabelText("반복")).toBeTruthy();
  expect(screen.getByLabelText("시각")).toBeTruthy();
  expect(screen.getByLabelText("지시")).toBeTruthy();
  expect(screen.getByLabelText("메일")).toBeTruthy();
  expect(screen.getByLabelText("다른 도구")).toBeTruthy();
  expect(screen.getByRole("option", { name: "요일별" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "자동화 만들기" })).toBeTruthy();
});

test("a bot's workspace setting is in Korean", async () => {
  korean(
    <WorkspaceKindSetting
      core={
        {
          ...stubWorkspace,
          workspaceKinds: async () => [
            { kind: "host-sandbox", ready: true, message: "" },
            { kind: "microvm", ready: true, message: "" },
          ],
          participants: async () => [{ id: "ada", workspaceKind: "" }],
        } as never
      }
      bot={{ name: "ada", activity: {} } as never}
      now={0}
      changed={() => {}}
    />,
  );

  expect(await screen.findByLabelText("작업 공간")).toBeTruthy();
  expect(
    screen.getByRole("option", { name: "PC 기본값 (OS 샌드박스)" }),
  ).toBeTruthy();
  expect(screen.getByRole("option", { name: "microvm" })).toBeTruthy();
});
