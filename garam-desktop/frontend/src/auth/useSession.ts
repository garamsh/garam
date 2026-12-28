import { useBusyHands } from "@garam/design/hooks/use-handed";
import { useEffect, useState } from "react";

import type { Person } from "../core/account";
import type { Core } from "../core/place";
import {
  dropCowork,
  keepCowork,
  strandedCowork,
  type Written,
} from "../cowork/coworkKept";
import { useLanguage, useT } from "../i18n";
import { message } from "../lib/message";
import { moveStored } from "../lib/stored";
import { forgetReads } from "../lib/useRead";
import type { AccountFailure } from "../menu/AppNotices";

// How long after one answer, or one failure, the core is asked again.
const REFRESH_MS = 5_000;

// Who is signed in on this PC, the keyring holding it, and the writes
// that sign in, sign out or rename the account.
export function useSession(core: Core) {
  const { refresh: refreshLanguage, forget: forgetLanguage } = useLanguage();
  const t = useT();
  // Absent until the core answers.
  const [signedIn, setSignedIn] = useState<boolean>();
  const [signingIn, setSigningIn] = useState(false);
  // The core waits for the browser, and another app would not.
  useBusyHands(signingIn);
  const [keyringLocked, setKeyringLocked] = useState(false);
  // The times the person tried to unlock it, after each of which it is
  // read again at once.
  const [unlockTried, setUnlockTried] = useState(0);
  const [accountFailure, setAccountFailure] = useState<AccountFailure>();
  // Signed out here without garam being reached, until the person signs
  // in.
  const [unreached, setUnreached] = useState(false);
  // garam ended the sign-in, until the person signs in.
  const [ended, setEnded] = useState(false);
  // Who is signed in, absent until the core could read it.
  const [person, setPerson] = useState<Person>();
  const [personFailure, setPersonFailure] = useState<string>();
  // The times the person asked to read the account again.
  const [personAsked, setPersonAsked] = useState(0);
  // The keyring can be locked and unlocked outside the app at any time.
  useEffect(() => {
    let current = true;
    let next: ReturnType<typeof setTimeout>;
    const read = () => {
      core
        .keyringLocked()
        // Unread is not said locked: the steps that need it answer.
        .catch(() => false)
        .then((locked) => {
          if (!current) return;
          setKeyringLocked(locked);
          next = setTimeout(read, REFRESH_MS);
        });
    };
    read();
    return () => {
      current = false;
      clearTimeout(next);
    };
  }, [core, unlockTried]);
  useEffect(() => {
    let current = true;
    let next: ReturnType<typeof setTimeout>;
    // A locked keyring fails this until it is unlocked, and reading it
    // shows no prompt.
    const read = () => {
      core.signedIn().then(
        (answer) => {
          if (!current) return;
          setSignedIn(answer);
          setAccountFailure(undefined);
        },
        (error: unknown) => {
          if (!current) return;
          setAccountFailure({
            word: "shell.readSignInFailed",
            reason: message(error, t),
          });
          next = setTimeout(read, REFRESH_MS);
        },
      );
    };
    read();
    return () => {
      current = false;
      clearTimeout(next);
    };
  }, [core]);
  // garam may end the sign-in at any time. A garam out of reach ends
  // none, and the person stays signed in.
  useEffect(() => {
    if (signedIn === undefined) return;
    let current = true;
    let next: ReturnType<typeof setTimeout>;
    const read = () => {
      core
        .signInEnded()
        .catch(() => false)
        .then((over) => {
          if (!current) return;
          if (over) {
            setEnded(true);
            setSignedIn(false);
          } else if (signedIn) next = setTimeout(read, REFRESH_MS);
        });
    };
    read();
    return () => {
      current = false;
      clearTimeout(next);
    };
  }, [core, signedIn]);
  useEffect(() => {
    if (!signedIn) return;
    let current = true;
    let next: ReturnType<typeof setTimeout>;
    const read = () => {
      core.me().then(
        (answer) => {
          if (!current) return;
          setPerson(answer);
          setPersonFailure(undefined);
        },
        (error: unknown) => {
          if (!current) return;
          setPersonFailure(message(error, t));
          next = setTimeout(read, REFRESH_MS);
        },
      );
    };
    read();
    return () => {
      current = false;
      clearTimeout(next);
      setPerson(undefined);
      setPersonFailure(undefined);
    };
  }, [core, signedIn, personAsked]);

  // No account is signed in, so none's language is this PC's.
  useEffect(() => {
    if (signedIn !== false) return;
    forgetLanguage();
    forgetReads();
  }, [signedIn, forgetLanguage]);
  const signedInNow = () => {
    setSigningIn(false);
    setSignedIn(true);
    forgetReads();
    setUnreached(false);
    setEnded(false);
    setAccountFailure(undefined);
    // The language this account chose, which may be another than this
    // PC last kept.
    refreshLanguage();
  };
  // The layout and stars kept under the old name follow the new one.
  const rename = async (name: string) => {
    const kept = await core.rename(name);
    if (person) {
      moveStored(`user:${person.name}`, `user:${kept}`);
      setPerson({ ...person, name: kept });
    }
  };
  // Signing out writes what the organizations' Cowork still holds, and
  // asks where it cannot: what is left is the account's and goes with it.
  const [parting, setParting] = useState<{
    written: Written[];
    end: () => void;
  }>();
  const part = async (end: () => void) => {
    if (await keepCowork(core, person?.id, true)) {
      setParting(undefined);
      return end();
    }
    setParting({ written: strandedCowork(core, person?.id, true), end });
  };
  const signOut = () => void part(endSession);
  const endSession = () => {
    setAccountFailure(undefined);
    core.signOut().then(
      ({ revoked }) => {
        dropCowork(core);
        setUnreached(!revoked);
        setSignedIn(false);
      },
      (error: unknown) => {
        setAccountFailure({
          word: "shell.signOutFailed",
          reason: message(error, t),
        });
      },
    );
  };

  return {
    signedIn,
    signingIn,
    setSigningIn,
    keyringLocked,
    // Reads the keyring again at once.
    tryKeyring: () => setUnlockTried((n) => n + 1),
    accountFailure,
    setAccountFailure,
    unreached,
    ended,
    person,
    personFailure,
    readPerson: () => setPersonAsked((n) => n + 1),
    signedInNow,
    rename,
    signOut,
    parting,
    setParting,
    part,
  };
}
