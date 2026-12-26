import { CheckIcon, CopyIcon } from "lucide-react";
import { type ReactNode, useState } from "react";

import { Button } from "../ui/button";
import { useEnv } from "./env";
import {
  SettingsGroup,
  SettingsPage,
  SettingsRow,
  SettingsSection,
  SettingsSwitch,
} from "./frame";
import { NameRow } from "./name-row";

// The organization's own facts. What else an app may do to it, as
// leaving or deleting it, stands under them in sections of its own.
export function GeneralSettings({
  name,
  rename,
  address,
  copy,
  errands,
  children,
}: {
  name: string;
  rename?: (name: string) => Promise<void>;
  // What the organization is told apart by: its address or identifier.
  address: string;
  copy: (text: string) => Promise<unknown>;
  // Whether members may give their own bots the organization's tasks.
  // Absent where the app cannot change it.
  errands?: {
    on: boolean;
    // It rejects with the words the row shows.
    choose: (on: boolean) => Promise<void>;
  };
  children?: ReactNode;
}) {
  const { t } = useEnv();
  const [copied, setCopied] = useState(false);
  const [uncopied, setUncopied] = useState(false);
  const site = `garam.sh/${address}`;
  return (
    <SettingsPage title={t("prefs.general")}>
      <SettingsSection title={t("prefs.organizationSection")}>
        <SettingsGroup>
          <NameRow
            id="organization-name"
            label={t("prefs.organizationName")}
            name={name}
            rename={rename}
          />
          <SettingsRow
            id="address"
            title={t("prefs.address")}
            detail={
              uncopied ? (
                <>
                  {site}{" "}
                  <span role="alert" className="text-danger">
                    {t("prefs.copyFailed")}
                  </span>
                </>
              ) : (
                site
              )
            }
            wrap={uncopied}
          >
            <Button
              variant="ghost"
              size="icon-xs"
              className="text-muted-foreground"
              aria-label={t(copied ? "prefs.copied" : "prefs.copy")}
              onClick={() =>
                void copy(site).then(
                  () => {
                    setCopied(true);
                    setUncopied(false);
                  },
                  () => {
                    setCopied(false);
                    setUncopied(true);
                  },
                )
              }
            >
              {copied ? (
                <CheckIcon className="size-4" />
              ) : (
                <CopyIcon className="size-4" />
              )}
            </Button>
          </SettingsRow>
        </SettingsGroup>
      </SettingsSection>
      {errands && <Errands {...errands} />}
      {children}
    </SettingsPage>
  );
}

// Saved as it is pressed, and put back where the save fails.
function Errands({
  on,
  choose,
}: {
  on: boolean;
  choose: (on: boolean) => Promise<void>;
}) {
  const { t } = useEnv();
  // What was pressed, while its save is on its way.
  const [sent, setSent] = useState<boolean>();
  const [failure, setFailure] = useState<string>();
  return (
    <SettingsSection title={t("prefs.bots")}>
      <SettingsGroup>
        <SettingsRow
          id="errands"
          title={t("prefs.errands")}
          detail={
            failure ? (
              <span role="alert" className="text-danger">
                {failure}
              </span>
            ) : (
              t("prefs.errandsHint")
            )
          }
          wrap
        >
          <SettingsSwitch
            label={t("prefs.errands")}
            checked={sent ?? on}
            disabled={sent !== undefined}
            onChange={(next) => {
              setSent(next);
              setFailure(undefined);
              choose(next)
                .catch((error: unknown) =>
                  setFailure(
                    error instanceof Error ? error.message : String(error),
                  ),
                )
                .finally(() => setSent(undefined));
            }}
          />
        </SettingsRow>
      </SettingsGroup>
    </SettingsSection>
  );
}
