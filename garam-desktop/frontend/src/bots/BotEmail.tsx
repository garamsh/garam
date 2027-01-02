import { Button } from "@garam/design/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { Input } from "@garam/design/ui/input";
import { PlusIcon, XIcon } from "lucide-react";
import { useCallback, useEffect, useState } from "react";

import type {
  BotEmail as Email,
  BotEmailChange,
  EmailParty,
} from "../core/botEmail";
import type { Core } from "../core/place";
import { RegistrationState } from "../core/registeredBots";
import { useT } from "../i18n";
import { codeOf, message } from "../lib/message";

type EmailCore = Pick<
  Core,
  | "registrations"
  | "botEmail"
  | "setBotEmail"
  | "emailReaders"
  | "askForEmailDomain"
>;

// A bot's email where it was read, or why it was not.
type Read = {
  // The bot, as the organization names it.
  org: string;
  slug: string;
  email?: Email;
  failure?: string;
};

// The email of a bot, which one registered with an organization alone
// has, and absent where the organization's server has none.
export function useBotEmail(core: EmailCore, bot: string) {
  const t = useT();
  const [read, setRead] = useState<Read>();
  useEffect(() => {
    let current = true;
    const answer = (one?: Read) => current && setRead(one);
    setRead(undefined);
    core.registrations().then(
      async (all) => {
        const mine = all.find(
          (r) => r.bot === bot && r.state === RegistrationState.StateActive,
        );
        if (!mine) return;
        const at = { org: mine.organization, slug: mine.slug };
        await core.botEmail(at.org, at.slug).then(
          (email) => answer(email.known ? { ...at, email } : undefined),
          (error: unknown) =>
            answer({
              ...at,
              failure: t("botEmail.readFailed", { reason: message(error, t) }),
            }),
        );
      },
      // The registrations are this PC's own, and the lists that show
      // them say why they could not be read.
      () => {},
    );
    return () => {
      current = false;
    };
  }, [core, bot, t]);
  return read;
}

// What an address is before the @ (ADR-0482 decision 6).
const NAME = /^(?=.{1,40}$)[a-z0-9-]+(\.[a-z0-9-]+)*$/;

