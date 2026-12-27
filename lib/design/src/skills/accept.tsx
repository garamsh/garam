import { useCallback, useState } from "react";

import { Rows } from "../components/rows-loading";
import { InboxLetter } from "../inbox/reading";
import { cn } from "../lib/class-names";
import { INK } from "../seats/dialog";
import { SettingsButton } from "../settings/frame";
import { Button } from "../ui/button";
import { Bare } from "./bare";
import { useEnv, useRead } from "./env";
import type { SeatSkillsPort, WaitingSkill } from "./port";

// The skills that wait for the owner of a seat's bot, each with what the
// bot would be given and its own acceptance. There is no answer that
// declines, and none that takes them all.
export function SeatSkills({
  port,
  org,
  seat,
  bot,
  done,
}: {
  // The same object across draws.
  port: SeatSkillsPort;
  org: string;
  seat: string;
  // The bot's name.
  bot: string;
  // What waits changed: the app counts again.
  done: () => void;
}) {
  const { t, why, stale, when } = useEnv();
  const load = useCallback(() => port.waiting(org, seat), [port, org, seat]);
  const read = useRead(load);
  // A name that cannot be read is left out, so no failure is said.
  const loadMembers = useCallback(() => port.members(org), [port, org]);
  const members = useRead(loadMembers);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const accept = ({ skill, version }: WaitingSkill) => {
    setBusy(true);
    setFailure(undefined);
    port
      .accept(org, seat, { skill, version })
      .then(
        () => undefined,
        (error: unknown) =>
          setFailure(
            stale(error)
              ? t("skills.apply.moved")
              : t("skills.failed", { reason: why(error) }),
          ),
      )
      .then(() => {
        setBusy(false);
        read.reload();
        done();
      });
  };
  const waiting = read.data;
  return (
    <InboxLetter
      subject={bot}
      // No number is said that was not read.
      when={waiting && t("skills.inbox", { count: String(waiting.length) })}
    >
      {/* An accepted skill leaves with its button: the focus stays. */}
      <div
        data-waiting
        tabIndex={-1}
        className="flex flex-col gap-4 rounded-xl outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        {failure && (
          <p role="alert" className="text-sm text-danger">
            {failure}
          </p>
        )}
        {read.failure !== undefined && (
          <div className="flex flex-wrap items-center gap-2">
            <p role="alert" className="text-sm text-danger">
              {t("skills.failed", { reason: why(read.failure) })}
            </p>
            <SettingsButton onClick={read.reload}>
              {t("skills.retry")}
            </SettingsButton>
          </div>
        )}
        {!waiting && read.failure === undefined && (
          <Rows label={t("skills.reading")} rows={3} />
        )}
        {!!waiting?.length && (
          <p className="text-sm text-muted-foreground">
            {t("skills.accept.about")}
          </p>
        )}
        {waiting?.map((one) => {
          const by = members.data?.find((m) => m.id === one.appliedBy)?.name;
          return (
            <section
              key={one.skill}
              aria-label={one.name}
              className="flex flex-col gap-3 border-t pt-4"
            >
              <div>
                <h2 className="text-sm font-semibold">{one.name}</h2>
                <p className="text-xs text-muted-foreground">
                  {t(by ? "skills.appliedBy" : "skills.applied", {
                    name: by ?? "",
                    when: when(one.appliedAt),
                  })}
                </p>
              </div>
              {one.accepted && one.accepted.name !== one.name && (
                <Bare
                  label={t("skills.apply.name")}
                  before={one.accepted.name}
                  after={one.name}
                />
              )}
              <Bare
                label={t("skills.apply.body")}
                before={one.accepted?.body}
                after={one.body}
              />
              <Button
                className={cn("h-9 self-start", INK)}
                disabled={busy}
                onClick={(event) => {
                  event.currentTarget
                    .closest<HTMLElement>("[data-waiting]")
                    ?.focus();
                  accept(one);
                }}
              >
                {t("skills.accept")}
              </Button>
            </section>
          );
        })}
      </div>
    </InboxLetter>
  );
}
