import { useBusyHands } from "@garam/design/hooks/use-handed";
import { Button } from "@garam/design/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@garam/design/ui/dialog";
import { Input } from "@garam/design/ui/input";
import {
  SettingsButton,
  SettingsFailure,
  SettingsList,
  SettingsRow,
  SettingsSection,
  SettingsEmpty,
} from "@garam/design/settings/frame";
import { useUnsaved } from "@garam/design/settings/unsaved";
import { useState } from "react";

import type { Group, HubCore, Participant } from "../core/hub";
import { useT } from "../i18n";
import { message } from "../lib/message";
import { nameOf } from "../lib/names";
import { usePolled } from "../lib/usePolled";

export const SELECT =
  "h-9 rounded-md border bg-background px-2 text-sm font-normal";

// The groups: each one's name, lead and members, and the form that
// creates one. Groups are changed and removed nowhere.
export function Groups({ core }: { core: HubCore }) {
  const t = useT();
  const participants = usePolled(core.participants).data;
  const names = nameOf(participants);
  const { data: groups, failure, refresh } = usePolled(core.groups);
  const [creating, setCreating] = useState(false);

  return (
    <SettingsSection
      id="groups"
      title={t("groups.title")}
      action={
        !creating && (
          <SettingsButton onClick={() => setCreating(true)}>
            {t("groups.new")}
          </SettingsButton>
        )
      }
    >
      <p className="text-sm text-muted-foreground">{t("groups.lead")}</p>
      {failure && (
        <SettingsFailure>
          {t("groups.unreadable", { reason: failure })}
        </SettingsFailure>
      )}
      {creating && participants && (
        <div className="rounded-xl border bg-card p-4">
          <GroupForm
            core={core}
            participants={participants}
            created={() => {
              setCreating(false);
              refresh();
            }}
            cancel={() => setCreating(false)}
          />
        </div>
      )}
      {groups?.length === 0 && (
        <SettingsEmpty>{t("groups.none")}</SettingsEmpty>
      )}
      {groups && groups.length > 0 && (
        <SettingsList label={t("groups.groups")}>
          {groups.map((group) => (
            <li key={group.id}>
              <SettingsRow
                title={group.name}
                detail={
                  <>
                    <p>{t("groups.leadOf", { name: names(group.lead) })}</p>
                    <p>
                      {t("groups.membersOf", {
                        names: (group.members ?? []).map(names).join(", "),
                      })}
                    </p>
                  </>
                }
                wrap
              />
            </li>
          ))}
        </SettingsList>
      )}
    </SettingsSection>
  );
}