// The email of a bot an organization holds: its address, whether a send
// waits for a press, and who reads it beside the one who answers.
export function BotEmail({
  core,
  org,
  slug,
  email: first,
  failure: unread,
}: Read & { core: EmailCore }) {
  const t = useT();
  const [email, setEmail] = useState(first);
  const [failure, setFailure] = useState(unread);
  const [busy, setBusy] = useState(false);
  // The switch was turned on, and an address is being chosen.
  const [choosing, setChoosing] = useState(false);

  const save = async (change: Partial<BotEmailChange>) => {
    if (!email) return;
    setBusy(true);
    setFailure(undefined);
    try {
      const kept = await core.setBotEmail(org, slug, {
        on: email.on,
        value: email.value,
        version: email.version,
        name: "",
        domain: "",
        readers: email.readers.map((one) => one.grn),
        ...change,
      });
      setEmail(kept);
      setChoosing(false);
    } catch (error) {
      setFailure(
        codeOf(error)?.code.startsWith("email.")
          ? message(error, t)
          : t("botEmail.changeFailed", { reason: message(error, t) }),
      );
      if (codeOf(error)?.code === "email.settings_changed")
        await core.botEmail(org, slug).then(setEmail, () => {});
    } finally {
      setBusy(false);
    }
  };

  const problem = failure && (
    <p role="alert" className="text-xs text-danger">
      {failure}
    </p>
  );
  if (!email) return problem;

  const { mayConfigure, domains } = email;
  const working = email.addresses.filter((address) =>
    domains.some((domain) => address.endsWith(`@${domain.name}`)),
  );
  const stopped =
    email.on &&
    (email.sendingStopped || (mayConfigure && working.length === 0));
  const noDomain = !email.on && !email.available;
  // An address is chosen where the bot has none that works.
  const chooses = mayConfigure && working.length === 0 && domains.length > 0;
  return (
    <div className="flex flex-col items-start gap-3">
      {problem}
      {mayConfigure && !noDomain && (
        <label className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            role="switch"
            checked={email.on || choosing}
            disabled={busy}
            onChange={(event) => {
              if (!event.target.checked && !email.on) setChoosing(false);
              else if (event.target.checked && chooses) setChoosing(true);
              else void save({ on: event.target.checked });
            }}
            className="accent-primary"
          />
          {t("botEmail.on")}
        </label>
      )}
      {!mayConfigure && !email.on && !noDomain && (
        <p className="text-sm text-muted-foreground">{t("botEmail.off")}</p>
      )}
      {noDomain && (
        <p className="text-sm text-muted-foreground">
          {t("botEmail.noDomain")}
        </p>
      )}
      {stopped && (
        <p role="status" className="text-sm text-danger">
          {t("botEmail.stopped")}
        </p>
      )}
      {email.on && email.addresses.length > 0 && (
        <ul aria-label={t("botEmail.address")} className="text-sm">
          {email.addresses.map((address) => (
            <li key={address} className="font-mono wrap-anywhere">
              {address}
            </li>
          ))}
        </ul>
      )}
      {(choosing || (email.on && chooses)) && (
        <AddressChoice
          domains={domains}
          // A slug garam drew names nothing to a person.
          first={slug.startsWith("reg-") ? "" : slug}
          busy={busy}
          choose={(name, domain) => void save({ on: true, name, domain })}
        />
      )}
      {(email.on || choosing) && email.value && (
        <Sending
          value={email.value}
          change={
            mayConfigure
              ? (value) => {
                  // One not turned on yet has nothing to save.
                  if (email.on) void save({ value });
                  else setEmail({ ...email, value });
                }
              : undefined
          }
          busy={busy}
        />
      )}
      {email.on && (
        <Readers
          core={core}
          org={org}
          email={email}
          busy={busy}
          change={(readers) => void save({ readers })}
        />
      )}
      {(!mayConfigure || noDomain) && (
        <AskAdministrator core={core} org={org} />
      )}
    </div>
  );
}

// The name and the connected domain of an address to be made.
function AddressChoice({
  domains,
  first,
  busy,
  choose,
}: {
  domains: Email["domains"];
  // The name offered first.
  first: string;
  busy: boolean;
  choose: (name: string, domain: string) => void;
}) {
  const t = useT();
  const [name, setName] = useState(NAME.test(first) ? first : "");
  const [domain, setDomain] = useState(domains[0]?.id ?? "");
  const typed = name.trim().toLowerCase();
  const wrong = typed !== "" && !NAME.test(typed);
  return (
    <form
      className="flex w-full flex-col gap-2"
      onSubmit={(event) => {
        event.preventDefault();
        choose(typed, domain);
      }}
    >
      <div className="flex flex-wrap items-center gap-2">
        <Input
          aria-label={t("botEmail.name")}
          value={name}
          onChange={(event) => setName(event.target.value)}
          className="w-40 font-mono"
        />
        <span aria-hidden>@</span>
        <select
          aria-label={t("botEmail.domain")}
          value={domain}
          onChange={(event) => setDomain(event.target.value)}
          className="h-9 min-w-0 rounded-md border bg-background px-2 text-sm"
        >
          {domains.map((one) => (
            <option key={one.id} value={one.id}>
              {one.name}
            </option>
          ))}
        </select>
        <Button
          type="submit"
          size="sm"
          disabled={busy || typed === "" || wrong}
        >
          {t("botEmail.turnOn")}
        </Button>
      </div>
      {wrong && (
        <p role="alert" className="text-xs text-danger">
          {t("botEmail.badName")}
        </p>
      )}
    </form>
  );
}

