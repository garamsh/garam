import { MonitorIcon } from "lucide-react";
import { type ReactNode, useState } from "react";

import { Rows } from "../components/rows-loading";
import { cn } from "../lib/class-names";
import { orgColor, orgInitial } from "../lib/org-color";
import { Button } from "../ui/button";
import { useEnv } from "./env";
import {
  SettingsButton,
  SettingsFailure,
  SettingsGroup,
  SettingsPage,
  SettingsRow,
  SHOWN,
} from "./frame";
import { NameForm, useNameDraft } from "./name-row";
import { ProfilePhoto, type ProfilePhotoPort } from "./photo";
import { PROFILE_BUTTON, ProfileBlock, ProfileLine } from "./profile-parts";

export type ProfileOrganization = {
  // What the organization's tint is picked from.
  id: string;
  name: string;
  // The person's role there, in words.
  role?: string;
  // Takes the person out, where they may leave. Where it rejects, its
  // message is shown.
  leave?: () => Promise<void>;
};

export type ProfileAccount =
  | {
      signedIn: false;
      signIn: () => void;
      // Why there is no sign-in any more, where the person ended it.
      notice?: string;
    }
  | {
      signedIn: true;
      name?: string;
      rename?: (name: string) => Promise<void>;
      // The person's picture, where the app keeps one.
      photo?: ProfilePhotoPort;
      // The organizations the person is in.
      organizations?: readonly ProfileOrganization[];
      signOut: () => void;
      // Ends this device's session and empties its keychain.
      disconnect?: () => void;
      // Opens where the account is deleted, which this screen does not
      // do itself. Where it rejects, its message is shown.
      deleteAccount?: () => Promise<void>;
    };

// Who is signed in, and the way out of it or in.
export function ProfileSettings({
  account,
  ways,
  devices,
  closing,
}: {
  // Absent until the app knows.
  account?: ProfileAccount;
  // How the person signs in, where the app shows it.
  ways?: ReactNode;
  // The devices signed in, where the app lists them. Without it the
  // screen offers to sign this one out.
  devices?: ReactNode;
  // Deleting the account, where the app does that on this screen.
  closing?: ReactNode;
}) {
  const { t } = useEnv();
  const title = t("prefs.profile");
  if (!account) {
    return (
      <SettingsPage title={title}>
        <Rows label={t("prefs.reading")} rows={2} avatar={false} />
      </SettingsPage>
    );
  }
  if (!account.signedIn) {
    return (
      <SettingsPage title={title}>
        <SettingsGroup>
          <SettingsRow
            id="sign-in"
            title={t("prefs.signIn")}
            detail={
              account.notice && <span role="status">{account.notice}</span>
            }
            wrap
          >
            <Button onClick={account.signIn}>{t("prefs.signIn")}</Button>
          </SettingsRow>
        </SettingsGroup>
      </SettingsPage>
    );
  }
  const { organizations, deleteAccount } = account;
  return (
    <SettingsPage title={title} wide>
      {/* The blocks are ruled apart, not spaced apart. */}
      <div>
        <Identity account={account} />
        {ways}
        {devices ?? <ThisDevice account={account} />}
        {organizations?.length ? (
          <ProfileBlock id="organizations" title={t("prefs.organizations")}>
            {organizations.map((org) => (
              <OrganizationLine key={org.id} org={org} />
            ))}
          </ProfileBlock>
        ) : null}
        {closing}
        {deleteAccount && <DeleteLink open={deleteAccount} />}
      </div>
    </SettingsPage>
  );
}

function OrganizationLine({ org }: { org: ProfileOrganization }) {
  const { t } = useEnv();
  // Leaving waits for the person to say yes. Cancelling stands where
  // the asking button was, so a second press cannot say it.
  const [asking, setAsking] = useState(false);
  const [leaving, setLeaving] = useState(false);
  const [failure, setFailure] = useState<string>();
  const { leave } = org;

  function go() {
    if (!leave) return;
    setAsking(false);
    setLeaving(true);
    setFailure(undefined);
    leave()
      .catch((error: unknown) =>
        setFailure(error instanceof Error ? error.message : String(error)),
      )
      .finally(() => setLeaving(false));
  }

  return (
    <ProfileLine
      mark={
        <span
          aria-hidden
          className={cn(
            "grid size-6 place-items-center rounded-md text-caption font-semibold",
            orgColor(org.id),
          )}
        >
          {orgInitial(org.name)}
        </span>
      }
      name={org.name}
      detail={
        failure ? (
          <SettingsFailure>{failure}</SettingsFailure>
        ) : asking ? (
          t("prefs.leaveAsk")
        ) : (
          org.role
        )
      }
    >
      {leave &&
        (asking ? (
          <>
            <Button
              variant="destructive"
              aria-label={t("prefs.leaveNamed", { name: org.name })}
              onClick={go}
            >
              {t("prefs.leave")}
            </Button>
            <Button variant="ghost" onClick={() => setAsking(false)}>
              {t("prefs.cancel")}
            </Button>
          </>
        ) : (
          <SettingsButton
            className={PROFILE_BUTTON}
            aria-label={t("prefs.leaveNamed", { name: org.name })}
            disabled={leaving}
            onClick={() => setAsking(true)}
          >
            {t("prefs.leave")}
          </SettingsButton>
        ))}
    </ProfileLine>
  );
}

