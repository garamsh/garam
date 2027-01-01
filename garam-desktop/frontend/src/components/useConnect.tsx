import { useBusyHands } from "@garam/design/hooks/use-handed";
import { SettingsButton } from "@garam/design/settings/frame";
import { Button } from "@garam/design/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@garam/design/ui/dialog";
import { LoaderCircleIcon } from "lucide-react";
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
  openLink: (url: string) => void | Promise<unknown>;
  copy: (text: string) => Promise<unknown>;
};

// The services the owner connects by signing in, by the key the core
// knows each by.
export const PROVIDERS = { github: "GitHub", notion: "Notion" } as const;

// What each service's connector does, said beside its name.
export const ABOUT = {
  github: "botConnectors.github",
  notion: "botConnectors.notion",
} as const satisfies Record<keyof typeof PROVIDERS, Word>;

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
    case ConnectorState.ConnectorRejected:
      return t("connectors.rejectedStart");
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
// under it. While the core waits for the sign-in the owner approves in
// the system's browser, a service with a code to enter there shows it in
// place, and one without it shows a dialog, where why it did not connect
// is said too.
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
  // Why a sign-in with no code to enter did not connect.
  const [unconnected, setUnconnected] = useState<string>();
  const [unopened, setUnopened] = useState(false);
  // From a sign-in that connected until the caller has read the connector:
  // until then it is not offered again, nor yet said to be connected.
  const [joining, setJoining] = useState(false);
  if (joining && !offer) setJoining(false);
  const open = (url: string) => {
    setUnopened(false);
    new Promise((resolve) => resolve(core.openLink(url))).catch(() =>
      setUnopened(true),
    );
  };
  // The core waits for the browser, and another app would not.
  useBusyHands(!!signIn);

  const start = () => {
    setBusy(true);
    setFailure(undefined);
    setEnded(undefined);
    setUnconnected(undefined);
    core
      .startConnectorSignIn(provider)
      .then(
        (answer) => {
          if (answer.state !== "done" || !answer.signIn) {
            setFailure(unanswered(t, answer));
            return;
          }
          setSignIn(answer.signIn);
          open(answer.signIn.verificationUri);
        },
        // Why is in the core's log.
        () => setFailure(t("connectors.startFailed", { service })),
      )
      .finally(() => setBusy(false));
  };
  const end = (words?: string, connected = false) => {
    if (signIn && !signIn.userCode && !connected) setUnconnected(words);
    else setEnded(words);
    setSignIn(undefined);
    if (connected && !again) setJoining(true);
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
          open={open}
          unopened={unopened}
          end={end}
        />
      ),
    };
  }
  const refused = unconnected !== undefined && (
    <SignInDialog service={service} close={() => setUnconnected(undefined)}>
      <DialogDescription role="alert">{unconnected}</DialogDescription>
      <DialogFooter>
        <Button variant="outline" onClick={() => setUnconnected(undefined)}>
          {t("connectors.close")}
        </Button>
        <Button onClick={start}>{t("connectors.retry")}</Button>
      </DialogFooter>
    </SignInDialog>
  );
  const told = joining && offer ? undefined : ended;
  return {
    button:
      offer && !joining ? (
        <SettingsButton
          aria-label={words && !busy ? label : undefined}
          disabled={busy}
          onClick={start}
        >
          {busy ? t("connectors.starting") : (words ?? label)}
        </SettingsButton>
      ) : undefined,
    said: (refused || told || failure) && (
      <section
        aria-label={t("connectors.connect", { service })}
        className="flex flex-col items-start gap-2"
      >
        {refused}
        {told && (
          <p role="status" className="text-xs text-muted-foreground">
            {told}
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
// The same of a sign-in with no code to enter.
const CODE_ENDINGS = {
  refused: "connectors.notAllowed",
  expired: "connectors.lapsed",
  cancelled: undefined,
} as const satisfies Record<keyof typeof ENDINGS, Word | undefined>;

// The dialog of a sign-in with no code to enter.
function SignInDialog({
  service,
  close,
  children,
}: {
  service: string;
  close: () => void;
  children: React.ReactNode;
}) {
  const t = useT();
  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent
        showCloseButton={false}
        onInteractOutside={(event) => event.preventDefault()}
      >
        <DialogHeader>
          <DialogTitle>{t("connectors.connect", { service })}</DialogTitle>
        </DialogHeader>
        {children}
      </DialogContent>
    </Dialog>
  );
}

// A sign-in the owner finishes at the service, read again until it ends.
function SignInWaiting({
  core,
  service,
  signIn,
  open,
  unopened,
  end,
}: {
  core: ConnectorsCore;
  service: string;
  signIn: SignIn;
  open: (url: string) => void;
  // The system's browser did not open.
  unopened: boolean;
  end: (words?: string, connected?: boolean) => void;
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
          true,
        );
        return;
      case SignInState.SignInFailed:
        end(t("connectors.signInFailed", { service }));
        return;
      case SignInState.SignInRejected:
        end(t("connectors.signInRejected", { service }));
        return;
      default: {
        const ending = (signIn.userCode ? ENDINGS : CODE_ENDINGS)[
          progress.state
        ];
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

  const notOpened = unopened && (
    <p role="alert" className="text-xs text-danger">
      {t("connectors.notOpened")}
    </p>
  );
  if (!signIn.userCode) {
    return (
      <SignInDialog service={service} close={cancel}>
        <DialogDescription>
          {t("connectors.approveInBrowser", { service })}
        </DialogDescription>
        <p
          role="status"
          className="flex items-center gap-2 text-sm text-muted-foreground"
        >
          <LoaderCircleIcon
            aria-hidden
            className="size-4 animate-spin motion-reduce:animate-none"
          />
          {t("connectors.waitingShort")}
        </p>
        {notOpened}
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
        <DialogFooter>
          <Button variant="outline" onClick={cancel}>
            {t("secrets.cancel")}
          </Button>
          <Button onClick={() => open(signIn.verificationUri)}>
            {t("connectors.openAgain", { service })}
          </Button>
        </DialogFooter>
      </SignInDialog>
    );
  }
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
      {notOpened}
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
          onClick={() => open(signIn.verificationUri)}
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
