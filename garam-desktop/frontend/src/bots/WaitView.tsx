import { Button } from "@garam/design/ui/button";

import { HubAvatar } from "../components/HubAvatar";
import type { AutomationRow, BotWait } from "../core/hub";
import { useFormat, useT } from "../i18n";
import { OnceBadge, StateMark } from "./AutomationList";
import { Line, Page, Said } from "./AutomationPage";
import { jobWords, near, whenWords } from "./automationRows";

// What a wait is for, said as the thing that wakes its bot.
function whenSaid(t: ReturnType<typeof useT>, wait: BotWait) {
  const ci = /^the CI run of (.+)#(\d+)$/.exec(wait.for ?? "");
  if (ci) return t("automations.whenCi", { repository: ci[1], number: ci[2] });
  const pull = /^pull request (.+)#(\d+)$/.exec(wait.for ?? "");
  if (pull)
    return t("automations.whenPull", {
      repository: pull[1],
      number: pull[2],
    });
  return wait.for;
}

// A wait a bot made. It is the bot's, so it is only looked at, followed
// to its chat and cancelled.
export function WaitView({
  row,
  name,
  back,
  openChat,
  cancel,
}: {
  row: AutomationRow;
  name: string;
  back: () => void;
  openChat?: () => void;
  cancel: () => void;
}) {
  const t = useT();
  const format = useFormat();
  const wait = row.wait!;
  const when = whenWords(t, format, row);
  const at = (time: string) =>
    format.dateTime(time, {
      month: "long",
      day: "numeric",
      hour: "2-digit",
      minute: "2-digit",
      hour12: false,
    });
  return (
    <Page
      title={t("automations.titleOf", { name, what: when })}
      back={back}
      mark={
        <>
          <StateMark state={row.state} />
          <OnceBadge />
        </>
      }
      actions={
        <>
          {openChat && (
            <Button
              type="button"
              variant="outline"
              size="lg"
              className="px-4"
              onClick={openChat}
            >
              {t("automations.openChat")}
            </Button>
          )}
          <Button
            type="button"
            variant="outline"
            size="lg"
            className="px-4"
            onClick={cancel}
          >
            {t("automations.cancelWait")}
          </Button>
        </>
      }
    >
      <Line label={t("automations.bot")}>
        <span className="flex h-9 items-center gap-2 rounded-lg bg-muted px-3">
          <HubAvatar id={row.bot} size={24} />
          {name}
        </span>
      </Line>
      <Line label={t("automations.when")}>
        <Said>{wait.for ? whenSaid(t, wait) : at(wait.at)}</Said>
      </Line>
      <Line label={t("automations.job")}>
        <p className="min-h-9 content-center whitespace-pre-wrap">
          {jobWords(t, row).text}
        </p>
      </Line>
      <Line label={t("automations.allow")}>
        <Said>{t("automations.asBot")}</Said>
      </Line>
      {/* A wait of before says nothing of when it was made. */}
      {wait.made && !String(wait.made).startsWith("0001") && (
        <Line label={t("automations.madeBy")}>
          <Said>
            {t("automations.madeAt", {
              name,
              time: near(t, format, String(wait.made)),
            })}
          </Said>
        </Line>
      )}
      {wait.for && (
        <Line label={t("automations.deadline")}>
          <Said>{at(wait.at)}</Said>
        </Line>
      )}
    </Page>
  );
}