type SignedIn = Extract<ProfileAccount, { signedIn: true }>;

// The person's mark, name and organizations.
function Identity({ account }: { account: SignedIn }) {
  const { t } = useEnv();
  const { name, rename, organizations, photo } = account;
  const [notice, setNotice] = useState<HTMLElement | null>(null);
  const { draft, setDraft, saving, failure, save, close } = useNameDraft(
    name,
    rename,
  );
  return (
    <>
      <div ref={setNotice} />
      <div
        data-setting="name"
        tabIndex={-1}
        className={cn(
          "flex flex-wrap items-center gap-x-5.5 gap-y-3 pb-7 max-md:gap-x-3.5",
          SHOWN,
        )}
      >
        <ProfilePhoto name={name ?? ""} photo={photo} notice={notice} />
        <div className="min-w-0 flex-1 basis-48 max-md:basis-24">
          {draft !== undefined ? (
            <NameForm
              label={t("prefs.name")}
              draft={draft}
              setDraft={setDraft}
              saving={saving}
              save={save}
              close={close}
            />
          ) : (
            <h2 className="text-xl font-[650] break-words">
              {name ?? t("prefs.nameUnreadable")}
            </h2>
          )}
          {organizations?.length ? (
            <p className="text-sm text-muted-foreground">
              {organizations.map((org) => org.name).join(", ")}
            </p>
          ) : null}
          {failure && <SettingsFailure>{failure}</SettingsFailure>}
        </div>
        {draft === undefined && rename && name !== undefined && (
          <SettingsButton
            className={PROFILE_BUTTON}
            onClick={() => setDraft(name)}
          >
            {t("prefs.rename")}
          </SettingsButton>
        )}
      </div>
    </>
  );
}

// This device alone, where the app lists no others.
function ThisDevice({ account }: { account: SignedIn }) {
  const { t } = useEnv();
  // Disconnecting waits for the person to say yes, with cancelling
  // where the asking button was.
  const [asking, setAsking] = useState(false);
  const { signOut, disconnect } = account;
  return (
    <ProfileBlock title={t("prefs.devices")}>
      <ProfileLine
        id="sign-out"
        mark={<MonitorIcon />}
        name={t("prefs.device")}
      >
        <SettingsButton className={PROFILE_BUTTON} onClick={signOut}>
          {t("prefs.signOut")}
        </SettingsButton>
      </ProfileLine>
      {disconnect && (
        <ProfileLine
          id="disconnect"
          name={t("prefs.disconnect")}
          detail={asking ? t("prefs.disconnectAsk") : undefined}
        >
          {asking ? (
            <>
              <Button
                variant="destructive"
                onClick={() => {
                  setAsking(false);
                  disconnect();
                }}
                aria-label={t("prefs.disconnect")}
              >
                {t("prefs.disconnectShort")}
              </Button>
              <Button variant="ghost" onClick={() => setAsking(false)}>
                {t("prefs.cancel")}
              </Button>
            </>
          ) : (
            <SettingsButton
              className={PROFILE_BUTTON}
              aria-label={t("prefs.disconnect")}
              onClick={() => setAsking(true)}
            >
              {t("prefs.disconnectShort")}
            </SettingsButton>
          )}
        </ProfileLine>
      )}
    </ProfileBlock>
  );
}

// The way to where the account is deleted, which stands last.
function DeleteLink({ open }: { open: () => Promise<void> }) {
  const { t } = useEnv();
  const [failure, setFailure] = useState<string>();
  return (
    <div
      data-setting="delete-account"
      tabIndex={-1}
      className={cn("flex flex-col items-end gap-2 border-t py-5", SHOWN)}
    >
      <button
        type="button"
        className="text-sm text-danger underline underline-offset-4"
        onClick={() => {
          setFailure(undefined);
          open().catch((error: unknown) =>
            setFailure(error instanceof Error ? error.message : String(error)),
          );
        }}
      >
        {t("prefs.deleteAccount")}
      </button>
      {failure && <SettingsFailure>{failure}</SettingsFailure>}
    </div>
  );
}
