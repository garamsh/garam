import { getSession } from "@/features/auth";
import { readLocale } from "@/lib/locale-server";
import { redirectToSignIn } from "@/lib/sign-in-redirect";

import { listConsoleOrgs } from "./console-orgs";
import { ShellList, ShellListSheet } from "./shell-list";
import { ShellRail } from "./shell-rail";

/**
 * The rail and the list column, and everything they need a request
 * for. The session check stays load-bearing here: `proxy.ts` only
 * checks that a cookie exists, so an expired or revoked session lands
 * on the login page rather than on an empty console.
 *
 * A read the API never answered degrades the control it fed rather
 * than dropping it, so the account menu stays reachable through an
 * outage. The layout mounts this behind a `<Suspense>` with no
 * boundary, so throwing here takes the whole shell down, and a shell
 * that renders is what leaves the page free to report the outage.
 */
export async function ConsoleShell() {
  const [orgs, session, locale] = await Promise.all([
    listConsoleOrgs(),
    getSession(),
    readLocale(),
  ]);
  if (session.status === "signed-out") {
    await redirectToSignIn();
  }
  const list = orgs.status === "ok" ? orgs.orgs : null;
  return (
    <>
      <ShellRail
        orgs={list}
        locale={locale}
        nickname={session.status === "signed-in" ? session.user.nickname : null}
      />
      <ShellList orgs={list} locale={locale} />
    </>
  );
}

/** The top bar's button that opens the list column where it has no room. */
export async function ConsoleShellMenu() {
  const [orgs, locale] = await Promise.all([listConsoleOrgs(), readLocale()]);
  return (
    <ShellListSheet
      orgs={orgs.status === "ok" ? orgs.orgs : null}
      locale={locale}
    />
  );
}
