import { Rows } from "@garam/design/components/rows-loading";
import { written } from "@garam/design/lib/hidden-marks";
import { Button } from "@garam/design/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { useCallback, useState } from "react";

import type { EmailParty, UnownedEmail } from "../core/botEmail";
import type { Core } from "../core/place";
import { useFormat, useT } from "../i18n";
import { codeOf, message } from "../lib/message";
import { usePolled } from "../lib/usePolled";
import { EmailConfirm } from "./EmailConfirm";
import { EmailDelete } from "./EmailDelete";
import { emailWhy } from "./emailWhy";

type LeftCore = Pick<
  Core,
  "unownedEmail" | "emailReaders" | "answerForEmail" | "deleteUnownedEmail"
>;

const EVERY = 30_000;

/**
 * The email of an organization's bots that nobody can read anymore
 * (ADR-0482 decision 24). It tells whose it is and no word of it. An
 * administrator names who its asks go to, or deletes it.
 */
export function EmailLeft({ core, org }: { core: LeftCore; org: string }) {
  const t = useT();
  const read = useCallback(() => core.unownedEmail(org), [core, org]);
  const { data, failure, refresh } = usePolled(read, EVERY);
  return (
    <div className="flex flex-col gap-4 text-sm">
      <h2 className="text-xl leading-7.5 font-title">{t("email.left")}</h2>
      {failure && (
        <p role="alert" className="text-destructive">
          {t("email.readFailed", { reason: failure })}
        </p>
      )}
      {!data && !failure && <Rows label={t("arrivals.loading")} rows={2} />}
      {data && (
        <p className="text-muted-foreground">
          {t(data.length > 0 ? "email.leftNote" : "email.leftNone")}
        </p>
      )}
      {!!data?.length && (
        <ul
          aria-label={t("email.left")}
          className="divide-y rounded-xl border bg-card"
        >
          {data.map((one) => (
            <Left key={one.bot} core={core} org={org} of={one} done={refresh} />
          ))}
        </ul>
      )}
    </div>
  );
}

// A person who may be chosen, told from another of the same name, or of
// none, by when they joined.
interface Choice {
  grn: string;
  name: string;
  joined?: string;
}

function Left({
  core,
  org,
  of,
  done,
}: {
  core: LeftCore;
  org: string;
  of: UnownedEmail;
  done: () => void;
}) {
  const t = useT();
  const format = useFormat();
  const [people, setPeople] = useState<Choice[]>();
  const [chosen, setChosen] = useState<Choice>();
  const [unread, setUnread] = useState<string>();
  const name = written(of.name) || of.bot;
  const choices = (all: readonly EmailParty[]) => {
    // A team reads email beside somebody, and answers for none.
    const own = all.filter((one) => one.grn.includes("/iam/user/"));
    return own.map(({ grn, name, since }): Choice => {
      const shown = written(name);
      const alone =
        shown && own.filter((one) => written(one.name) === shown).length === 1;
      return {
        grn,
        name: shown || t("botEmail.unnamed"),
        joined:
          alone || !since
            ? undefined
            : t("email.joined", { at: format.dateTime(since) }),
      };
    });
  };
  const list = () =>
    core.emailReaders(org).then(
      (all) => {
        setPeople(choices(all));
        setUnread(undefined);
      },
      (error: unknown) =>
        setUnread(t("email.peopleUnread", { reason: message(error, t) })),
    );
  // One that did not go through may have been done, so the list is read
  // again after either.
  const act = async (doing: Promise<void>) => {
    try {
      await doing;
    } finally {
      done();
    }
  };
  return (
    <li className="flex flex-wrap items-center gap-3 px-4 py-3">
      <div className="min-w-32 flex-1">
        <p className="font-semibold wrap-anywhere">{name}</p>
        {of.addresses.map((address) => (
          <p key={address} className="wrap-anywhere">
            {address}
          </p>
        ))}
        {of.threads !== null && (
          <p className="text-xs text-muted-foreground">
            {t("email.leftThreads", { n: String(of.threads) })}
          </p>
        )}
      </div>
      <DropdownMenu onOpenChange={(open) => open && void list()}>
        <DropdownMenuTrigger asChild>
          <Button size="sm" variant="outline" className="touch:h-11">
            {t("email.choosePerson")}
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="max-h-72 min-w-48">
          {people?.map((one) => (
            <DropdownMenuItem
              key={one.grn}
              className="flex-col items-start gap-0"
              onSelect={() => setChosen(one)}
            >
              <span>{one.name}</span>
              {one.joined && (
                <span className="text-xs text-muted-foreground">
                  {one.joined}
                </span>
              )}
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
      {chosen && (
        <EmailConfirm
          title={t("email.chosen", {
            name: chosen.joined
              ? `${chosen.name} (${chosen.joined})`
              : chosen.name,
          })}
          note={t("email.chosenNote", { name: chosen.name, bot: name })}
          act="email.chooseIt"
          run={() => act(core.answerForEmail(org, of.bot, chosen.grn))}
          why={(error) =>
            codeOf(error)?.code === "email.has_responsible"
              ? t("email.chooseSuspended")
              : emailWhy(error, t)
          }
          close={() => setChosen(undefined)}
        />
      )}
      <EmailDelete
        title={t("email.deleteLeft", { name })}
        note={t("email.deleteLeftNote")}
        run={() => act(core.deleteUnownedEmail(org, of.bot))}
      />
      {unread && (
        <p role="alert" className="w-full text-destructive">
          {unread}
        </p>
      )}
    </li>
  );
}
