import { readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import {
  invitationTokenOf,
  safeContinuePath,
  safeLandingPath,
  safeReturnPath,
  safeSignInMethodsPath,
  withReturnPath,
} from "../return-path";

/**
 * The vectors the Go rule is tested against too
 * (garam-server's `platform/internal/api/auth_return_path_test.go`),
 * so a path one rule accepts and the other drops fails on one side. An
 * `authorize` vector is accepted as an authorization request and not
 * as a console path, and a `methods` one as the page of the ways to
 * sign in alone. A `goOnly` vector is raw bytes a JavaScript
 * string cannot hold.
 */
const VECTORS: {
  name: string;
  input?: string;
  accepted: boolean;
  authorize?: boolean;
  methods?: boolean;
  goOnly?: boolean;
}[] = JSON.parse(
  readFileSync(
    join(import.meta.dirname, "../../../../api/return-path-vectors.json"),
    "utf8",
  ),
).vectors;

const SHARED = VECTORS.filter((vector) => !vector.goOnly);

describe("safeLandingPath", () => {
  it("reads the shared vectors, of console paths and authorization requests", () => {
    expect(SHARED.length).toBeGreaterThan(10);
    expect(SHARED.some((vector) => vector.accepted && vector.authorize)).toBe(
      true,
    );
    expect(SHARED.some((vector) => vector.accepted && !vector.authorize)).toBe(
      true,
    );
  });

  it.each(SHARED)("holds the shared vector: $name", ({ input, accepted }) => {
    expect(safeLandingPath(input)).toBe(accepted ? input : null);
  });
});

describe("safeContinuePath", () => {
  it.each(SHARED)(
    "takes only an authorization request: $name",
    ({ input, accepted, authorize }) => {
      expect(safeContinuePath(input)).toBe(
        accepted && authorize ? input : null,
      );
    },
  );
});

describe("safeReturnPath", () => {
  it.each(SHARED)(
    "takes only a console path: $name",
    ({ input, accepted, authorize, methods }) => {
      expect(safeReturnPath(input)).toBe(
        accepted && !authorize && !methods ? input : null,
      );
    },
  );

  it.each([
    ["no value", null],
    ["a lone surrogate, which is no UTF-8 at all", "/console/\ud800"],
  ])("drops %s", (_, value) => {
    expect(safeReturnPath(value)).toBeNull();
  });
});

describe("safeSignInMethodsPath", () => {
  it.each(SHARED)(
    "takes only the page of the ways to sign in: $name",
    ({ input, accepted, methods }) => {
      expect(safeSignInMethodsPath(input)).toBe(
        accepted && methods ? input : null,
      );
    },
  );
});

describe("invitationTokenOf", () => {
  it("reads the token an invitation path carries", () => {
    expect(invitationTokenOf("/console/invitations/tok-123")).toBe("tok-123");
  });

  it.each([
    "/console/orgs",
    "/console/invitations/",
    "/console/invitations/tok-123/accept",
    "/console/invitations/tok-123?x=1",
  ])("reads none from %s", (path) => {
    expect(invitationTokenOf(path)).toBeNull();
  });
});

describe("withReturnPath", () => {
  it("attaches the path as the next parameter, and nothing without one", () => {
    expect(withReturnPath("/register", "/console/invitations/t")).toBe(
      "/register?next=%2Fconsole%2Finvitations%2Ft",
    );
    expect(withReturnPath("/register", null)).toBe("/register");
  });
});
