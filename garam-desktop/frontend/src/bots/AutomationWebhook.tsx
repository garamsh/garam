import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import {
  SettingsButton,
  SettingsFailure,
  SettingsGroup,
  SettingsRow,
} from "@garam/design/settings/frame";
import { useState } from "react";

import { useT } from "../i18n";
import { message } from "../lib/message";

// The address a saved automation takes requests at, and what signs them
// (ADR-0428): the secret while this screen was just told it, and the way
// to put a new one in its place. With no address, the way to make one.
export function AutomationWebhook({
  address,
  secret,
  failure,
  make,
  replace,
}: {
  address: string;
  // Empty once it is no longer shown.
  secret: string;
  // What making the address failed with.
  failure?: string;
  make: () => Promise<unknown>;
  replace: (address: string) => Promise<unknown>;
}) {
  const t = useT();
  const [making, setMaking] = useState(false);
  const [asking, setAsking] = useState(false);
  const copy = (value: string) => void navigator.clipboard?.writeText(value);

  if (!address)
    return (
      <div className="flex flex-col items-start gap-2">
        {failure && <SettingsFailure>{failure}</SettingsFailure>}
        <SettingsButton
          type="button"
          disabled={making}
          onClick={() => {
            setMaking(true);
            void make().finally(() => setMaking(false));
          }}
        >
          {t("automations.addressMake")}
        </SettingsButton>
      </div>
    );
  return (
    <>
      <SettingsGroup>
        <SettingsRow
          title={t("automations.address")}
          detail={<span className="break-all">{address}</span>}
          wrap
        >
          <SettingsButton
            type="button"
            aria-label={t("automations.copyAddress")}
            onClick={() => copy(address)}
          >
            {t("automations.copy")}
          </SettingsButton>
        </SettingsRow>
        <SettingsRow
          title={t("automations.secret")}
          detail={
            secret && (
              <>
                <span className="block font-mono break-all">{secret}</span>
                <span className="block">{t("automations.secretOnce")}</span>
              </>
            )
          }
          wrap
        >
          {secret && (
            <SettingsButton
              type="button"
              aria-label={t("automations.copySecret")}
              onClick={() => copy(secret)}
            >
              {t("automations.copy")}
            </SettingsButton>
          )}
          <SettingsButton type="button" onClick={() => setAsking(true)}>
            {t("automations.secretReplace")}
          </SettingsButton>
        </SettingsRow>
      </SettingsGroup>
      {asking && (
        <ReplaceDialog
          replace={() => replace(address)}
          close={() => setAsking(false)}
        />
      )}
    </>
  );
}

function ReplaceDialog({
  replace,
  close,
}: {
  replace: () => Promise<unknown>;
  close: () => void;
}) {
  const t = useT();
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const confirm = () => {
    setWorking(true);
    setFailure(undefined);
    replace().then(close, (error) => {
      setFailure(t("automations.secretFailed", { reason: message(error, t) }));
      setWorking(false);
    });
  };
  return (
    <AlertDialog open onOpenChange={(open) => !open && !working && close()}>
      <AlertDialogContent className="gap-3 p-6 data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
        <AlertDialogTitle className="text-xl font-bold">
          {t("automations.secretReplace")}
        </AlertDialogTitle>
        <AlertDialogDescription>
          {t("automations.secretReplaceAsk")}
        </AlertDialogDescription>
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <AlertDialogCancel disabled={working}>
            {t("automations.cancel")}
          </AlertDialogCancel>
          <Button variant="destructive" onClick={confirm} disabled={working}>
            {t("automations.secretReplace")}
          </Button>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}
