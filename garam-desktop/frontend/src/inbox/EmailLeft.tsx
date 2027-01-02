import { Rows } from "@garam/design/components/rows-loading";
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
import { useT } from "../i18n";
import { message } from "../lib/message";
import { usePolled } from "../lib/usePolled";
import { EmailDelete } from "./EmailDelete";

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
  const [people, setPeople] = useState<EmailParty[]>();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const name = of.name || of.bot;
  const fail = (error: unknown) =>
    setFailure(t("email.answerFailed", { reason: message(error, t) }));
  // A team reads email beside somebody, and answers for none.
  const list = () =>
    core
      .emailReaders(org)
      .then(
        (all) => setPeople(all.filter((one) => one.grn.includes("/iam/user/"))),
        fail,
      );
  const choose = (person: string) => {
    setBusy(true);
    setFailure(undefined);
    core
      .answerForEmail(org, of.bot, person)
      .then(done, fail)
      .finally(() => setBusy(false));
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
        <p className="text-xs text-muted-foreground">
          {t("email.leftThreads", { n: String(of.threads) })}
        </p>
      </div>
      <DropdownMenu onOpenChange={(open) => open && void list()}>
        <DropdownMenuTrigger asChild>
          <Button
            size="sm"
            variant="outline"
            className="touch:h-11"
            disabled={busy}
          >
            {t("email.choosePerson")}
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="max-h-72 min-w-48">
          {people?.map((one) => (
            <DropdownMenuItem key={one.grn} onSelect={() => choose(one.grn)}>
              {one.name || t("botEmail.unnamed")}
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
      <EmailDelete
        title={t("email.deleteLeft", { name })}
        note={t("email.deleteLeftNote")}
        run={async () => {
          await core.deleteUnownedEmail(org, of.bot);
          done();
        }}
      />
      {failure && (
        <p role="alert" className="w-full text-destructive">
          {failure}
        </p>
      )}
    </li>
  );
}
