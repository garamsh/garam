import { describe, expect, it } from "vitest";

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
      "the app hit an internal error. Restart it and try again.",
    );
  });
});
