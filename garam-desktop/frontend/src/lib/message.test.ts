import { describe, expect, it } from "vitest";

import { translate } from "../i18n";
import { message } from "./message";

describe("message", () => {
  it("keeps what a returned error says", () => {
    expect(message(new Error("not signed in"))).toBe("not signed in");
  });

  it("answers a panic of a bound method without the runtime's words", () => {
    const panic = new Error(
      "github.com/garamsh/garam/garam-desktop/internal/app.AccountService.StartSignIn: panic: runtime error: invalid memory address or nil pointer dereference",
    );
    expect(message(panic)).toBe(
      "The app hit an internal error. Restart it and try again.",
    );
  });

  it("words a panic in the language it is given", () => {
    const panic = new Error(
      "github.com/garamsh/garam/garam-desktop/internal/app.AccountService.StartSignIn: panic: runtime error",
    );
    expect(message(panic, (word) => translate("ko", word))).toBe(
      "앱에 내부 오류가 발생했습니다. 앱을 다시 시작한 뒤 다시 시도하세요.",
    );
  });

  const coded = (code: string, params?: Record<string, string>) =>
    new Error("no such secret", { cause: { code, params } });

  it("words a coded error in the language it is given", () => {
    const error = coded("secret.not_found");
    expect(message(error)).toBe("There is no such secret.");
    expect(message(error, (word) => translate("ko", word))).toBe(
      "그런 비밀 값이 없습니다.",
    );
  });

  it("hands the params of a coded error to its words", () => {
    const seen: unknown[] = [];
    message(coded("secret.taken", { name: "token" }), (word, values) => {
      seen.push(word, values);
      return "";
    });
    expect(seen).toEqual(["error.secret.taken", { name: "token" }]);
  });

  it("shows the core's text where the page has no words for the code", () => {
    expect(message(coded("never.worded"))).toBe("no such secret");
  });

  it("shows the core's text for a cause that is no code", () => {
    expect(message(new Error("down", { cause: {} }))).toBe("down");
    expect(message(new Error("down", { cause: "text" }))).toBe("down");
  });

  it("words the errors of a send, a settings save and an update in Korean", () => {
    const ko = (word: Parameters<typeof translate>[1]) => translate("ko", word);
    const coded = (code: string) => new Error("english", { cause: { code } });
    expect(message(coded("message.daemon_unreachable"), ko)).toMatch(/데몬/);
    expect(message(coded("engine.unknown_model"), ko)).toMatch(/모델/);
    expect(message(coded("update.unreadable"), ko)).toMatch(/릴리스/);
  });
});
