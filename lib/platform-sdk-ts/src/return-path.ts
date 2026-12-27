/**
 * Where a visitor sent to sign in returns to afterwards. The console
 * carries the console address they asked for as `next`, and an
 * invitation among them keeps its token through the sign-in or the
 * registering that follows. The issuer sends a visitor it found
 * signed out to the site's `/login` with `continue`, its own
 * authorization request, which every way in lands on once a session
 * exists (ADR-0340).
 *
 * Both arrive in a URL anyone can write, so only a path on the console,
 * or the site's page of a person's ways to sign in (ADR-0462), is taken
 * as `next`, and only the issuer's authorization request as `continue`. Anything else — another origin, a protocol-relative
 * `//host`, a backslash a browser reads as a slash, a path hidden
 * behind percent-encoding — is dropped, and the caller lands where it
 * would have without one.
 */

/** The parameter `/login` and `/register` read the return path from. */
export const RETURN_PARAM = "next";

/**
 * The parameter the issuer sends a signed-out visitor to `/login`
 * with: the authorization request to continue to (ADR-0340).
 */
export const CONTINUE_PARAM = "continue";

/**
 * What a path the issuer continues to starts with: its authorization
 * endpoint on the site, under `/api`, with a query.
 */
const AUTHORIZE_PREFIX = "/api/oauth/authorize?";

/**
 * The request header an app's `proxy.ts` stamps a request with: the path
 * and query it asked for, so a page or an action that finds the
 * session gone can send the visitor to sign in carrying it. The proxy
 * overwrites whatever a client sent under this name, and every reader
 * passes it through `safeReturnPath` all the same.
 */
export const RETURN_PATH_HEADER = "x-garam-return-path";

const INVITATION_PATH = /^\/console\/invitations\/([^/?#]+)$/;

/** The bound on a return path, in UTF-8 bytes, as the backend counts. */
const MAX_RETURN_PATH_BYTES = 2048;

/**
 * The site's page where a person adds a way to sign in and takes one off,
 * which sends them to sign in again and back (ADR-0462).
 */
export const SIGN_IN_METHODS_PATH = "/sign-in-methods";

/** Where a sign-in lands when it carries no return path. */
export const DEFAULT_RETURN_PATH = "/console";

/**
 * `value` as a console path to return to, or null where it is not one:
 * `/console` or a path below it, as `safePath` bounds a path.
 */
export function safeReturnPath(value: unknown): string | null {
  const path = safePath(value);
  return path !== null && (path === "/console" || path.startsWith("/console/"))
    ? path
    : null;
}

/**
 * `value` as the issuer's authorization request to continue to, or
 * null where it is not one: a path starting `/api/oauth/authorize?`, as
 * `safePath` bounds a path. A `/login` given anything else lands as
 * though it were given none, so it sends no one off the site.
 */
export function safeContinuePath(value: unknown): string | null {
  const path = safePath(value);
  return path !== null && path.startsWith(AUTHORIZE_PREFIX) ? path : null;
}

/**
 * `value` as the site's page of a person's ways to sign in, with or
 * without a query, or null where it is not that page.
 */
export function safeSignInMethodsPath(value: unknown): string | null {
  const path = safePath(value);
  return path?.split("?", 1)[0] === SIGN_IN_METHODS_PATH ? path : null;
}

/**
 * `value` as where a sign-in lands: the authorization request it
 * continues to, a console path, or the page of the ways to sign in. garam-server's
 * `platform/internal/api/return_path.go` holds the same rule for the
 * provider sign-in, and `api/return-path-vectors.json` is the table
 * both are tested against.
 */
export function safeLandingPath(value: unknown): string | null {
  return (
    safeContinuePath(value) ??
    safeReturnPath(value) ??
    safeSignInMethodsPath(value)
  );
}

/**
 * `value` as an absolute path with no host, well-formed and at most
 * `MAX_RETURN_PATH_BYTES` in UTF-8, with no backslash, control
 * character or dot segment; null otherwise.
 */
function safePath(value: unknown): string | null {
  if (typeof value !== "string" || !value.isWellFormed()) return null;
  if (new TextEncoder().encode(value).length > MAX_RETURN_PATH_BYTES) {
    return null;
  }
  if (!value.startsWith("/") || value.startsWith("//")) return null;
  // A backslash or a control character is read by some browsers as a
  // path separator or dropped, either of which can turn a path on this
  // site into another origin's.
  if (/[\\\u0000-\u001f\u007f]/.test(value)) return null;
  if (hasDotSegment(value)) return null;
  return value;
}

/**
 * Whether `path` holds a `.` or `..` segment before its query, written
 * plainly or percent-encoded, which a browser's URL parser resolves. A
 * fragment counts as path, as garam-server's
 * `platform/internal/api/return_path.go` states.
 */
function hasDotSegment(path: string): boolean {
  return path
    .split("?", 1)[0]
    .split("/")
    .some((segment) => {
      const plain = segment.toLowerCase().replaceAll("%2e", ".");
      return plain === "." || plain === "..";
    });
}

/**
 * The invitation token a return path carries, or null where the path is
 * not an invitation's: `/console/invitations/{token}` and nothing below
 * or beside it.
 */
export function invitationTokenOf(path: string | null): string | null {
  const match = path === null ? null : INVITATION_PATH.exec(path);
  if (match === null) return null;
  try {
    return decodeURIComponent(match[1]);
  } catch {
    return null;
  }
}

/** `base` with `path` attached as its return parameter, where there is one. */
export function withReturnPath(base: string, path: string | null): string {
  return path === null
    ? base
    : `${base}?${new URLSearchParams({ [RETURN_PARAM]: path })}`;
}
