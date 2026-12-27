import { Button } from "@garam/design/ui/button";
import { useState, useCallback } from "react";

import { useDaemonRead } from "../lib/useDaemonRead";
import { Origin } from "../../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { accountName, useAccounts } from "../auth/accounts";
import { useT } from "../i18n";
import type { Bot, BotSettings, Core } from "../core/place";

// The owner of the place's own Bot, the one the app may write.
const OWN = "cluster";

// The account a bot runs on, where its engine has several, and the way
// back to the one in use for a bot kept to accounts of its own.
export function AccountSetting({ core, bot }: { core: Core; bot: Bot }) {
  const t = useT();
  const { name } = bot;
  const { engines, refresh } = useAccounts();
  const [declared, setDeclared] = useState<BotSettings>();
  const [saving, setSaving] = useState(false);
  const [failed, setFailed] = useState(false);

  // The model's row says why a bot could not be read.
  const read = useCallback(
    () => core.readBot(name).then(setDeclared, () => false),
    [core, name],
  );
  useDaemonRead(read);

  const harness = declared?.settings.definition.harness ?? "";
  const answer = engines[harness]?.answer;
  const accounts = answer?.accounts ?? [];
  const account = accounts.find((each) => each.bots?.includes(name));
  const inUse = accounts.find((each) => each.inUse);
  const own = declared?.accounts ?? [];
  const held = accounts.filter((each) => own.includes(each.id));
  // Every account the bot was kept to is removed, so it runs on none. One
  // that runs on an account has it by an earlier name in its list.
  const gone =
    answer?.state === "read" && own.length > 0 && held.length === 0 && !account;
  if (!declared) return null;
  if (!gone && (!account || !inUse || accounts.length < 2)) return null;

  const kept =
    gone ||
    (own.length > 0 && !account?.inUse && !held.some((each) => each.inUse));
  const follow = core.accountSwitching?.follow;
  const writable =
    declared.owner === OWN && declared.origin !== Origin.OriginFile;
  const save = async () => {
    if (!follow) return;
    setSaving(true);
    setFailed(false);
    try {
      await follow(name);
      setDeclared({ ...declared, accounts: [] });
      refresh();
    } catch (error) {
      console.error(error);
      setFailed(true);
    } finally {
      setSaving(false);
    }
  };
  return (
    <div className="flex flex-col gap-2 rounded-xl border bg-card px-4 py-3 text-sm">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <dl className="flex min-w-0 flex-col">
          <dt className="font-semibold">{t("aiAccounts.ofBot")}</dt>
          {account && <dd className="truncate">{accountName(account, t)}</dd>}
          {kept && (
            <dd className="text-xs text-muted-foreground">
              {t(
                gone
                  ? "aiAccounts.keptGone"
                  : held.length > 1
                    ? "aiAccounts.keptSeveral"
                    : "aiAccounts.kept",
              )}
            </dd>
          )}
        </dl>
        {kept && writable && follow && (
          <Button
            variant="outline"
            size="sm"
            disabled={saving}
            onClick={() => void save()}
          >
            {t(saving ? "aiAccounts.following" : "aiAccounts.follow")}
          </Button>
        )}
      </div>
      {failed && (
        <p role="alert" className="text-xs text-danger">
          {t("aiAccounts.changeFailed")}
        </p>
      )}
    </div>
  );
}
