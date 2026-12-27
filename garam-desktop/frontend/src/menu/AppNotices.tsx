import { useEffect, useRef, useState } from "react";

import { useT } from "../i18n";
import { type Notice, Notices, withoutSecrets } from "./Notices";
import type { AccessTrouble, Core } from "../core/place";
import { YOU } from "./shellMenu";

const ACCESS_TROUBLE_EVERY = 30_000;
// How long a failure the app is already retrying stays unsaid: past two
// more of the shell's reads.
export const QUIET_MS = 11_000;

// An action of the person's own on the account that did not go through,
// or the sign-in the app could not read.
export interface AccountFailure {
  word:
    | "shell.readSignInFailed"
    | "shell.signOutFailed"
    | "shell.disconnectFailed"
    | "shell.switchOrgFailed";
  reason: string;
}

// Whether present has held for QUIET_MS.
function useLasting(present: boolean): boolean {
  const [lasting, setLasting] = useState(false);
  useEffect(() => {
    if (!present) return;
    const after = setTimeout(() => setLasting(true), QUIET_MS);
    return () => {
      clearTimeout(after);
      setLasting(false);
    };
  }, [present]);
  return present && lasting;
}

// Gathers the problems and news of the whole app into the one line
// above the screens. What a screen shows in place is not repeated here,
// and news of an organization shows only in its space and the person's
// own.
export function AppNotices({
  core,
  space,
  organizations,
  account,
  dismissAccount,
  personFailure,
  personSaid = false,
  undo,
  dismissUndo,
  keyringLocked,
}: {
  core: Pick<Core, "onAccessNotice" | "accessTrouble" | "onRegistrationEnded">;
  space: string;
  organizations: ReadonlyMap<string, string>;
  account?: AccountFailure;
  dismissAccount: () => void;
  // Why the account could not be read.
  personFailure?: string;
  // The screen shown says that itself. The failure is still held, so
  // one dismissed stays dismissed.
  personSaid?: boolean;
  undo?: { name: string; reason: string };
  dismissUndo: () => void;
  keyringLocked: boolean;
}) {
  const t = useT();
  // The organizations that can see an inbox was opened.
  const [accessed, setAccessed] = useState<ReadonlySet<string>>(new Set());
  const [troubles, setTroubles] = useState<AccessTrouble[]>([]);
  const [ended, setEnded] = useState<{ organization: string; name: string }[]>(
    [],
  );
  // The retried failures the person dismissed, until each recovers.
  const [hidden, setHidden] = useState<ReadonlySet<string>>(new Set());

  const { onAccessNotice, accessTrouble, onRegistrationEnded } = core;
  useEffect(
    () => onAccessNotice((one) => setAccessed((all) => new Set([...all, one]))),
    [onAccessNotice],
  );
  useEffect(() => {
    let live = true;
    const read = () =>
      void accessTrouble().then(
        (found) => live && setTroubles(found),
        () => {},
      );
    read();
    const every = setInterval(read, ACCESS_TROUBLE_EVERY);
    return () => {
      live = false;
      clearInterval(every);
    };
  }, [accessTrouble]);
  useEffect(
    () =>
      onRegistrationEnded((one) =>
        setEnded((all) => [
          ...all.filter(
            (other) =>
              other.organization !== one.organization ||
              other.name !== one.name,
          ),
          one,
        ]),
      ),
    [onRegistrationEnded],
  );

  // The names seen in this run, so an organization the person has left
  // since is still named.
  const names = useRef(new Map<string, string>());
  for (const [id, name] of organizations) names.current.set(id, name);
  const here = (organization: string) =>
    space === YOU || space === organization;

  const signInUnread = account?.word === "shell.readSignInFailed";
  // A locked keyring is said where the account is, with its unlock.
  const signInLasting = useLasting(signInUnread && !keyringLocked);
  const personLasting = useLasting(personFailure !== undefined);

  // A dismissed one is said again once what is wrong with it differs.
  const troubleKey = (one: AccessTrouble) =>
    `trouble:${one.organization}/${one.name}/${one.full}/${one.error}`;
  const failing = [
    ...(signInUnread ? ["sign-in"] : []),
    ...(personFailure !== undefined ? ["person"] : []),
    ...troubles.map(troubleKey),
  ];
  const kept = [...hidden].filter((key) => failing.includes(key));
  if (kept.length < hidden.size) setHidden(new Set(kept));
  const hide = (key: string) => () => setHidden(new Set([...hidden, key]));

  const problems: Notice[] = [];
  if (account && !signInUnread)
    problems.push({
      key: "account",
      tone: "problem",
      text: t(account.word),
      dismiss: dismissAccount,
    });
  if (account && signInLasting)
    problems.push({
      key: "sign-in",
      tone: "problem",
      text: t(account.word),
      dismiss: hide("sign-in"),
    });
  if (personLasting && !personSaid)
    problems.push({
      key: "person",
      tone: "problem",
      text: t("shell.readPersonFailed"),
      dismiss: hide("person"),
    });
  if (undo)
    problems.push({
      key: "undo",
      tone: "problem",
      text: t("shell.undoFailed", { name: undo.name }),
      dismiss: dismissUndo,
    });
  for (const one of troubles) {
    if (!here(one.organization)) continue;
    const organization = names.current.get(one.organization);
    const full = one.failures === 0;
    problems.push({
      key: troubleKey(one),
      tone: "problem",
      text: organization
        ? t(full ? "shell.accessTroubleFull" : "shell.accessTrouble", {
            organization,
            name: one.name,
          })
        : t(
            full
              ? "shell.accessTroubleFullUnnamed"
              : "shell.accessTroubleUnnamed",
            { name: one.name },
          ),
      detail: full
        ? undefined
        : t("shell.accessFailures", { count: one.failures }),
      dismiss: hide(troubleKey(one)),
    });
  }

  const news: Notice[] = [];
  for (const one of accessed) {
    if (!here(one)) continue;
    const organization = names.current.get(one);
    news.push({
      key: `accessed:${one}`,
      tone: "news",
      text: organization
        ? t("shell.accessNotice", { organization })
        : t("shell.accessNoticeUnnamed"),
      dismiss: () =>
        setAccessed(
          (all) => new Set([...all].filter((other) => other !== one)),
        ),
    });
  }
  for (const one of ended) {
    if (!here(one.organization)) continue;
    const organization = names.current.get(one.organization);
    news.push({
      key: `ended:${one.organization}/${one.name}`,
      tone: "news",
      text: organization
        ? t("shell.registrationEnded", { organization, name: one.name })
        : t("shell.registrationEndedUnnamed", { name: one.name }),
      dismiss: () => setEnded((all) => all.filter((other) => other !== one)),
    });
  }

  // What was returned, and the IDs, are kept for whoever looks into it
  // and are not shown.
  const returned = [
    ...(account ? [`${account.word}: ${account.reason}`] : []),
    ...(personFailure !== undefined ? [`person: ${personFailure}`] : []),
    ...(undo ? [`undo ${undo.name}: ${undo.reason}`] : []),
    ...troubles.map(
      (one) => `access ${one.organization}/${one.name}: ${one.error}`,
    ),
  ]
    .map(withoutSecrets)
    .join("\n");
  useEffect(() => {
    if (returned) console.warn(returned);
  }, [returned]);

  return (
    <Notices
      notices={[...problems, ...news].filter((one) => !hidden.has(one.key))}
    />
  );
}
