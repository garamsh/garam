import { HttpResponse, http } from "msw";
import { describe, expect, it } from "vitest";
import { z } from "zod";

import {
  GaramApiError,
  GaramContractError,
  GaramUnreachableError,
  garamClient,
  refusal,
} from "../garam";
import { API_URL, alice, server } from "../testing/setup";
import { problem } from "../testing/problem";

const { garamFetch, garamFetchEveryPage } = garamClient({
  apiUrl: API_URL,
  redirectToSignIn: () => {
    throw new Error("no read here is a signed-in one");
  },
});

const User = z.object({ grn: z.string(), nickname: z.string() });

describe("garamFetch", () => {
  it("returns the body the backend sent", async () => {
    await expect(garamFetch("/me", User)).resolves.toEqual(alice);
  });

  it("refuses a body the parser does not describe", async () => {
    server.use(
      http.get(`${API_URL}/v1/me`, () => HttpResponse.json({ grn: alice.grn })),
    );

    await expect(garamFetch("/me", User)).rejects.toBeInstanceOf(
      GaramContractError,
    );

    // The control: the same read against the body the backend answers
    // with is accepted, so the refusal above is the missing field and
    // not a parser that refuses everything.
    server.use(http.get(`${API_URL}/v1/me`, () => HttpResponse.json(alice)));

    await expect(garamFetch("/me", User)).resolves.toEqual(alice);
  });

  it("refuses a body that is not JSON at all", async () => {
    server.use(
      http.get(`${API_URL}/v1/me`, () => HttpResponse.text("not json")),
    );

    await expect(garamFetch("/me", z.unknown())).rejects.toBeInstanceOf(
      GaramContractError,
    );

    // The control: `z.unknown()` accepts whatever the backend sends, so
    // the refusal above is the body not being JSON rather than the
    // parser refusing.
    server.use(http.get(`${API_URL}/v1/me`, () => HttpResponse.json(alice)));

    await expect(garamFetch("/me", z.unknown())).resolves.toEqual(alice);
  });

  it("tells an outage apart from a refusal, whichever way the outage arrives", async () => {
    server.use(http.get(`${API_URL}/v1/me`, () => HttpResponse.error()));

    await expect(garamFetch("/me", User)).rejects.toBeInstanceOf(
      GaramUnreachableError,
    );

    // A dependency garam needs being unreachable arrives as a status
    // and not as a connection failure (`api/openapi.yaml`
    // §info), and its body names no cause: it is the same outage to a
    // caller.
    server.use(
      http.get(`${API_URL}/v1/me`, () =>
        problem(503, "unavailable", "internal error"),
      ),
    );

    await expect(garamFetch("/me", User)).rejects.toBeInstanceOf(
      GaramUnreachableError,
    );

    // The control: a status garam decided for itself is a refusal the
    // caller can act on, so the two answers do not collapse into one.
    server.use(
      http.get(`${API_URL}/v1/me`, () => problem(403, "denied", "no")),
    );

    await expect(garamFetch("/me", User)).rejects.toBeInstanceOf(GaramApiError);
    await expect(garamFetch("/me", User)).rejects.not.toBeInstanceOf(
      GaramUnreachableError,
    );
  });

  it("carries the status and the kind the backend refused with", async () => {
    server.use(
      http.get(`${API_URL}/v1/me`, () =>
        problem(401, "unauthenticated", "no session"),
      ),
    );

    await expect(garamFetch("/me", User)).rejects.toMatchObject({
      status: 401,
      kind: "unauthenticated",
      message: "no session",
    });
  });

  it("carries the reason and pointer the backend refused with", async () => {
    server.use(
      http.get(`${API_URL}/v1/me`, () =>
        problem(
          400,
          "invalid_argument",
          "policy document: Effect must be Allow or Deny",
          { reason: "change_refused", path: "/Statement/0/Effect" },
        ),
      ),
    );

    await expect(garamFetch("/me", User)).rejects.toMatchObject({
      status: 400,
      kind: "invalid_argument",
      reason: {
        code: "change_refused",
        path: "/Statement/0/Effect",
      },
    });
  });

  it("carries the refused line, and drops one that is no number", async () => {
    const refused = async (line: unknown) => {
      server.use(
        http.get(`${API_URL}/v1/me`, () =>
          problem(400, "invalid_argument", "skill text", {
            reason: "skill.text",
            line,
          }),
        ),
      );
      return garamFetch("/me", User).catch((error: unknown) => error);
    };

    expect(await refused(3)).toMatchObject({
      reason: { code: "skill.text", line: 3 },
    });
    const dropped = await refused("3");
    expect(dropped).toMatchObject({ kind: "invalid_argument" });
    expect(dropped).toHaveProperty("reason.code", "skill.text");
    expect(dropped).toHaveProperty("reason.line", undefined);
  });

  it("carries how the accounts with the address are signed in to", async () => {
    const refused = async (accounts: unknown) => {
      server.use(
        http.get(`${API_URL}/v1/me`, () =>
          problem(409, "conflict", "the address has an account", {
            reason: "account_elsewhere",
            accounts,
          }),
        ),
      );
      return garamFetch("/me", User).catch((error: unknown) => error);
    };

    expect(await refused(["google", "added later"])).toMatchObject({
      reason: {
        code: "account_elsewhere",
        accounts: ["google", "added later"],
      },
    });
    const dropped = await refused("google");
    expect(dropped).toHaveProperty("reason.code", "account_elsewhere");
    expect(dropped).toHaveProperty("reason.accounts", undefined);
  });

  it("keeps the status of an answer that carries no error body", async () => {
    server.use(
      http.get(`${API_URL}/v1/me`, () =>
        HttpResponse.text("<html>bad gateway</html>", {
          status: 502,
          statusText: "Bad Gateway",
        }),
      ),
    );

    await expect(garamFetch("/me", User)).rejects.toMatchObject({
      status: 502,
      kind: "unknown",
      message: "502 Bad Gateway",
    });
  });
});

