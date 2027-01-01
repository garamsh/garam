import { useBusyHands } from "@garam/design/hooks/use-handed";
import {
  SETTINGS_BOX,
  SettingsButton,
  SettingsFailure,
  SettingsRow,
  SettingsSection,
  SettingsTile,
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
import { Fragment, useCallback, useEffect, useState } from "react";

import {
  type Connector,
  type ConnectorAnswer,
  type HubCore,
  type Participant,
} from "../core/hub";
import { useT } from "../i18n";
import {
  ABOUT,
  Connect,
  type ConnectorsCore,
  PROVIDERS,
  unanswered,
  useConnect,
} from "../components/useConnect";
import { message } from "../lib/message";
import type { Word } from "../messages.en";
import { usePolled } from "../lib/usePolled";

export type { ConnectorsCore };

// The owner's connectors: each one's server, its tools and the bots
// given it, and adding one by hand.
export function Connectors({
  core,
  children,
}: {
  core: ConnectorsCore;
  // The rows of what an organization connected.
  children?: React.ReactNode;
}) {
  const t = useT();
  const { data: all, failure, refresh } = usePolled(core.connectors);
  const participants = usePolled(core.participants).data;
  const bots = participants?.filter((one) => one.kind === "bot") ?? [];
  const offered = (provider: string) =>
    !!all && !all.some((one) => one.provider === provider);
  const connect = {
    core,
    changed: refresh,
    words: t("connectors.connectShort"),
  };
  const services = {
    github: useConnect({
      ...connect,
      provider: "github",
      offer: offered("github"),
    }),
    notion: useConnect({
      ...connect,
      provider: "notion",
      offer: offered("notion"),
    }),
  };
  const keys = Object.keys(PROVIDERS) as (keyof typeof PROVIDERS)[];

  return (
    <SettingsSection id="services" title={t("connectors.services")}>
      <p className="text-sm text-muted-foreground">{t("connectors.about")}</p>
      {failure && (
        <SettingsFailure>
          {t("connectors.unreadable", { reason: failure })}
        </SettingsFailure>
      )}
      {keys.map((key) => (
        <Fragment key={key}>{services[key].said}</Fragment>
      ))}
      {all?.map((connector) => (
        <ConnectorCard
          key={connector.id}
          core={core}
          connector={connector}
          bots={bots}
          changed={refresh}
        />
      ))}
      {keys.filter(offered).map((key) => (
        <article key={key} aria-label={PROVIDERS[key]} className={SETTINGS_BOX}>
          <SettingsRow
            leading={<SettingsTile>{PROVIDERS[key].slice(0, 1)}</SettingsTile>}
            title={<h3>{PROVIDERS[key]}</h3>}
            detail={t(ABOUT[key])}
            wrap
          >
            {services[key].button}
          </SettingsRow>
        </article>
      ))}
      {children}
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
  // A service's connector says what it does in place of its server, and
  // that it is connected once its server has answered.
  const about = ABOUT[connector.provider as keyof typeof ABOUT];
  const [answered, setAnswered] = useState(false);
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
        detail={
          <span className="break-all">
            {about ? t(about) : connector.serverUrl}
          </span>
        }
        wrap
      >
        {about && answered && (
          <span className="text-xs text-ok">{t("connectors.isConnected")}</span>
        )}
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
          {about && (
            <p className="text-sm">
              {t("connectors.removeAlso", { name: connector.name })}
            </p>
          )}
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
          answered={setAnswered}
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
  answered,
}: {
  core: HubCore;
  connector: Connector;
  // Told whether the server answered the last reading with its tools.
  answered: (done: boolean) => void;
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
    answered(false);
    core.connectorTools(id).then(
      (next) => {
        if (!current) return;
        setAnswer(next);
        answered(next.state === "done");
      },
      (error) => current && setFailure(message(error)),
    );
    return () => {
      current = false;
    };
  }, [core, id, answered]);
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
