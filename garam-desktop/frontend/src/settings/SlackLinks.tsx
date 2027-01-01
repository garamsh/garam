import { useBusyHands } from "@garam/design/hooks/use-handed";
import {
  SETTINGS_BOX,
  SettingsButton,
  SettingsRow,
  SettingsTile,
} from "@garam/design/settings/frame";
import { Button } from "@garam/design/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@garam/design/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { LoaderCircleIcon, MoreHorizontalIcon } from "lucide-react";
import { useCallback, useEffect, useState } from "react";

import type {
  Org,
  Person,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/account";
import type { Core } from "../core/place";
import { useT } from "../i18n";
import { message } from "../lib/message";
import { usePolled } from "../lib/usePolled";
import type { Word } from "../messages.en";

export type SlackCore = Pick<
  Core,
  "slackLink" | "endSlackLink" | "web" | "openLink"
>;

// How often a row reads whether the link still stands, which may end in
// Slack or in the console.
const STANDS_MS = 30_000;

// How long garam holds a try, and the app waits for it.
const TRY_MS = 10 * 60_000;

// The console's page a member links their own Slack account on, below the
// web's address. It names who the app is signed in as, so that a browser
// signed in as another says so, and nothing that links whoever opens it.
export const slackLinkPage = (org: string, account: string) =>
  `/console/slack-link?${new URLSearchParams({ org, account })}`;

// The row looking through the settings, and a garam:// address, lead to.
export const slackRow = (org: string) => `slack-${org}`;

// Why garam says a try failed. Any other reason is said as no more than
// that the account was not linked.
const REASONS = {
  slack_other_workspace: "slackLink.otherWorkspace",
  slack_denied: "slackLink.denied",
  slack_account_taken: "slackLink.accountTaken",
  slack_link_expired: "slackLink.expired",
  slack_no_answer: "slackLink.noAnswer",
} as const satisfies Record<string, Word>;

const wordOf = (reason: string): Word =>
  reason in REASONS
    ? REASONS[reason as keyof typeof REASONS]
    : "slackLink.failed";

// The person's own Slack account in each of their organizations that
// connected a workspace (ADR-0485 decision 3).
export function SlackLinks({
  core,
  person,
}: {
  core: SlackCore;
  person: Person;
}) {
  return person.orgs?.map((org) => (
    <SlackRow key={org.id} core={core} org={org} account={person.id} />
  ));
}

// What the row's dialog shows: the wait for the browser since a press,
// why the try failed, or the ask before the link ends.
type Shown =
  | { kind: "waiting"; before: string | undefined; since: number }
  | { kind: "failed"; word: Word }
  | { kind: "ending" };

function SlackRow({
  core,
  org,
  account,
}: {
  core: SlackCore;
  org: Org;
  account: string;
}) {
  const t = useT();
  const read = useCallback(() => core.slackLink(org.id), [core, org.id]);
  const { data: link, refresh } = usePolled(read, STANDS_MS);
  const [shown, setShown] = useState<Shown>();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const [unopened, setUnopened] = useState(false);
  const waiting = shown?.kind === "waiting";
  // The app waits for the browser, and another version of it would not.
  useBusyHands(waiting);

  const step = (failed: Word, call: () => Promise<void>) => {
    setBusy(true);
    setFailure(undefined);
    call()
      .catch((error) => setFailure(t(failed, { reason: message(error) })))
      .finally(() => setBusy(false));
  };
  const open = async () => {
    setUnopened(false);
    const page = (await core.web()) + slackLinkPage(org.id, account);
    await Promise.resolve(core.openLink(page)).catch(() => setUnopened(true));
  };
  // The last try is read first, so that one that failed before is not
  // taken for the one that begins now.
  const start = () =>
    step("slackLink.startFailed", async () => {
      const now = await core.slackLink(org.id);
      if (now.linked || !now.connected) {
        setShown(undefined);
        refresh();
        return;
      }
      setShown({ kind: "waiting", before: now.try?.id, since: Date.now() });
      await open();
    });
  const close = () => {
    setShown(undefined);
    refresh();
  };
  const end = () =>
    step("slackLink.endFailed", async () => {
      await core.endSlackLink(org.id);
      close();
    });

  // A read that failed says nothing of a workspace, and a row of one the
  // organization may not have is not drawn.
  if (!link?.connected) return null;
  const failed = failure && (
    <p role="alert" className="text-xs text-danger">
      {failure}
    </p>
  );
  return (
    <article aria-label={t("slackLink.of", { org: org.name })}>
      <div className={SETTINGS_BOX}>
        <SettingsRow
          id={slackRow(org.id)}
          leading={<SettingsTile>S</SettingsTile>}
          title={<h3>Slack</h3>}
          detail={t("slackLink.about", { org: org.name })}
          wrap
        >
          {link.linked ? (
            <>
              <span className="text-xs text-ok">
                {link.name
                  ? t("slackLink.linkedAs", { name: link.name })
                  : t("slackLink.linked")}
              </span>
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label={t("slackLink.more", { org: org.name })}
                  >
                    <MoreHorizontalIcon aria-hidden />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  <DropdownMenuItem
                    onSelect={() => setShown({ kind: "ending" })}
                  >
                    {t("slackLink.end")}
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            </>
          ) : (
            <SettingsButton disabled={busy} onClick={start}>
              {t("slackLink.link")}
            </SettingsButton>
          )}
        </SettingsRow>
        {!shown && failed && <div className="px-4.5 py-3">{failed}</div>}
      </div>
      {shown?.kind === "waiting" && (
        <Waiting
          read={read}
          shown={shown}
          unopened={unopened}
          openAgain={() => step("slackLink.startFailed", open)}
          linked={close}
          failed={(word) => setShown({ kind: "failed", word })}
          cancel={close}
        >
          {failed}
        </Waiting>
      )}
      {shown?.kind === "failed" && (
        <SlackDialog title={t("slackLink.link")} close={close}>
          <DialogDescription role="alert">
            {t(shown.word, { org: org.name })}
          </DialogDescription>
          {failed}
          <DialogFooter>
            <Button variant="outline" onClick={close}>
              {t("connectors.close")}
            </Button>
            <Button disabled={busy} onClick={start}>
              {t("connectors.retry")}
            </Button>
          </DialogFooter>
        </SlackDialog>
      )}
      {shown?.kind === "ending" && (
        <SlackDialog title={t("slackLink.endAsk")} close={close}>
          <DialogDescription>{t("slackLink.endBody")}</DialogDescription>
          {failed}
          <DialogFooter>
            <Button variant="outline" disabled={busy} onClick={close}>
              {t("secrets.cancel")}
            </Button>
            <Button variant="destructive" disabled={busy} onClick={end}>
              {t("slackLink.end")}
            </Button>
          </DialogFooter>
        </SlackDialog>
      )}
    </article>
  );
}

function SlackDialog({
  title,
  close,
  children,
}: {
  title: string;
  close: () => void;
  children: React.ReactNode;
}) {
  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent
        showCloseButton={false}
        onInteractOutside={(event) => event.preventDefault()}
      >
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
        </DialogHeader>
        {children}
      </DialogContent>
    </Dialog>
  );
}

