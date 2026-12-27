import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { SignIn } from "./SignIn";
import { stubCore } from "../testing/stubCore";

afterEach(cleanup);

const page = "https://garam.example/api/oauth/authorize?client_id=desktop";

test("signing in opens garam's page in the browser and shows no code to type", async () => {
  const openLink = vi.fn();
  render(
    <SignIn
      core={{
        ...stubCore({
          startSignIn: async () => ({ url: page }),
          finishSignIn: () => new Promise<void>(() => {}),
        }),
        openLink,
      }}
      done={() => {}}
    />,
  );

  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

  await screen.findByRole("heading", { name: "Continue in your browser" });
  expect(openLink).toHaveBeenCalledWith(page);
  screen.getByText("Waiting for the browser…");
  expect(screen.queryByText(/code/i)).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Open the page again" }));
  expect(openLink).toHaveBeenCalledTimes(2);
});

test("the browser coming back finishes the sign-in", async () => {
  const done = vi.fn();
  render(
    <SignIn
      core={stubCore({
        startSignIn: async () => ({ url: page }),
        finishSignIn: async () => {},
      })}
      done={done}
    />,
  );

  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

  await vi.waitFor(() => expect(done).toHaveBeenCalled());
});
