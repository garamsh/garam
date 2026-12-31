import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";

import { OwnSignIn } from "./OwnSignIn";
import { LoginState } from "../core/place";
import { stubCore } from "../testing/stubCore";

afterEach(cleanup);

type Answer = Awaited<ReturnType<ReturnType<typeof stubCore>["startOwnLogin"]>>;

const waiting = {
  state: LoginState.LoginRead,
  login: { session: { id: "s1", state: "waitingForCode" } },
} as Answer;

const core = () =>
  stubCore({
    startOwnLogin: async () => waiting,
    answerAccountLogin: vi.fn(() => new Promise<Answer>(() => {})),
    cancelAccountLogin: vi.fn(async () => waiting),
  });

const start = async (user: ReturnType<typeof userEvent.setup>) => {
  await user.click(screen.getByRole("button", { name: /sign in/i }));
  return await screen.findByRole("textbox");
};

test("the field forgets the pasted code as it is sent", async () => {
  const stub = core();
  render(<OwnSignIn core={stub} bot="p1" done={() => {}} />);
  const user = userEvent.setup();
  const field = (await start(user)) as HTMLInputElement;

  await user.type(field, "pasted-code{Enter}");

  expect(field.value).toBe("");
  expect(stub.answerAccountLogin).toHaveBeenCalledWith(
    "claude-code",
    "s1",
    "pasted-code",
  );
});

test("a sign-in left unfinished is ended", async () => {
  const stub = core();
  const view = render(<OwnSignIn core={stub} bot="p1" done={() => {}} />);
  await start(userEvent.setup());

  view.unmount();

  expect(stub.cancelAccountLogin).toHaveBeenCalledExactlyOnceWith(
    "claude-code",
  );
});
