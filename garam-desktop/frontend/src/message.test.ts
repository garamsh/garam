import { describe, expect, it } from "vitest";

import { translate } from "./i18n";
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
});
