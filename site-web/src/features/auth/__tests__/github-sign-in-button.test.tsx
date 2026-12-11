import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { GitHubSignInButton } from "@/features/auth/components/github-sign-in-button";

describe("GitHub sign-in button", () => {
  it("posts to the backend's GitHub entry point", () => {
    render(<GitHubSignInButton />);

    const form = screen
      .getByRole("button", { name: "Sign in with GitHub" })
      .closest("form");
    expect(form).toHaveAttribute("method", "post");
    expect(form).toHaveAttribute("action", "/api/auth/login/github");
    expect(form?.querySelector('input[name="next"]')).toBeNull();
  });

  it("carries the app and the return path in the form body", () => {
    render(<GitHubSignInButton app="cowork" returnPath="/acme" />);

    const form = screen
      .getByRole("button", { name: "Sign in with GitHub" })
      .closest("form");
    expect(form?.querySelector('input[type="hidden"][name="app"]')).toHaveValue(
      "cowork",
    );
    expect(
      form?.querySelector('input[type="hidden"][name="next"]'),
    ).toHaveValue("/acme");
  });
});
