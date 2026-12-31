import { readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { MAPPED_REASONS, UNMAPPED_REASONS, refusalCopy } from "../refusal-copy";

/**
 * The codes `api/openapi.yaml` documents under `Error.reason`,
 * read off the description `lib/platform-sdk-ts/src/api.ts` is generated
 * with — which `make -C lib/platform-sdk-ts check-gen` holds to the
 * specification — as every backticked word of parts joined by `_` or
 * `.` on the comment above the `Error` schema's `reason?: string`.
 * Other schemas carry a `reason` of their own (`RouteReady`'s is
 * mvmd's), so the search starts at `Error`.
 */
function documentedReasons(): string[] {
  const generated = readFileSync(
    join(import.meta.dirname, "../api.ts"),
    "utf8",
  );
  const schema = generated.indexOf("\n        Error: {\n");
  if (schema < 0) throw new Error("api.ts carries no Error schema");
  const comment =
    /\/\*\* @description ([^\n]*) \*\/\n\s*reason\?: string;/.exec(
      generated.slice(schema),
    );
  if (comment === null) throw new Error("Error.reason carries no description");
  return [...comment[1].matchAll(/`([a-z]+(?:[_.][a-z]+)+)`/g)].map(
    (match) => match[1],
  );
}

describe("refusal reasons", () => {
  it("writes a sentence for every documented reason, or says it does not on purpose", () => {
    const documented = documentedReasons();
    // Read non-empty, so an empty pair cannot pass as agreeing.
    expect(documented.length).toBeGreaterThan(0);

    expect([...MAPPED_REASONS, ...UNMAPPED_REASONS].sort()).toEqual(
      [...documented].sort(),
    );
  });

  it.each(["mail_failed", "mail_suppressed", "mail_unconfigured"])(
    "says %s of a code to sign up with, and not of an invitation",
    (reason) => {
      const answer = {
        status: 409,
        kind: "failed_precondition",
        message: "server text",
        reason,
      };
      expect(refusalCopy(answer, "requestEmailCode")).not.toMatch(
        /invitation|link|server text/i,
      );
      expect(refusalCopy(answer)).toMatch(/invitation|link/i);
    },
  );

  it("says org.busy to who accepts an invitation, and not that it was used", () => {
    const answer = {
      status: 409,
      kind: "failed_precondition",
      message: "server text",
      reason: "org.busy",
    };
    expect(refusalCopy(answer, "acceptInvitation")).toMatch(/try again/i);
  });

  it("says way_added_recently of a password to reset, and not of a way to remove", () => {
    const answer = {
      status: 403,
      kind: "permission_denied",
      message: "server text",
      reason: "way_added_recently",
    };
    expect(refusalCopy(answer, "verifyEmailCode")).toMatch(/password/);
    expect(refusalCopy(answer)).toMatch(/remove/);
  });
});
