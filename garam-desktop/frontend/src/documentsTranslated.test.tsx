import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { CanvasUnreadable } from "./CanvasUnreadable";
import { DocumentTree } from "./DocumentTree";
import { Documents } from "./Documents";
import { Copies, History, Suggestions } from "./DocumentPanels";
import { CopyWriter, LiveEditor, SuggestEditor } from "./DocumentEditor";
import { FolderPane } from "./FolderPane";
import { type HubCore, type HubDocument } from "./hub";
import { LanguageProvider } from "./i18n";
import { stubHub } from "./stubHub";
import { stubOrganization } from "./stubOrganization";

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

const core = { ...stubHub, ...stubOrganization } as HubCore;
const names = (id: string) => id;

test("the documents screen is in Korean", async () => {
  korean(<Documents core={core} />);

  expect(await screen.findByRole("heading", { name: "문서" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "새 문서" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "새 폴더" })).toBeTruthy();
  expect(screen.getByRole("navigation", { name: "문서" })).toBeTruthy();
});

test("the document tree names its root in Korean", () => {
  korean(
    <DocumentTree
      folders={[]}
      documents={[]}
      closed={new Set()}
      select={vi.fn()}
      toggle={vi.fn()}
    />,
  );

  expect(screen.getByRole("button", { name: "모든 문서" })).toBeTruthy();
});

test("a folder's page is in Korean", () => {
  korean(
    <FolderPane
      core={core}
      folder={
        { id: "f1", name: "Plans", parent: "", organization: "acme" } as never
      }
      rules={[]}
      participants={[{ id: "ada", name: "Ada", kind: "bot" } as never]}
      changed={vi.fn()}
      removed={vi.fn()}
    />,
  );

  expect(screen.getByRole("button", { name: "이름 바꾸기" })).toBeTruthy();
  expect(screen.getByRole("region", { name: "접근 권한" })).toBeTruthy();
  expect(
    screen.getByRole("combobox", { name: "Ada의 접근 권한" }),
  ).toBeTruthy();
  expect(screen.getByRole("option", { name: "직접 편집" })).toBeTruthy();
});

test("an unreadable canvas is told in Korean", () => {
  korean(<CanvasUnreadable content="not a canvas" />);

  expect(screen.getByRole("alert").textContent).toBe(
    "이 캔버스를 읽을 수 없습니다.",
  );
});

test("the suggestion, copy and history panels are in Korean", async () => {
  const hub = {
    ...core,
    documentSuggestions: async () => [],
    documentCopies: async () => [],
    documentHistory: async () => [
      {
        number: 2,
        author: "ada",
        authorKind: "bot",
        kind: "edit",
        at: "2026-12-11T10:00:00Z",
        from: "",
        undoes: 0,
      },
    ],
  } as unknown as HubCore;
  korean(
    <>
      <Suggestions core={hub} id="d1" names={names} changed={vi.fn()} />
      <Copies
        core={hub}
        id="d1"
        names={names}
        open={vi.fn()}
        write={vi.fn()}
        changed={vi.fn()}
      />
      <History core={hub} id="d1" names={names} changed={vi.fn()} />
    </>,
  );

  expect(await screen.findByText("제안이 없습니다.")).toBeTruthy();
  expect(screen.getByRole("button", { name: "새 사본" })).toBeTruthy();
  await waitFor(() => expect(screen.getByText("봇")).toBeTruthy());
  expect(screen.getByText("편집함")).toBeTruthy();
  expect(screen.getByRole("button", { name: "되돌리기" })).toBeTruthy();
});

test("the suggest and copy forms are in Korean", () => {
  const document = {
    id: "d1",
    content: "text",
    version: 1,
  } as HubDocument;
  korean(
    <>
      <SuggestEditor core={core} document={document} sent={vi.fn()} />
      <CopyWriter
        core={core}
        document={document}
        written={vi.fn()}
        cancel={vi.fn()}
      />
    </>,
  );

  expect(screen.getByRole("button", { name: "제안" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "사본 저장" })).toBeTruthy();
  expect(screen.getByRole("textbox", { name: "내용" })).toBeTruthy();
  expect(screen.getByRole("textbox", { name: "사본" })).toBeTruthy();
});

test("a document that cannot be opened is told in Korean", async () => {
  const link = {
    join: async () => {
      throw new Error("offline");
    },
    push: async () => {},
    leave: async () => {},
    updates: () => () => {},
  };
  korean(
    <LiveEditor
      core={core}
      link={link}
      id="d1"
      format={"md" as never}
      suggestions={[]}
      decide={vi.fn()}
    />,
  );

  expect((await screen.findByRole("alert")).textContent).toContain(
    "문서를 열지 못했습니다",
  );
  expect(screen.getByRole("button", { name: "다시 참여" })).toBeTruthy();
});
