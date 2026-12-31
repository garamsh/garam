import { useBusyHands } from "@garam/design/hooks/use-handed";
import {
  SETTINGS_BOX,
  SettingsButton,
  SettingsFailure,
  SettingsRow,
  SettingsSection,
  SettingsTile,
  SettingsEmpty,
} from "@garam/design/settings/frame";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@garam/design/ui/select";
import { useUnsaved } from "@garam/design/settings/unsaved";
import { useCallback, useEffect, useState } from "react";

import {
  type Connector,
  type ConnectorAnswer,
  ConnectorState,
  type HubCore,
  type Participant,
  type SignIn,
  SignInState,
} from "../core/hub";
import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Word } from "../messages.en";
import { usePolled } from "../lib/usePolled";

// What the connectors screen asks of the core: the hub, and the system's
// browser and clipboard for a sign-in.
export type ConnectorsCore = HubCore & {
  openLink: (url: string) => void;
  copy: (text: string) => Promise<unknown>;
};

// The services the owner connects by signing in, by the key the core
// knows each by.
const PROVIDERS = { github: "GitHub" } as const;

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

// The owner's connectors: each one's server, its tools and the bots
// given it, and adding one by hand.
export function Connectors({ core }: { core: ConnectorsCore }) {
  const t = useT();
  const { data: all, failure, refresh } = usePolled(core.connectors);
  const participants = usePolled(core.participants).data;
  const bots = participants?.filter((one) => one.kind === "bot") ?? [];
  const github = useConnect({
    core,
    provider: "github",
    offer: !!all && !all.some((one) => one.provider === "github"),
    changed: refresh,
  });

  return (
    <SettingsSection
      id="services"
      title={t("connectors.services")}
      action={github.button}
    >
      <p className="text-sm text-muted-foreground">{t("connectors.about")}</p>
      {failure && (
        <SettingsFailure>
          {t("connectors.unreadable", { reason: failure })}
        </SettingsFailure>
      )}
      {github.said}
      {all?.length === 0 && (
        <SettingsEmpty>{t("connectors.none")}</SettingsEmpty>
      )}
      {all?.map((connector) => (
        <ConnectorCard
          key={connector.id}
          core={core}
          connector={connector}
          bots={bots}
          changed={refresh}
        />
      ))}
      <Advanced core={core} added={refresh} />
    </SettingsSection>
  );
}