// The form of a new group: a name, a lead and the other members. The
// core counts the lead among the members.
export function GroupForm({
  core,
  participants,
  created,
  cancel,
}: {
  core: HubCore;
  participants: Participant[];
  created: (group: Group) => void;
  cancel: () => void;
}) {
  const t = useT();
  const [name, setName] = useState("");
  const [lead, setLead] = useState("");
  const [members, setMembers] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const complete = name.trim() !== "" && lead !== "";
  const unsaved = name !== "" || lead !== "" || members.length > 0;
  useUnsaved(unsaved);
  useBusyHands(unsaved);

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    // A submit in the picker's dialog bubbles, through the portal, to
    // the form the picker sits in.
    event.stopPropagation();
    if (!complete) return;
    setBusy(true);
    setFailure(undefined);
    core.createGroup({ name, lead, members }).then(created, (error) => {
      setFailure(t("groups.createFailed", { reason: message(error) }));
      setBusy(false);
    });
  };

  return (
    <form
      onSubmit={submit}
      aria-label={t("groups.new")}
      className="flex flex-col gap-4"
    >
      <fieldset disabled={busy} className="flex flex-col gap-4">
        <label className="flex flex-col gap-1.5 text-sm font-medium">
          {t("groups.name")}
          <Input
            value={name}
            onChange={(event) => setName(event.target.value)}
            className="font-normal"
          />
        </label>
        <label className="flex flex-col gap-1.5 text-sm font-medium">
          {t("groups.leadLabel")}
          <select
            value={lead}
            onChange={(event) => setLead(event.target.value)}
            className={SELECT}
          >
            <option value="">{t("groups.chooseLead")}</option>
            {participants.map(({ id, name }) => (
              <option key={id} value={id}>
                {name}
              </option>
            ))}
          </select>
        </label>
        <fieldset className="flex flex-col gap-1.5">
          <legend className="text-sm font-medium">{t("groups.members")}</legend>
          <div className="flex flex-wrap gap-x-4 gap-y-2">
            {participants.map(({ id, name }) => (
              <label key={id} className="flex items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  checked={id === lead || members.includes(id)}
                  disabled={id === lead}
                  onChange={(event) =>
                    setMembers((now) =>
                      event.target.checked
                        ? [...now, id]
                        : now.filter((one) => one !== id),
                    )
                  }
                  className="size-4 accent-primary"
                />
                {name}
              </label>
            ))}
          </div>
        </fieldset>
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <Button type="button" variant="outline" onClick={cancel}>
            {t("groups.cancel")}
          </Button>
          <Button type="submit" disabled={!complete}>
            {busy ? t("groups.creating") : t("groups.create")}
          </Button>
        </div>
      </fieldset>
    </form>
  );
}

// The choice of who manages a product or owns a process: a participant
// or a group, by name alone, and a new group made on the spot.
export function WhoPicker({
  core,
  label,
  value,
  change,
}: {
  core: HubCore;
  label: string;
  value: string;
  change: (id: string) => void;
}) {
  const t = useT();
  const participants = usePolled(core.participants).data;
  const groups = usePolled(core.groups);
  const [creating, setCreating] = useState(false);
  // A group made here, listed before the next read answers it.
  const [made, setMade] = useState<Group>();
  const listed = [
    ...(groups.data ?? []),
    ...(made && !groups.data?.some(({ id }) => id === made.id) ? [made] : []),
  ];

  return (
    <div className="flex flex-col gap-1.5">
      <label className="flex flex-col gap-1.5 text-sm font-medium">
        {label}
        <select
          value={value}
          onChange={(event) => change(event.target.value)}
          className={SELECT}
        >
          <option value="">{t("groups.chooseWho")}</option>
          {participants && participants.length > 0 && (
            <optgroup label={t("groups.participants")}>
              {participants.map(({ id, name }) => (
                <option key={id} value={id}>
                  {name}
                </option>
              ))}
            </optgroup>
          )}
          {listed.length > 0 && (
            <optgroup label={t("groups.groups")}>
              {listed.map(({ id, name }) => (
                <option key={id} value={id}>
                  {name}
                </option>
              ))}
            </optgroup>
          )}
        </select>
      </label>
      {groups.failure && (
        <p role="alert" className="text-xs text-danger">
          {t("groups.unreadable", { reason: groups.failure })}
        </p>
      )}
      <Button
        type="button"
        variant="ghost"
        size="sm"
        className="self-start"
        disabled={!participants}
        onClick={() => setCreating(true)}
      >
        {t("groups.new")}
      </Button>
      {creating && participants && (
        <Dialog open onOpenChange={(open) => !open && setCreating(false)}>
          <DialogContent className="gap-3 p-6">
            <DialogTitle className="text-xl font-bold">
              {t("groups.new")}
            </DialogTitle>
            <DialogDescription>{t("groups.leadShort")}</DialogDescription>
            <GroupForm
              core={core}
              participants={participants}
              created={(group) => {
                setCreating(false);
                setMade(group);
                groups.refresh();
                change(group.id);
              }}
              cancel={() => setCreating(false)}
            />
          </DialogContent>
        </Dialog>
      )}
    </div>
  );
}
