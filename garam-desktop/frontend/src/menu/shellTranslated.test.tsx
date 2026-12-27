import { Toaster } from "@garam/design/ui/toast";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, test, vi } from "vitest";

import { Advanced } from "../computer/Advanced";
import { App } from "../App";
import { Conversation } from "../chat/Conversation";
import { type Participant, Kind, PackageReason } from "../core/hub";
import { LanguageProvider } from "../i18n";
import { SignIn } from "../auth/SignIn";
import { stubCore } from "../testing/stubCore";
import { stubHub } from "../testing/stubHub";
import { Toast } from "../components/Toast";
import { UpdateNotice } from "../computer/UpdateNotice";
import { UpdatesProvider } from "../computer/updates";
import { VersionChange } from "../computer/VersionChange";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const korean = (screen: ReactNode) => {
  localStorage.setItem("garam-desktop:language", "ko");
  return render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      {screen}
    </LanguageProvider>,
  );
};

test("the sign-in is in Korean", async () => {
  const startSignIn = vi.fn(async () => ({
    url: "https://garam.example/api/oauth/authorize?client_id=desktop",
  }));
  korean(
    <SignIn
      core={stubCore({
        startSignIn,
        finishSignIn: () => new Promise<void>(() => {}),
      })}
      done={() => {}}
      back={() => {}}
    />,
  );
  screen.getByRole("heading", { name: "garam에 로그인" });
  screen.getByRole("button", { name: "나중에" });
  fireEvent.click(screen.getByRole("button", { name: "로그인" }));
  await screen.findByRole("heading", {
    name: "브라우저에서 계속해 주세요",
  });
  screen.getByText("브라우저를 기다리는 중…");
  screen.getByRole("button", { name: "페이지 다시 열기" });
});

test("a sign-in that fails says so in Korean", async () => {
  korean(
    <SignIn
      core={stubCore({
        startSignIn: async () => {
          throw new Error("offline");
        },
      })}
      done={() => {}}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: "로그인" }));
  await screen.findByText("로그인하지 못했습니다: offline");
});

test("the toast and the update notice are in Korean", async () => {
  korean(
    <Toast
      done={{ name: "helper", says: "helper를 일시 중지했습니다" }}
      undo={() => {}}
      dismiss={() => {}}
    />,
  );
  screen.getByRole("button", { name: "되돌리기" });
  cleanup();
  const core = {
    ...stubCore(),
    checkUpdate: async () => ({
      current: "0.1.0",
      currentDate: "0001-01-01T00:00:00Z",
      latest: "0.1.1",
      available: true,
      downloadUrl: "https://garam.sh/download",
      viaSystem: false,
      managed: false,
      inApp: false,
    }),
    openLink: vi.fn(),
  };
  korean(
    <Toaster label="알림" closeLabel="닫기">
      <UpdatesProvider core={core}>
        <UpdateNotice core={core} />
      </UpdatesProvider>
    </Toaster>,
  );
  await screen.findByText("새 버전 0.1.1");
  screen.getByText("패키지를 내려받아 설치하세요.");
  screen.getByRole("button", { name: "내려받기" });
  screen.getByRole("button", { name: "닫기" });
});

test("what an update failed on is said in Korean", async () => {
  const failed = (code: string) => async () => {
    throw new Error("english", { cause: { code } });
  };
  const update = {
    current: "0.1.0",
    latest: "0.1.1",
    available: true,
    downloadUrl: "https://garam.sh/download",
    viaSystem: false,
    managed: false,
    inApp: true,
    currentDate: "2026-11-02T00:00:00Z",
  };
  const shown = (over: Parameters<typeof stubCore>[0]) => {
    const core = stubCore({ checkUpdate: async () => update, ...over });
    return korean(
      <VersionChange core={core}>
        <Toaster label="알림" closeLabel="닫기">
          <UpdatesProvider core={core}>
            <UpdateNotice core={core} />
            <Advanced core={core} />
          </UpdatesProvider>
        </Toaster>
      </VersionChange>,
    );
  };
  shown({ checkUpdate: failed("update.unreadable") });
  await screen.findByText(/릴리스 목록을 읽지 못했습니다/);
  cleanup();
  shown({ prepareUpdate: failed("update.clock") });
  expect(await screen.findAllByText(/PC의 시계를 확인해 주세요/)).toHaveLength(
    2,
  );
  cleanup();
  shown({
    prepareUpdate: async () => ({
      version: "0.1.1",
      date: "2026-12-26T12:00:00Z",
      urgent: "",
      turnedOn: false,
      asksPassword: false,
      cutsWork: false,
      package: PackageReason.$zero,
    }),
    prepareChange: failed("update.launcher"),
    daemonWentBackFrom: async () => "0.1.0",
    tryDaemonAgain: failed("update.space"),
  });
  fireEvent.click(
    (await screen.findAllByRole("button", { name: "업데이트" }))[0]!,
  );
  expect(
    await screen.findAllByText(/버전을 바꿀 준비를 하지 못했습니다/),
  ).toHaveLength(2);
  fireEvent.click(screen.getAllByRole("button", { name: "다시 시도" })[0]!);
  expect(
    await screen.findAllByText(/디스크에 빈 자리가 모자랍니다/),
  ).toHaveLength(2);
  expect(screen.queryByText(/english/)).toBeNull();
});

test("the window says what it could not read in Korean", async () => {
  korean(
    <App
      core={stubCore({
        listBots: async () => {
          throw new Error("daemon gone");
        },
      })}
    />,
  );
  await screen.findByRole("heading", {
    name: "이 PC의 봇을 확인하지 못했습니다",
  });
  screen.getByRole("button", { name: "다시 시도" });
});

test("a coded error from the core is worded in Korean on the screen", async () => {
  korean(
    <SignIn
      core={stubCore({
        startSignIn: async () => {
          throw new Error("no sign-in has been started", {
            cause: { code: "sign_in.not_started" },
          });
        },
      })}
      done={() => {}}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: "로그인" }));
  const failed = await screen.findByRole("alert");
  expect(failed.textContent).toBe(
    "로그인하지 못했습니다: 시작된 로그인이 없습니다. 다시 시작해 주세요.",
  );
});

test("the conversation's header and composer are in Korean", () => {
  korean(
    <Conversation
      core={stubHub}
      other={{ id: "ada", name: "Ada", kind: Kind.KindBot } as Participant}
      working={false}
      draft=""
      setDraft={() => {}}
      profile={() => {}}
      sent={() => {}}
    />,
  );
  screen.getByText("내 봇");
  screen.getByTitle("프로필");
  screen.getByRole("button", { name: "별표" });
  screen.getByRole("textbox", { name: "Ada에게 메시지" });
  screen.getByRole("button", { name: "보내기" });
});