function ConnectorCard({
  core,
  connector,
  bots,
  changed,
}: {
  core: ConnectorsCore;
  connector: Connector;
  bots: Participant[];
  changed: () => void;
}) {
  const t = useT();
  const [busy, setBusy] = useState(false);
  // Kept here, as what failed may be gone from the next read.
  const [failure, setFailure] = useState<string>();
  const [removing, setRemoving] = useState(false);
  const [chosen, setChosen] = useState("");
  const nameOf = (id: string) => bots.find((bot) => bot.id === id)?.name ?? id;
  const given = connector.bots ?? [];
  const others = bots.filter((bot) => !given.includes(bot.id));

  const step = (failed: Word, call: () => Promise<string | void>) => {
    setBusy(true);
    setFailure(undefined);
    call()
      .then(
        (unanswered) => unanswered && setFailure(unanswered),
        (error) => setFailure(t(failed, { reason: message(error) })),
      )
      .finally(() => {
        setBusy(false);
        changed();
      });
  };
  const remove = () =>
    step("connectors.removeFailed", async () => {
      const answer = await core.removeConnector(connector.id);
      setRemoving(false);
      return unanswered(t, answer);
    });
  const give = (event: React.FormEvent) => {
    event.preventDefault();
    const bot = chosen;
    if (!bot) return;
    setChosen("");
    step("connectors.giveFailed", () => core.giveConnector(connector.id, bot));
  };

  return (
    <article aria-label={connector.name} className={SETTINGS_BOX}>
      <SettingsRow
        leading={<SettingsTile>{connector.name.slice(0, 1)}</SettingsTile>}
        title={<h3>{connector.name}</h3>}
        detail={<span className="break-all">{connector.serverUrl}</span>}
        wrap
      >
        <SettingsButton disabled={busy} onClick={() => setRemoving(true)}>
          {t("secrets.remove")}
        </SettingsButton>
      </SettingsRow>
      {removing && (
        <div
          role="group"
          aria-label={t("connectors.removeAsk", { name: connector.name })}
          className="flex flex-col gap-2 px-4.5 py-3"
        >
          <p className="text-sm">
            {t("connectors.removeWarn", { name: connector.name })}
          </p>
          <div className="flex justify-end gap-2">
            <SettingsButton disabled={busy} onClick={() => setRemoving(false)}>
              {t("secrets.keep")}
            </SettingsButton>
            <SettingsButton
              variant="destructive"
              disabled={busy}
              onClick={remove}
            >
              {t("secrets.removeNamed", { name: connector.name })}
            </SettingsButton>
          </div>
        </div>
      )}
      <div className="px-4.5 py-3 empty:hidden">
        <Tools
          core={core}
          connector={connector}
          signInAgain={
            connector.provider in PROVIDERS
              ? (read: () => void) => (
                  <Connect
                    core={core}
                    provider={connector.provider as keyof typeof PROVIDERS}
                    offer
                    again
                    changed={() => {
                      changed();
                      read();
                    }}
                  />
                )
              : undefined
          }
        />
      </div>
      <section
        aria-label={t("connectors.givenTo")}
        className="flex flex-col gap-2 px-4.5 py-3"
      >
        <h4 className="text-sm font-semibold">{t("connectors.givenTo")}</h4>
        {given.length === 0 && (
          <p className="text-xs text-muted-foreground">
            {t("connectors.noBot")}
          </p>
        )}
        {given.length > 0 && (
          <ul className="flex flex-col gap-1">
            {given.map((bot) => (
              <li key={bot} className="flex items-center gap-2 text-sm">
                {nameOf(bot)}
                <SettingsButton
                  variant="ghost"
                  className="ml-auto font-normal"
                  disabled={busy}
                  onClick={() =>
                    step("connectors.takeBackFailed", () =>
                      core.takeBackConnector(connector.id, bot),
                    )
                  }
                >
                  {t("connectors.takeBack", { name: nameOf(bot) })}
                </SettingsButton>
              </li>
            ))}
          </ul>
        )}
        {others.length > 0 && (
          <form onSubmit={give} className="flex items-center gap-2">
            <label className="flex items-center gap-2 text-sm">
              {t("connectors.giveTo")}
              <Select value={chosen} disabled={busy} onValueChange={setChosen}>
                <SelectTrigger className="w-40">
                  <SelectValue placeholder={t("connectors.chooseBot")} />
                </SelectTrigger>
                <SelectContent position="popper">
                  {others.map((bot) => (
                    <SelectItem key={bot.id} value={bot.id}>
                      {bot.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </label>
            <SettingsButton type="submit" disabled={busy || !chosen}>
              {t("connectors.give")}
            </SettingsButton>
          </form>
        )}
      </section>
      {failure && (
        <p role="alert" className="px-4.5 py-3 text-xs text-danger">
          {failure}
        </p>
      )}
    </article>
  );
}

// Whether a connector's server answers, and its tools' names. It is read
// as the screen opens and on the owner's asking, as each reading is a
// call to the server.
function Tools({
  core,
  connector,
  signInAgain,
}: {
  core: HubCore;
  connector: Connector;
  // How the owner signs a provider's connector in again, given how the
  // tools are read again once they have.
  signInAgain?: (read: () => void) => React.ReactNode;
}) {
  const t = useT();
  const { id } = connector;
  // Absent while a reading is on its way.
  const [answer, setAnswer] = useState<ConnectorAnswer>();
  const [failure, setFailure] = useState<string>();
  const [asked, setAsked] = useState(0);

  const read = useCallback(() => {
    let current = true;
    setAnswer(undefined);
    setFailure(undefined);
    core.connectorTools(id).then(
      (next) => current && setAnswer(next),
      (error) => current && setFailure(message(error)),
    );
    return () => {
      current = false;
    };
  }, [core, id]);
  useEffect(read, [read, asked]);

  const again = (
    <Button
      variant="ghost"
      size="sm"
      className="self-start"
      onClick={() => setAsked((n) => n + 1)}
    >
      {t("connectors.checkAgain")}
    </Button>
  );
  if (failure) {
    return (
      <div className="flex flex-col gap-1">
        <p role="alert" className="text-xs text-danger">
          {t("connectors.askFailed", { reason: failure })}
        </p>
        {again}
      </div>
    );
  }
  if (!answer) {
    return (
      <p role="status" className="text-xs text-muted-foreground">
        {t("connectors.asking")}
      </p>
    );
  }
  if (answer.state === "signInAgain" && signInAgain) {
    return (
      <div className="flex flex-col gap-1">
        <p role="alert" className="text-xs text-danger">
          {t("connectors.refusedToken", { name: connector.name })}
        </p>
        {signInAgain(() => setAsked((n) => n + 1))}
      </div>
    );
  }
  if (answer.state !== "done") {
    return (
      <div className="flex flex-col gap-1">
        <p role="alert" className="text-xs text-danger">
          {unanswered(t, answer)}
        </p>
        {again}
      </div>
    );
  }
  const tools = answer.tools ?? [];
  return (
    <section aria-label={t("connectors.tools")} className="flex flex-col gap-1">
      <p className="text-xs text-ok">
        {tools.length === 1
          ? t("connectors.toolsOne")
          : t("connectors.toolsMany", { count: tools.length })}
      </p>
      {tools.length > 0 && (
        <ul className="flex flex-wrap gap-1">
          {tools.map((tool) => (
            <li
              key={tool.name}
              title={tool.description}
              className="rounded-md bg-muted px-1.5 py-0.5 font-mono text-xs"
            >
              {tool.name}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

// Adding a server by hand, under an advanced option. The token field is
// masked, cleared once the connector is kept, and never filled from the
// core.
function Advanced({ core, added }: { core: HubCore; added: () => void }) {
  const t = useT();
  const [shown, setShown] = useState(false);
  const [name, setName] = useState("");
  const [serverUrl, setServerUrl] = useState("");
  const [token, setToken] = useState("");
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const [kept, setKept] = useState<string>();
  useUnsaved(name !== "" || serverUrl !== "" || token !== "");
  useBusyHands(!!(name || serverUrl || token));

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setFailure(undefined);
    setKept(undefined);
    core
      .addConnector({ name, serverUrl, token })
      .then(
        (answer) => {
          if (answer.state !== "done") {
            setFailure(unanswered(t, answer));
            return;
          }
          setName("");
          setServerUrl("");
          setToken("");
          setKept(answer.connector?.name ?? name);
          added();
        },
        (error) =>
          setFailure(t("connectors.addFailed", { reason: message(error) })),
      )
      .finally(() => setBusy(false));
  };

  return (
    <section
      aria-label={t("connectors.advancedLabel")}
      className="flex flex-col gap-3 pt-2"
    >
      <SettingsButton
        type="button"
        variant="ghost"
        className="self-start"
        aria-expanded={shown}
        onClick={() => setShown(!shown)}
      >
        {t("connectors.advanced")}
      </SettingsButton>
      {kept && (
        <p role="status" className="text-xs text-muted-foreground">
          {t("connectors.added", { name: kept })}
        </p>
      )}
      {shown && (
        <form
          onSubmit={submit}
          aria-label={t("connectors.addServer")}
          className="flex flex-col gap-4 rounded-xl border bg-card p-4"
        >
          <fieldset disabled={busy} className="flex flex-col gap-4">
            <label className="flex flex-col gap-1.5 text-sm font-medium">
              {t("secrets.name")}
              <Input
                value={name}
                onChange={(event) => setName(event.target.value)}
                className="font-normal"
              />
            </label>
            <label className="flex flex-col gap-1.5 text-sm font-medium">
              {t("connectors.serverUrl")}
              <Input
                type="url"
                value={serverUrl}
                onChange={(event) => setServerUrl(event.target.value)}
                placeholder="https://example.com/mcp"
                className="font-normal"
              />
            </label>
            <label className="flex flex-col gap-1.5 text-sm font-medium">
              {t("connectors.token")}
              <Input
                type="password"
                autoComplete="off"
                value={token}
                onChange={(event) => setToken(event.target.value)}
                className="font-normal"
              />
              <span className="text-xs font-normal text-muted-foreground">
                {t("connectors.tokenKept")}
              </span>
            </label>
            {failure && (
              <p role="alert" className="text-xs text-danger">
                {failure}
              </p>
            )}
            <div className="flex justify-end">
              <Button
                type="submit"
                disabled={!name.trim() || !serverUrl.trim()}
              >
                {busy ? t("secrets.adding") : t("connectors.add")}
              </Button>
            </div>
          </fieldset>
        </form>
      )}
    </section>
  );
}

// Signs a kept connector in again.
function Connect(props: ConnectProps) {
  const { button, said } = useConnect(props);
  if (!button && !said) return null;
  return (
    <div className="flex flex-col items-start gap-2">
      {said}
      {button}
    </div>
  );
}

interface ConnectProps {
  core: ConnectorsCore;
  provider: keyof typeof PROVIDERS;
  // Whether the button shows: not where the connector is kept and
  // answers, though how the last sign-in ended still does.
  offer: boolean;
  // Whether it signs a kept connector in again.
  again?: boolean;
  changed: () => void;
}

// Connecting a service by signing in to it: the button, and what is said
// under it, the code the owner enters at the service in the system's
// browser while the core waits for the sign-in among them.
function useConnect({
  core,
  provider,
  offer,
  again = false,
  changed,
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
      <SettingsButton disabled={busy} onClick={start}>
        {busy ? t("connectors.starting") : label}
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
