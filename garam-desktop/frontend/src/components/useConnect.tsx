import { useBusyHands } from "@garam/design/hooks/use-handed";
import { SettingsButton } from "@garam/design/settings/frame";
import { Button } from "@garam/design/ui/button";
import { useCallback, useEffect, useState } from "react";

import {
  type ConnectorAnswer,
  ConnectorState,
  type HubCore,
  type SignIn,
  SignInState,
} from "../core/hub";
import { useT } from "../i18n";
import { message } from "../lib/message";
import { usePolled } from "../lib/usePolled";
import type { Word } from "../messages.en";

// What the connectors screen asks of the core: the hub, and the system's
// browser and clipboard for a sign-in.
export type ConnectorsCore = HubCore & {
  openLink: (url: string) => void;
  copy: (text: string) => Promise<unknown>;
};

// The services the owner connects by signing in, by the key the core
// knows each by.
export const PROVIDERS = { github: "GitHub" } as const;

// What the owner does about a step a connector's answer did not take,
// in words they act on.
export const unanswered = (
  t: ReturnType<typeof useT>,
  answer: ConnectorAnswer,
) => {
  switch (answer.state) {
    case ConnectorState.ConnectorNoKeyring:
      return t("connectors.noKeyring");
    case ConnectorState.ConnectorKeyringLocked:
      return t("secrets.locked");
    case ConnectorState.ConnectorKeyringRefused:
      return t("secrets.refused", { detail: answer.detail });
    case ConnectorState.ConnectorSignInAgain:
      return t("connectors.signInAgain");
    case ConnectorState.ConnectorNoAnswer:
      return t("connectors.noAnswer", { detail: message(answer.detail, t) });
    case ConnectorState.ConnectorDone:
      return "";
    default:
      // Go's zero value, which the core never answers.
      return answer.state satisfies ConnectorState.$zero;
  }
};

interface ConnectProps {
  core: ConnectorsCore;
  provider: keyof typeof PROVIDERS;
  // Whether the button shows: not where the connector is kept and
  // answers, though how the last sign-in ended still does.
  offer: boolean;
  // Whether it signs a kept connector in again.
  again?: boolean;
  changed: () => void;
  // The button's own words, where the row beside it names the service.
  words?: string;
}

// Connecting a service by signing in to it: the button, and what is said
// under it, the code the owner enters at the service in the system's
// browser while the core waits for the sign-in among them.
export function useConnect({
  core,
  provider,
  offer,
  again = false,
  changed,
  words,
}: ConnectProps) {
  const t = useT();
  const service = PROVIDERS[provider];
  const label = again
    ? t("connectors.signInAgainTo", { service })
    : t("connectors.connect", { service });
  const [signIn, setSignIn] = useState<SignIn>();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const [ended, setEnded] = useState<string>();
  // The core waits for the browser, and another app would not.
  useBusyHands(!!signIn);

  const start = () => {
    setBusy(true);
    setFailure(undefined);
    setEnded(undefined);
    core
      .startConnectorSignIn(provider)
      .then(
        (answer) => {
          if (answer.state !== "done" || !answer.signIn) {
            setFailure(unanswered(t, answer));
            return;
          }
          setSignIn(answer.signIn);
          core.openLink(answer.signIn.verificationUri);
        },
        (error) =>
          setFailure(
            t("connectors.startFailed", { service, reason: message(error) }),
          ),
      )
      .finally(() => setBusy(false));
  };
  const end = (words?: string) => {
    setSignIn(undefined);
    setEnded(words);
    changed();
  };

  if (signIn) {
    return {
      button: undefined,
      said: (
        <SignInWaiting
          core={core}
          service={service}
          signIn={signIn}
          end={end}
        />
      ),
    };
  }
  return {
    button: offer ? (
      <SettingsButton
        aria-label={words && !busy ? label : undefined}
        disabled={busy}
        onClick={start}
      >
        {busy ? t("connectors.starting") : (words ?? label)}
      </SettingsButton>
    ) : undefined,
    said: (ended || failure) && (
      <section
        aria-label={t("connectors.connect", { service })}
        className="flex flex-col items-start gap-2"
      >
        {ended && (
          <p role="status" className="text-xs text-muted-foreground">
            {ended}
          </p>
        )}
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
      </section>
    ),
  };
}

// What the owner says each way a sign-in ends, but the one that keeps
// the connector.
const ENDINGS = {
  refused: "connectors.refusedAt",
  expired: "connectors.expired",
  cancelled: undefined,
} as const satisfies Record<string, Word | undefined>;

// A sign-in the owner finishes at the service: the code and where to
// enter it, read again until it ends.
function SignInWaiting({
  core,
  service,
  signIn,
  end,
}: {
  core: ConnectorsCore;
  service: string;
  signIn: SignIn;
  end: (words?: string) => void;
}) {
  const t = useT();
  const read = useCallback(
    () => core.connectorSignInProgress(signIn.id),
    [core, signIn.id],
  );
  const { data: progress, failure } = usePolled(read);
  const [copied, setCopied] = useState(false);
  const [cancelFailure, setCancelFailure] = useState<string>();

  const state = progress?.state;
  useEffect(() => {
    // Go's zero value, which the core never answers, ends nothing.
    if (
      !progress ||
      progress.state === SignInState.SignInWaiting ||
      progress.state === SignInState.$zero
    )
      return;
    switch (progress.state) {
      case SignInState.SignInDone:
        end(
          t("connectors.connected", {
            name: progress.connector?.name ?? service,
          }),
        );
        return;
      case SignInState.SignInFailed:
        end(
          t("connectors.signInFailed", {
            service,
            reason: message(progress.detail, t),
          }),
        );
        return;
      default: {
        const ending = ENDINGS[progress.state];
        end(ending && t(ending, { service }));
      }
    }
    // end is called once, as the state leaves waiting.
  }, [state]);

  const cancel = () => {
    setCancelFailure(undefined);
    core.cancelConnectorSignIn(signIn.id).then(
      () => end(),
      (error) =>
        setCancelFailure(
          t("connectors.cancelFailed", { reason: message(error) }),
        ),
    );
  };

  return (
    <section
      aria-label={t("connectors.signingIn", { service })}
      className="flex flex-col gap-3 rounded-xl border bg-card px-4 py-3"
    >
      <p className="text-sm">{t("connectors.enterCode", { service })}</p>
      <p className="font-mono text-2xl font-semibold tracking-widest">
        {signIn.userCode}
      </p>
      <p role="status" className="text-xs text-muted-foreground">
        {t("connectors.waiting", { service })}
      </p>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("connectors.signInUnreadable", { reason: failure })}
        </p>
      )}
      {cancelFailure && (
        <p role="alert" className="text-xs text-danger">
          {cancelFailure}
        </p>
      )}
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="ghost" size="sm" onClick={cancel}>
          {t("secrets.cancel")}
        </Button>
        <Button
          variant="outline"
          size="sm"
          onClick={() => core.openLink(signIn.verificationUri)}
        >
          {t("connectors.openAgain", { service })}
        </Button>
        <Button
          variant="outline"
          size="sm"
          onClick={() => core.copy(signIn.userCode).then(() => setCopied(true))}
        >
          {copied ? t("connectors.copied") : t("connectors.copy")}
        </Button>
      </div>
    </section>
  );
}

// Signs a kept connector in again.
export function Connect(props: Parameters<typeof useConnect>[0]) {
  const { button, said } = useConnect(props);
  if (!button && !said) return null;
  return (
    <div className="flex flex-col items-start gap-2">
      {said}
      {button}
    </div>
  );
}