// The wait for the person to sign in to Slack in their browser, until the
// account is linked, the try fails or its ten minutes are over.
function Waiting({
  read,
  shown,
  unopened,
  openAgain,
  linked,
  failed,
  cancel,
  children,
}: {
  read: () => ReturnType<SlackCore["slackLink"]>;
  shown: Extract<Shown, { kind: "waiting" }>;
  // The system's browser did not open.
  unopened: boolean;
  openAgain: () => void;
  linked: () => void;
  failed: (word: Word) => void;
  cancel: () => void;
  children?: React.ReactNode;
}) {
  const t = useT();
  const { data: link, failure } = usePolled(read);
  useEffect(() => {
    const last = link?.try;
    if (link?.linked) linked();
    else if (last && last.id !== shown.before && last.state === "failed")
      failed(wordOf(last.reason));
  }, [link]);
  useEffect(() => {
    const over = setTimeout(
      () => failed("slackLink.expired"),
      shown.since + TRY_MS - Date.now(),
    );
    return () => clearTimeout(over);
  }, [shown.since]);

  return (
    <SlackDialog title={t("slackLink.link")} close={cancel}>
      <DialogDescription>{t("slackLink.inBrowser")}</DialogDescription>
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
      {unopened && (
        <p role="alert" className="text-xs text-danger">
          {t("connectors.notOpened")}
        </p>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("slackLink.unreadable", { reason: failure })}
        </p>
      )}
      {children}
      <DialogFooter>
        <Button variant="outline" onClick={cancel}>
          {t("secrets.cancel")}
        </Button>
        <Button onClick={openAgain}>{t("slackLink.openAgain")}</Button>
      </DialogFooter>
    </SlackDialog>
  );
}
