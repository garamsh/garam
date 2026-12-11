import { Button } from "@garam/design/ui/button";
import { APP_PARAM, type HandoffApp } from "@garam/platform-sdk-ts/handoff";
import { RETURN_PARAM } from "@garam/platform-sdk-ts/return-path";

/** The button's label and accessible name. */
export const GITHUB_SIGN_IN_LABEL = "Sign in with GitHub";

/**
 * GitHub's way in, posted straight to the backend as Google's is: it
 * answers with a 302 to GitHub and sets the PKCE cookies on this
 * origin. `returnPath` and the `app` it is a path on travel in the
 * body, so they reach no URL; the backend holds them with the login's
 * state and lands there once signed in (ADR-0226).
 */
export function GitHubSignInButton({
  app = "console",
  returnPath = null,
}: {
  app?: HandoffApp;
  returnPath?: string | null;
}) {
  return (
    <form method="post" action="/api/auth/login/github">
      <input type="hidden" name={APP_PARAM} value={app} />
      {returnPath !== null && (
        <input type="hidden" name={RETURN_PARAM} value={returnPath} />
      )}
      <Button
        type="submit"
        variant="outline"
        className="w-[180px] rounded-full"
      >
        {GITHUB_SIGN_IN_LABEL}
      </Button>
    </form>
  );
}
