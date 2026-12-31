import { SettingsButton, SettingsFailure } from "@garam/design/settings/frame";
import {
  PROFILE_BUTTON,
  ProfileBlock,
  ProfileLine,
} from "@garam/design/settings/profile-parts";
import { ArrowUpRightIcon } from "lucide-react";
import { useState } from "react";

import type { SignInWays as Ways } from "../core/account";
import { useFormat, useT } from "../i18n";
import { message } from "../lib/message";
import type { Word } from "../messages.en";
import { WayIcon } from "./WayIcon";

// The ways a person can add, in the order they are offered.
const ADDABLE = ["google", "apple", "email"];

const NAMES: Record<string, Word> = {
  google: "profile.ways.google",
  apple: "profile.ways.apple",
  email: "profile.ways.email",
  username: "profile.ways.username",
};

// How the person signs in (ADR-0462). The app's session cannot change
// it, so each button opens the person's page on garam.sh.
export function SignInWays({
  ways: { ways, password, providers },
  openAccount,
}: {
  ways: Ways;
  openAccount: () => Promise<void>;
}) {
  const t = useT();
  const format = useFormat();
  const [failure, setFailure] = useState<string>();
  const held = ways ?? [];
  const more = ADDABLE.filter(
    (kind) =>
      providers?.includes(kind) && !held.some((way) => way.kind === kind),
  );
  const open = () => {
    setFailure(undefined);
    openAccount().catch((error: unknown) => setFailure(message(error, t)));
  };
  const button = (way: string, action: Word) => (
    <SettingsButton
      className={PROFILE_BUTTON}
      aria-label={t("profile.ways.named", { way, action: t(action) })}
      onClick={open}
    >
      {t(action)}
      <ArrowUpRightIcon aria-hidden />
    </SettingsButton>
  );
  return (
    <ProfileBlock id="sign-in-methods" title={t("profile.ways.title")}>
      {held.map(({ kind, addedAt }) => {
        const name = t(
          kind === "email" && password
            ? "profile.ways.emailPassword"
            : (NAMES[kind] ?? "profile.ways.other"),
        );
        return (
          <ProfileLine
            key={kind}
            mark={<WayIcon kind={kind} />}
            name={name}
            detail={t("profile.ways.addedOn", {
              date: format.date(addedAt, { month: "long", day: "numeric" }),
            })}
          >
            {password &&
              (kind === "email" || kind === "username") &&
              button(name, "profile.ways.password")}
            {/* The last way stays. */}
            {held.length > 1 && button(name, "profile.ways.disconnect")}
          </ProfileLine>
        );
      })}
      {more.map((kind) => {
        const name = t(NAMES[kind]);
        return (
          <ProfileLine key={kind} mark={<WayIcon kind={kind} />} name={name}>
            {button(name, "profile.ways.connect")}
          </ProfileLine>
        );
      })}
      {failure && (
        <li className="py-2">
          <SettingsFailure>{failure}</SettingsFailure>
        </li>
      )}
    </ProfileBlock>
  );
}
