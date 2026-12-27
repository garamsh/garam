import { useCallback, useContext, useEffect, useRef, useState } from "react";

import { ADDS, useAccounts } from "../auth/accounts";
import { type Secret } from "../core/hub";
import { ListingState, LoginState } from "../core/place";
import { PlaceStateContext } from "../computer/PlaceState";
import { type ChatCore } from "./Chat";

// What stands between this PC's bots and Claude: its login and the
// sandbox that gives a bot its workspace.
export function useClaudeState(core: ChatCore, open?: string) {
  // Whether this PC has no Claude Code, one too old for the place's
  // logins, or no Claude login at a daemon that does not name the bots
  // that wait for one. The last two come with the owner's secrets,
  // since a bot given a model key needs no login. A later read takes
  // the place of one still on its way.
  const place = useContext(PlaceStateContext);
  const [noClaude, setNoClaude] = useState<
    "install" | { keys: Secret[]; old: boolean }
  >();
  const claudeReads = useRef(0);
  const claudeFollows = useRef(false);
  const readClaude = useCallback(async () => {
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
    const found = await read().catch(() => undefined);
    if (at !== claudeReads.current) return;
    if (found) claudeFollows.current = true;
    setNoClaude(found);
  }, [core]);
  // Read again as a chat opens and as the service comes and goes.
  useEffect(() => void readClaude(), [readClaude, place, open]);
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
  useEffect(() => {
    core.daemonStatus().then(
      (answer) =>
        setNoSandbox(
          answer.state === ListingState.ListingRead &&
            (answer.status.providers ?? []).some(
              (one) => one.name === "host-sandbox" && !one.ready,
            ),
        ),
      () => setNoSandbox(false),
    );
  }, [core, place, open]);
  return { noClaude, readClaude, accounts, noSandbox };
}
