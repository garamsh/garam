import { useCallback, useContext, useEffect, useRef, useState } from "react";

import { ADDS, useAccounts } from "../auth/accounts";
import { type Secret } from "../core/hub";
import { ListingState, LoginState } from "../core/place";
import { PlaceStateContext } from "../computer/PlaceState";
import { useDaemonRead } from "../lib/useDaemonRead";
import { type ChatCore } from "./Chat";
import { useBotsHere } from "../lib/platform";

// What stands between this PC's bots and Claude: its login and the
// sandbox that gives a bot its workspace.
export function useClaudeState(core: ChatCore, open?: string) {
  // Whether this PC has no Claude Code, one too old for the place's
  // logins, or no Claude login at a daemon that does not name the bots
  // that wait for one. The last two come with the owner's secrets,
  // since a bot given a model key needs no login. A later read takes
  // the place of one still on its way.
  const place = useContext(PlaceStateContext);
  // Where no bot runs there is no login or sandbox to read.
  const botsHere = useBotsHere();
  const [noClaude, setNoClaude] = useState<
    "install" | { keys: Secret[]; old: boolean }
  >();
  const claudeReads = useRef(0);
  const claudeFollows = useRef(false);
  const readClaude = useCallback(async () => {
    if (!botsHere) return true;
    const at = ++claudeReads.current;
    const read = async () => {
      const { state, login, waitingNamed } = await core.login();
      if (at === claudeReads.current) claudeFollows.current = !!waitingNamed;
      if (login?.state === "notInstalled") return "install";
      const out =
        !waitingNamed &&
        (login?.state === "missing" || login?.state === "expired");
      const old = login?.state === "unsupported";
      if (state !== LoginState.LoginNone && !out && !old) return undefined;
      return { keys: await core.secrets().catch(() => []), old };
    };
    let failed = false;
    const found = await read().catch(() => {
      failed = true;
      return undefined;
    });
    if (at !== claudeReads.current) return;
    if (found) claudeFollows.current = true;
    setNoClaude(found);
    return !failed;
  }, [core, botsHere]);
  // Read again as a chat opens and as the service comes and goes.
  const readAsShown = useCallback(readClaude, [readClaude, place, open]);
  useDaemonRead(readAsShown);
  // And with the accounts, which a sign-in changes. A daemon that does
  // not name the bots that wait runs Claude Code for each read, so it
  // is asked this often only while the chat says something of its
  // answer.
  const accounts = useAccounts().engines[ADDS]?.answer;
  useEffect(() => {
    if (claudeFollows.current) void readClaude();
  }, [readClaude, accounts]);
  // Whether the service says the host sandbox, which gives a bot its
  // workspace, is not ready (ADR-0361); read as the Claude login is.
  const [noSandbox, setNoSandbox] = useState(false);
  const readSandbox = useCallback(
    async (current: () => boolean) => {
      if (!botsHere) return true;
      try {
        const answer = await core.daemonStatus();
        if (!current()) return;
        setNoSandbox(
          answer.state === ListingState.ListingRead &&
            (answer.status.providers ?? []).some(
              (one) => one.name === "host-sandbox" && !one.ready,
            ),
        );
        return answer.state !== ListingState.ListingDown;
      } catch {
        if (current()) setNoSandbox(false);
        return false;
      }
    },
    [core, place, open, botsHere],
  );
  useDaemonRead(readSandbox);
  return { noClaude, readClaude, accounts, noSandbox };
}
