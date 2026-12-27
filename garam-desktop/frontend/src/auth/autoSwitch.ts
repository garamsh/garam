// What this PC remembers of the switches that move a bot on to the next
// account at a usage limit, and how the app settles Claude's where the
// place cannot tell what the person chose.
import type { AccountSwitching } from "./accounts";

// Whether the person has been asked about moving on by itself, which is
// asked once on this PC and never of Claude.
const ASKED = "garam-desktop:account-auto-switch-asked";
// Whether the person has Claude's switch off.
const CLAUDE_OFF = "garam-desktop:account-auto-switch-claude-off";

function marked(key: string) {
  try {
    return localStorage.getItem(key) === "1";
  } catch {
    return false;
  }
}

function mark(key: string, on: boolean) {
  try {
    if (on) localStorage.setItem(key, "1");
    else localStorage.removeItem(key);
  } catch {
    // Without storage the person is asked again, and Claude's switch
    // is settled off where nothing has set it.
  }
}

// Whether this PC marked neither that the person was asked nor that
// they turned Claude's off. Marks that cannot be read say nothing, so
// it is not taken so.
function unmarked() {
  try {
    return (
      localStorage.getItem(ASKED) !== "1" &&
      localStorage.getItem(CLAUDE_OFF) !== "1"
    );
  } catch {
    return false;
  }
}

export const asked = () => marked(ASKED);
export const markAsked = () => mark(ASKED, true);
export const markClaude = (on: boolean) => mark(CLAUDE_OFF, !on);

// Reads the switches, first settling Claude's where nothing has set it:
// an older app asked before it turned the one switch on, so a PC it
// asked had it turned off since and any other never had it on.
export async function settledSwitches(switching: AccountSwitching) {
  const read = await switching.auto();
  if (!read || read.claude !== null) return read;
  await switching.settle(unmarked());
  return switching.auto();
}
