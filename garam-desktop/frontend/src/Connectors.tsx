import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { useCallback, useEffect, useState } from "react";

import type { Connector, ConnectorAnswer, HubCore, Participant } from "./hub";
import { message } from "./message";
import { usePolled } from "./usePolled";

// What the owner does about a step a connector's answer did not take,
// in words they act on.
export const unanswered = (answer: ConnectorAnswer) => {
  switch (answer.state) {
    case "noKeyring":
      return "This computer has no keyring to keep a connector’s token in. Install and start a Secret Service keyring, such as GNOME Keyring, then try again.";
    case "keyringLocked":
      return "The keyring is locked. Unlock it when your computer asks, then try again.";
    case "keyringRefused":
      return `The keyring refused: ${answer.detail}`;
    case "signInAgain":
      return "Its server refused the token, or the keyring no longer holds it. Remove the connector and add it again with a token the server accepts.";
    case "noAnswer":
      return `Its server doesn’t answer: ${answer.detail}`;
    case "done":
      return "";
  }
};

// The owner's connectors: each one's server, its tools and the bots
// given it, and adding one by hand.
export function Connectors({ core }: { core: HubCore }) {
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
  core: HubCore;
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
  const others = bots.filter((bot) => !connector.bots.includes(bot.id));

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
      <Tools core={core} id={connector.id} />
      <section aria-label="Bots given it" className="flex flex-col gap-2">
        <h3 className="text-xs font-semibold">Bots given it</h3>
        {connector.bots.length === 0 && (
          <p className="text-xs text-muted-foreground">No bot has it yet.</p>
        )}
        {connector.bots.length > 0 && (
          <ul className="flex flex-col gap-1">
            {connector.bots.map((bot) => (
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
function Tools({ core, id }: { core: HubCore; id: string }) {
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
