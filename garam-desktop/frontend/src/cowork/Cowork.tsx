import { Button } from "@garam/design/ui/button";
import { useCallback, useEffect, useMemo, useState } from "react";

import { useT } from "../i18n";
import { RowsLoading } from "../components/Loading";
import { InColumn } from "../menu/ListColumn";
import type { Word } from "../messages.en";
import { codeOf, message } from "../lib/message";
import { useRead } from "../lib/useRead";
import { SpaceCowork } from "./SpaceCowork";

type CoworkProps = Omit<Parameters<typeof SpaceCowork>[0], "owner"> & {
  // The signed-in account, absent until the core says who it is.
  account?: string;
  // Why the core could not say, and asks it again.
  accountFailure?: string;
  readAccount?: () => void;
};

// What stands until a space's Cowork is drawn: where the list alone is
// asked for, in the list's place, and otherwise under the frame's head,
// so its tabs answer meanwhile.
const standIn = (
  { away, home }: Pick<CoworkProps, "away" | "home">,
  shown: React.ReactNode,
) =>
  away ? (
    <InColumn>{shown}</InColumn>
  ) : home ? (
    <>
      {home.head}
      {shown}
    </>
  ) : (
    shown
  );

// A space's Cowork. An organization's waits until it is known whose it
// is, so that nothing one account left is shown to another.
export function Cowork({
  account,
  accountFailure,
  readAccount,
  ...props
}: CoworkProps) {
  const t = useT();
  if (props.space && !account)
    return standIn(
      props,
      accountFailure ? (
        <div className="flex flex-col items-start gap-3 p-6">
          <p role="alert" className="text-sm text-muted-foreground">
            {accountFailure}
          </p>
          <Button onClick={readAccount}>{t("shell.tryAgain")}</Button>
        </div>
      ) : (
        <RowsLoading />
      ),
    );
  const owner = props.space ? account! : "";
  if (!props.space) return <OwnCowork {...props} />;
  return <SpaceCowork key={owner} owner={owner} {...props} />;
}

// The person's own Cowork, drawn only once its key is had: without it
// nothing is read or written (ADR-0385), so it says so and asks again.
function OwnCowork(props: Parameters<typeof SpaceCowork>[0]) {
  const t = useT();
  const { core, space } = props;
  const cowork = useMemo(() => core.coworkSpace(space), [core, space]);
  const read = useCallback(() => cowork.pages.notices(), [cowork]);
  const notices = useRead(read);
  const [asking, setAsking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const unlock = () => {
    setAsking(true);
    setFailure(undefined);
    cowork.pages
      .unlock()
      .catch((error: unknown) =>
        // The line above already asks for the keyring: this says that
        // asking did not open it.
        setFailure(
          codeOf(error)?.code === "cowork.locked"
            ? t("cowork.stillLocked")
            : message(error, t),
        ),
      )
      .finally(() => {
        notices.refresh();
        setAsking(false);
      });
  };
  const locked = notices.data?.locked;
  // The core opens it by itself once the keyring is unlocked outside
  // this screen.
  const { refresh } = notices;
  useEffect(() => {
    if (!locked) return;
    const stop = cowork.pages.watch("", refresh);
    // It may have been unlocked before anything was listening.
    refresh();
    return stop;
  }, [cowork, locked, refresh]);
  if (!notices.data && !notices.failure) return standIn(props, <RowsLoading />);
  if (!locked) return <SpaceCowork {...props} />;
  return standIn(
    props,
    <div className="flex flex-col items-start gap-3 p-6">
      <p role="alert" className="text-sm text-muted-foreground">
        {failure ?? t(`error.${locked}` as Word)}
      </p>
      <Button disabled={asking} onClick={unlock}>
        {t("cowork.unlock")}
      </Button>
    </div>,
  );
}
