import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { useCallback, useEffect, useState } from "react";

import {
  type Connector,
  type ConnectorAnswer,
  ConnectorState,
  type HubCore,
  type Participant,
  type SignIn,
  SignInState,
} from "./hub";
import { message } from "./message";
import { usePolled } from "./usePolled";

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
export const unanswered = (answer: ConnectorAnswer) => {
  switch (answer.state) {
    case ConnectorState.ConnectorNoKeyring:
      return "This computer has no keyring to keep a connector’s token in. Install and start a Secret Service keyring, such as GNOME Keyring, then try again.";
    case ConnectorState.ConnectorKeyringLocked:
      return "The keyring is locked. Unlock it when your computer asks, then try again.";
    case ConnectorState.ConnectorKeyringRefused:
      return `The keyring refused: ${answer.detail}`;
    case ConnectorState.ConnectorSignInAgain:
      return "Its server refused the token, or the keyring no longer holds it. Remove the connector and add it again with a token the server accepts.";
    case ConnectorState.ConnectorNoAnswer:
      return `Its server doesn’t answer: ${answer.detail}`;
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
  const { data: all, failure, refresh } = usePolled(core.connectors);
  const participants = usePolled(core.participants).data;
  const bots = participants?.filter((one) => one.kind === "bot") ?? [];

  return (
    <div className="flex flex-col gap-4">
      <h1 className="pt-2 text-2xl font-bold tracking-tight">Connectors</h1>
      <p className="text-sm text-muted-foreground">
        A connector lets the bots you give it use a service’s tools. The app
        calls the service itself, so its token never reaches a bot.
      </p>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t read the connectors: {failure}
        </p>
      )}
      {all && (
        <Connect
          core={core}
          provider="github"
          offer={!all.some((one) => one.provider === "github")}
          changed={refresh}
        />
      )}
      {all?.length === 0 && (
        <p className="text-sm text-muted-foreground">No connectors yet.</p>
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
    </div>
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
  const [busy, setBusy] = useState(false);
  // Kept here, as what failed may be gone from the next read.
  const [failure, setFailure] = useState<string>();
  const [removing, setRemoving] = useState(false);
  const [chosen, setChosen] = useState("");
  const nameOf = (id: string) => bots.find((bot) => bot.id === id)?.name ?? id;
  const given = connector.bots ?? [];
  const others = bots.filter((bot) => !given.includes(bot.id));

  const step = (what: string, call: () => Promise<string | void>) => {
    setBusy(true);
    setFailure(undefined);
    call()
      .then(
        (unanswered) => unanswered && setFailure(unanswered),
        (error) => setFailure(`Couldn’t ${what}: ${message(error)}`),
      )
      .finally(() => {
        setBusy(false);
        changed();
      });
  };
  const remove = () =>
    step("remove the connector", async () => {
      const answer = await core.removeConnector(connector.id);
      setRemoving(false);
      return unanswered(answer);
    });
  const give = (event: React.FormEvent) => {
    event.preventDefault();
    const bot = chosen;
    if (!bot) return;
    setChosen("");
    step("give the connector", () => core.giveConnector(connector.id, bot));
  };

  return (
    <article
      aria-label={connector.name}
      className="flex flex-col gap-3 rounded-xl border bg-card px-4 py-3"
    >
      <div className="flex flex-col gap-0.5">
        <h2 className="text-sm font-semibold">{connector.name}</h2>
        <p className="font-mono text-xs break-all text-muted-foreground">
          {connector.serverUrl}
        </p>
      </div>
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
      <section aria-label="Bots given it" className="flex flex-col gap-2">
        <h3 className="text-xs font-semibold">Bots given it</h3>
        {given.length === 0 && (
          <p className="text-xs text-muted-foreground">No bot has it yet.</p>
        )}
        {given.length > 0 && (
          <ul className="flex flex-col gap-1">
            {given.map((bot) => (
              <li key={bot} className="flex items-center gap-2 text-sm">
                {nameOf(bot)}
                <Button
                  variant="ghost"
                  size="sm"
                  className="ml-auto"
                  disabled={busy}
                  onClick={() =>
                    step("take the connector back", () =>
                      core.takeBackConnector(connector.id, bot),
                    )
                  }
                >
                  Take back from {nameOf(bot)}
                </Button>
              </li>
            ))}
          </ul>
        )}
        {others.length > 0 && (
          <form onSubmit={give} className="flex items-center gap-2">
            <label className="flex items-center gap-2 text-xs">
              Give it to
              <select
                value={chosen}
                disabled={busy}
                onChange={(event) => setChosen(event.target.value)}
                className="h-8 rounded-md border bg-background px-2 text-sm"
              >
                <option value="">Choose a bot</option>
                {others.map((bot) => (
                  <option key={bot.id} value={bot.id}>
                    {bot.name}
                  </option>
                ))}
              </select>
            </label>
            <Button type="submit" size="sm" disabled={busy || !chosen}>
              Give
            </Button>
          </form>
        )}
      </section>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {removing ? (
        <div
          role="group"
          aria-label={`Remove ${connector.name}?`}
          className="flex flex-col gap-2 rounded-lg border px-3 py-2"
        >
          <p className="text-sm">
            Remove {connector.name}? Every bot loses it, and its token leaves
            the keyring.
          </p>
          <div className="flex justify-end gap-2">
            <Button
              variant="outline"
              size="sm"
              disabled={busy}
              onClick={() => setRemoving(false)}
            >
              Keep it
            </Button>
            <Button
              variant="destructive"
              size="sm"
              disabled={busy}
              onClick={remove}
            >
              Remove {connector.name}
            </Button>
          </div>
        </div>
      ) : (
        <Button
          variant="outline"
          size="sm"
          className="self-end"
          disabled={busy}
          onClick={() => setRemoving(true)}
        >
          Remove
        </Button>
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
      Check again
    </Button>
  );
  if (failure) {
    return (
      <div className="flex flex-col gap-1">
        <p role="alert" className="text-xs text-danger">
          Couldn’t ask its server: {failure}
        </p>
        {again}
      </div>
    );
  }
  if (!answer) {
    return (
      <p role="status" className="text-xs text-muted-foreground">
        Asking its server…
      </p>
    );
  }
  if (answer.state === "signInAgain" && signInAgain) {
    return (
      <div className="flex flex-col gap-1">
        <p role="alert" className="text-xs text-danger">
          {connector.name} refused its token, or the keyring no longer holds it.
          Sign in again: the bots given it keep it.
        </p>
        {signInAgain(() => setAsked((n) => n + 1))}
      </div>
    );
  }
  if (answer.state !== "done") {
    return (
      <div className="flex flex-col gap-1">
        <p role="alert" className="text-xs text-danger">
          {unanswered(answer)}
        </p>
        {again}
      </div>
    );
  }
  const tools = answer.tools ?? [];
  return (
    <section aria-label="Tools" className="flex flex-col gap-1">
      <p className="text-xs text-ok">
        Its server answers with{" "}
        {tools.length === 1 ? "1 tool" : `${tools.length} tools`}.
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
  const [shown, setShown] = useState(false);
  const [name, setName] = useState("");
  const [serverUrl, setServerUrl] = useState("");
  const [token, setToken] = useState("");
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const [kept, setKept] = useState<string>();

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
            setFailure(unanswered(answer));
            return;
          }
          setName("");
          setServerUrl("");
          setToken("");
          setKept(answer.connector?.name ?? name);
          added();
        },
        (error) => setFailure(`Couldn’t add the connector: ${message(error)}`),
      )
      .finally(() => setBusy(false));
  };

  return (
    <section aria-label="Advanced" className="flex flex-col gap-3 pt-2">
      <Button
        type="button"
        variant="ghost"
        size="sm"
        className="self-start"
        aria-expanded={shown}
        onClick={() => setShown(!shown)}
      >
        Advanced: add an MCP server by hand
      </Button>
      {kept && (
        <p role="status" className="text-xs text-muted-foreground">
          Added {kept}.
        </p>
      )}
      {shown && (
        <form
          onSubmit={submit}
          aria-label="Add an MCP server"
          className="flex flex-col gap-4 rounded-xl border px-4 py-3"
        >
          <fieldset disabled={busy} className="flex flex-col gap-4">
            <label className="flex flex-col gap-1.5 text-sm font-medium">
              Name
              <Input
                value={name}
                onChange={(event) => setName(event.target.value)}
                className="font-normal"
              />
            </label>
            <label className="flex flex-col gap-1.5 text-sm font-medium">
              Server URL
              <Input
                type="url"
                value={serverUrl}
                onChange={(event) => setServerUrl(event.target.value)}
                placeholder="https://example.com/mcp"
                className="font-normal"
              />
            </label>
            <label className="flex flex-col gap-1.5 text-sm font-medium">
              Token (optional)
              <Input
                type="password"
                autoComplete="off"
                value={token}
                onChange={(event) => setToken(event.target.value)}
                className="font-normal"
              />
              <span className="text-xs font-normal text-muted-foreground">
                Kept in your computer’s keyring, sent only to this server.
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
                {busy ? "Adding…" : "Add connector"}
              </Button>
            </div>
          </fieldset>
        </form>
      )}
    </section>
  );
}

// Connecting a service by signing in to it: the button, then the code
// the owner enters at the service in the system's browser while the core
// waits for the sign-in.
function Connect({
  core,
  provider,
  offer,
  again = false,
  changed,
}: {
  core: ConnectorsCore;
  provider: keyof typeof PROVIDERS;
  // Whether the button shows: not where the connector is kept and
  // answers, though how the last sign-in ended still does.
  offer: boolean;
  // Whether it signs a kept connector in again.
  again?: boolean;
  changed: () => void;
}) {
  const service = PROVIDERS[provider];
  const label = again ? `Sign in to ${service} again` : `Connect ${service}`;
  const [signIn, setSignIn] = useState<SignIn>();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const [ended, setEnded] = useState<string>();

  const start = () => {
    setBusy(true);
    setFailure(undefined);
    setEnded(undefined);
    core
      .startConnectorSignIn(provider)
      .then(
        (answer) => {
          if (answer.state !== "done" || !answer.signIn) {
            setFailure(unanswered(answer));
            return;
          }
          setSignIn(answer.signIn);
          core.openLink(answer.signIn.verificationUri);
        },
        (error) =>
          setFailure(
            `Couldn’t start signing in to ${service}: ${message(error)}`,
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
    return (
      <SignInWaiting core={core} service={service} signIn={signIn} end={end} />
    );
  }
  if (!offer && !ended && !failure) return null;
  return (
    <section
      aria-label={`Connect ${service}`}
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
      {offer && (
        <Button disabled={busy} onClick={start}>
          {busy ? "Starting…" : label}
        </Button>
      )}
    </section>
  );
}

// What the owner says each way a sign-in ends, but the one that keeps
// the connector.
const ENDINGS = {
  refused: (service: string) => `You refused the sign-in at ${service}.`,
  expired: () => "The code expired before it was entered. Try again.",
  cancelled: () => undefined,
} as const;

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
        end(`Connected ${progress.connector?.name ?? service}.`);
        return;
      case SignInState.SignInFailed:
        end(`Couldn’t sign in to ${service}: ${progress.detail}`);
        return;
      default:
        end(ENDINGS[progress.state](service));
    }
    // end is called once, as the state leaves waiting.
  }, [state]);

  const cancel = () => {
    setCancelFailure(undefined);
    core.cancelConnectorSignIn(signIn.id).then(
      () => end(),
      (error) => setCancelFailure(`Couldn’t cancel: ${message(error)}`),
    );
  };

  return (
    <section
      aria-label={`Signing in to ${service}`}
      className="flex flex-col gap-3 rounded-xl border bg-card px-4 py-3"
    >
      <p className="text-sm">
        Enter this code on the {service} page that opened in your browser:
      </p>
      <p className="font-mono text-2xl font-semibold tracking-widest">
        {signIn.userCode}
      </p>
      <p role="status" className="text-xs text-muted-foreground">
        Waiting for you to approve it at {service}…
      </p>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t read the sign-in: {failure}
        </p>
      )}
      {cancelFailure && (
        <p role="alert" className="text-xs text-danger">
          {cancelFailure}
        </p>
      )}
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="ghost" size="sm" onClick={cancel}>
          Cancel
        </Button>
        <Button
          variant="outline"
          size="sm"
          onClick={() => core.openLink(signIn.verificationUri)}
        >
          Open {service} again
        </Button>
        <Button
          variant="outline"
          size="sm"
          onClick={() => core.copy(signIn.userCode).then(() => setCopied(true))}
        >
          {copied ? "Copied" : "Copy code"}
        </Button>
      </div>
    </section>
  );
}
