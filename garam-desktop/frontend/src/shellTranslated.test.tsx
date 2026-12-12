import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, test, vi } from "vitest";

import { type Registration, RegistrationState } from "./account";
import { App } from "./App";
import { ConnectDialog } from "./ConnectDialog";
import { Conversation } from "./Conversation";
import { type Participant, Kind } from "./hub";
import { LanguageProvider } from "./i18n";
import { SignIn } from "./SignIn";
import { stubCore } from "./stubCore";
import { stubHub } from "./stubHub";
import { Toast } from "./Toast";
import { UpdateNotice } from "./UpdateNotice";
import { UpdatesProvider } from "./updates";
import type { PcConnection } from "./useConnection";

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

const held = (state: Registration["state"]): PcConnection => ({
  at: {
    step: "held",
    place: "sauce-desktop",
    registration: { id: "r1", state, message: "" },
  },
  connect: () => {},
  reset: () => {},
});

test("the sign-in is in Korean", async () => {
  const startSignIn = vi.fn(async () => ({
    url: "https://garam.example/device",
    userCode: "WDJB-MJHT",
    expiresIn: 600,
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
    name: "브라우저에서 로그인을 승인해 주세요",
  });
  screen.getByText("승인을 기다리는 중…");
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
      latest: "0.1.1",
      available: true,
      downloadUrl: "https://garam.sh/download",
    }),
    openLink: vi.fn(),
  };
  korean(
    <UpdatesProvider core={core}>
      <UpdateNotice core={core} />
    </UpdatesProvider>,
  );
  await screen.findByText("garam 0.1.1 버전이 나왔습니다.");
  screen.getByText(/내려받기 페이지에 표시된 키 지문/);
  screen.getByRole("button", { name: "내려받기" });
  screen.getByRole("button", { name: "나중에" });
});

test("the connect dialog is in Korean", async () => {
  korean(
    <ConnectDialog
      core={stubCore({
        orgs: async () => ({
          state: "allowed" as never,
          orgs: [{ id: "o1", name: "Acme" }],
        }),
        defaultName: async () => "sauce-desktop",
      })}
      connection={{
        at: { step: "form" },
        connect: () => {},
        reset: () => {},
      }}
      close={() => {}}
    />,
  );
  await screen.findByRole("heading", { name: "이 PC 연결" });
  screen.getByText("이 PC의 이름");
  await waitFor(() => screen.getByRole("button", { name: "연결" }));
  screen.getByRole("button", { name: "취소" });
});

test("what ends the connecting is said in Korean", () => {
  korean(
    <ConnectDialog
      core={stubCore()}
      connection={held(RegistrationState.RegistrationRegistered)}
      close={() => {}}
    />,
  );
  screen.getByRole("heading", { name: "이 PC가 연결되었습니다" });
  screen.getByText("garam에서 sauce-desktop에 봇을 올려 주세요.");
  screen.getByRole("button", { name: "garam 열기" });
  cleanup();
  korean(
    <ConnectDialog
      core={stubCore()}
      connection={held(RegistrationState.RegistrationExpired)}
      close={() => {}}
    />,
  );
  screen.getByRole("heading", { name: "요청 시간이 지났습니다" });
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
      rename={async () => {}}
      close={async () => {}}
      working={false}
      draft=""
      setDraft={() => {}}
      settings={() => {}}
      mail={() => {}}
      bots={() => {}}
    />,
  );
  screen.getByText("대기 중");
  screen.getByRole("button", { name: "봇 설정" });
  screen.getByRole("button", { name: "더 보기" });
  screen.getByRole("button", { name: "별표" });
  screen.getByRole("group", { name: "보내는 방식" });
  screen.getByRole("textbox", { name: "Ada에게 메시지" });
  screen.getByRole("button", { name: "보내기" });
});