// The expected failures a Server Action returns rather than throws
// (stack-nextjs.md §Errors — returned, thrown, or caught): a refusal
// and an outage come back as the state a form renders, in a sentence
// written for a person, and anything else — a contract garam broke, a
// bug in this application — is thrown on as the very error it was.
describe("garamFetchEveryPage", () => {
  const Page = z.object({
    users: z.array(User),
    nextPageToken: z.string().optional(),
  });

  it("follows each page's token until a page answers none", async () => {
    const asked: (string | null)[] = [];
    server.use(
      http.get(`${API_URL}/v1/people`, ({ request }) => {
        const url = new URL(request.url);
        asked.push(url.searchParams.get("pageToken"));
        expect(url.searchParams.get("q")).toBe("a");
        const token = url.searchParams.get("pageToken");
        return HttpResponse.json(
          token === null
            ? { users: [alice], nextPageToken: "t 1" }
            : { users: [{ ...alice, nickname: "second" }] },
        );
      }),
    );

    const all = await garamFetchEveryPage(
      "/people?q=a",
      Page,
      (page) => page.users,
    );

    expect(all.map((one) => one.nickname)).toEqual([alice.nickname, "second"]);
    expect(asked).toEqual([null, "t 1"]);
  });
});

describe("refusal", () => {
  it("writes a refusal's sentence from its status and kind, not its words", () => {
    // One message under two kinds reads differently, and two messages
    // under one kind read the same: the words are not what is matched.
    const denied = refusal(
      new GaramApiError(403, "org not found", "permission_denied"),
    );
    const missing = refusal(
      new GaramApiError(404, "org not found", "not_found"),
    );
    const missingTeam = refusal(
      new GaramApiError(404, "group not found", "not_found"),
    );

    expect(denied.message).toBe(
      "You don't have permission to do this. An owner or admin of the organization can grant it.",
    );
    expect(missing.message).toBe(
      "This no longer exists. It may have been deleted — reload the page to see what's there now.",
    );
    expect(missingTeam).toEqual(missing);
    expect(missing.message).not.toContain("org not found");
  });

  it("reads a pair for the operation that asked where it means something particular there", () => {
    const notFound = new GaramApiError(
      404,
      "invitation not found",
      "not_found",
    );

    expect(refusal(notFound, "acceptInvitation").message).toBe(
      "This invitation link isn't valid. Check that you opened the whole link, or ask for a new invitation.",
    );
    // The control: the same answer to an operation with no sentence of
    // its own for it reads the generic one.
    expect(refusal(notFound, "placeOrder").message).toBe(
      refusal(notFound).message,
    );
  });

  it("tells a used invitation from an expired one by reason", () => {
    const spent = (code: string) =>
      refusal(
        new GaramApiError(409, "invitation", "failed_precondition", { code }),
        "acceptInvitation",
      ).message;

    expect(spent("invitation_accepted")).toBe(
      "This invitation has already been used. Ask an admin of the organization for a new one.",
    );
    expect(spent("invitation_expired")).toBe(
      "This invitation has expired. Ask an admin of the organization to send you a new one.",
    );
  });

  it("tells the last owner it cannot go by reason, and reads the same status without it generically", () => {
    const answer = (code?: string) =>
      refusal(
        new GaramApiError(
          409,
          "member",
          "failed_precondition",
          code === undefined ? undefined : { code },
        ),
      ).message;

    expect(answer("last_owner")).toBe(
      "An organization keeps at least one owner. Make another member an owner first, or delete the organization.",
    );
    expect(answer()).not.toBe(answer("last_owner"));
  });

  it("reads a reason it does not know, or one named like an object's own key, by status and kind", () => {
    for (const code of ["a_code_added_later", "constructor", "toString"]) {
      expect(
        refusal(
          new GaramApiError(409, "invitation", "failed_precondition", { code }),
          "acceptInvitation",
        ).message,
      ).toMatch(/^This invitation can no longer be used/);
    }
  });

  it("quotes the server's text only inside a generic sentence for a refusal nothing maps", () => {
    expect(
      refusal(
        new GaramApiError(409, "the team is not empty", "failed_precondition"),
      ),
    ).toEqual({
      status: "error",
      message:
        "garam couldn't complete this request. It answered: “the team is not empty”",
    });
  });

  it("says an outage in its own sentence", () => {
    expect(refusal(new GaramUnreachableError())).toEqual({
      status: "error",
      message: "garam can't be reached right now. Try again in a moment.",
    });
  });

  it("says what an outage names, for the operation that met it", async () => {
    const refused = async () => {
      try {
        await garamFetch("/me", User);
      } catch (error) {
        return refusal(error, "requestEmailCode").message;
      }
      return "nothing was refused";
    };
    server.use(
      http.get(`${API_URL}/v1/me`, () =>
        problem(503, "unavailable", "server text", { reason: "mail_failed" }),
      ),
    );
    await expect(refused()).resolves.toBe(
      "The email couldn't be sent. Try again in a moment.",
    );

    // The control: a reason no sentence is written for reads as the
    // outage it is, with none of the server's text.
    server.use(
      http.get(`${API_URL}/v1/me`, () =>
        problem(503, "unavailable", "server text", { reason: "other" }),
      ),
    );
    await expect(refused()).resolves.toBe(
      "garam can't be reached right now. Try again in a moment.",
    );
  });

  it("throws anything else on unchanged", () => {
    const broken = new GaramContractError("/orgs");
    const bug = new TypeError("undefined is not a function");

    expect(thrownBy(broken)).toBe(broken);
    expect(thrownBy(bug)).toBe(bug);
    expect(thrownBy("not even an Error")).toBe("not even an Error");
  });

  // What refusal threw, compared by identity: a rethrow that wrapped or
  // copied the error would lose its stack and its class.
  function thrownBy(error: unknown): unknown {
    try {
      refusal(error);
    } catch (caught) {
      return caught;
    }
    return "nothing was thrown";
  }
});