// Whether a send goes at once or waits for a press.
function Sending({
  value,
  change,
  busy,
}: {
  value: string;
  // Absent where the person may not change it.
  change?: (value: string) => void;
  busy: boolean;
}) {
  const t = useT();
  const word = (one: string) =>
    t(one === "allow" ? "botEmail.allow" : "botEmail.ask");
  return (
    <div className="flex flex-col gap-1 text-sm">
      {change ? (
        <label className="flex items-center gap-2">
          {t("botEmail.sending")}
          <select
            value={value}
            disabled={busy}
            onChange={(event) => change(event.target.value)}
            className="h-9 rounded-md border bg-background px-2 text-sm"
          >
            {["allow", "ask"].map((one) => (
              <option key={one} value={one}>
                {word(one)}
              </option>
            ))}
          </select>
        </label>
      ) : (
        <p>
          {t("botEmail.sending")}: {word(value)}
        </p>
      )}
      <p className="text-xs text-muted-foreground">{t("botEmail.rule")}</p>
    </div>
  );
}

// Who reads the email beside the one who answers what waits.
function Readers({
  core,
  org,
  email,
  busy,
  change,
}: {
  core: EmailCore;
  org: string;
  email: Email;
  busy: boolean;
  change: (readers: string[]) => void;
}) {
  const t = useT();
  const { responsible, readers, mayConfigure } = email;
  const [all, setAll] = useState<EmailParty[]>();
  const [failure, setFailure] = useState<string>();
  const list = useCallback(
    () =>
      core.emailReaders(org).then(
        (found) => {
          setAll(found);
          setFailure(undefined);
        },
        (error: unknown) => setFailure(message(error, t)),
      ),
    [core, org, t],
  );
  const held = [responsible, ...readers].map((one) => one?.grn);
  const others = all?.filter((one) => one.name && !held.includes(one.grn));
  return (
    <section className="flex w-full flex-col items-start gap-2 text-sm">
      <h4 className="font-semibold">{t("botEmail.readers")}</h4>
      {readers.length === 0 && (responsible?.you || responsible?.name) && (
        <p className="text-muted-foreground">
          {responsible.you
            ? t("botEmail.onlyYou")
            : t("botEmail.onlyNamed", { name: responsible.name })}
        </p>
      )}
      {readers.length > 0 && (
        <ul
          aria-label={t("botEmail.readers")}
          className="w-full divide-y rounded-xl border bg-card"
        >
          {readers.map((one) => (
            <li key={one.grn} className="flex items-center gap-3 px-4 py-2">
              <span className="min-w-0 flex-1 truncate">
                {one.name || t("botEmail.unnamed")}
              </span>
              {mayConfigure && (
                <Button
                  size="icon-sm"
                  variant="ghost"
                  disabled={busy}
                  aria-label={t("botEmail.remove", {
                    name: one.name || t("botEmail.unnamed"),
                  })}
                  onClick={() =>
                    change(
                      readers.flatMap((r) => (r.grn === one.grn ? [] : r.grn)),
                    )
                  }
                >
                  <XIcon aria-hidden />
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {mayConfigure && (
        <DropdownMenu onOpenChange={(open) => open && void list()}>
          <DropdownMenuTrigger asChild>
            <Button size="sm" variant="outline" disabled={busy}>
              <PlusIcon aria-hidden />
              {t("botEmail.add")}
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" className="max-h-72 min-w-48">
            {others?.map((one) => (
              <DropdownMenuItem
                key={one.grn}
                onSelect={() => change([...readers.map((r) => r.grn), one.grn])}
              >
                {one.name}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      )}
    </section>
  );
}

// Asks the administrators, until asked or the server does not know the
// request.
function AskAdministrator({ core, org }: { core: EmailCore; org: string }) {
  const t = useT();
  const [state, setState] = useState<"asked" | "unknown" | "asking">();
  const [failure, setFailure] = useState<string>();
  if (state === "unknown") return null;
  if (state === "asked")
    return (
      <p role="status" className="text-sm text-muted-foreground">
        {t("botEmail.asked")}
      </p>
    );
  return (
    <>
      <Button
        size="sm"
        variant="outline"
        disabled={state === "asking"}
        onClick={() => {
          setState("asking");
          setFailure(undefined);
          core.askForEmailDomain(org).then(
            (known) => setState(known ? "asked" : "unknown"),
            (error: unknown) => {
              setState(undefined);
              setFailure(message(error, t));
            },
          );
        }}
      >
        {t("botEmail.askAdministrator")}
      </Button>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </>
  );
}
