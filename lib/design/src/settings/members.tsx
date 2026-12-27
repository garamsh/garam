import { EllipsisIcon, SearchIcon, UserIcon } from "lucide-react";
import { type ReactNode, useState } from "react";

import { Rows } from "../components/rows-loading";
import { cn } from "../lib/class-names";
import { Avatar, AvatarFallback } from "../ui/avatar";
import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { Input } from "../ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../ui/select";
import { useEnv } from "./env";
import {
  SETTINGS_FIELD,
  SettingsButton,
  SettingsFailure,
  SettingsGroup,
  SettingsPage,
  SettingsRow,
  SettingsSection,
  SettingsTile,
} from "./frame";

export interface Choice {
  value: string;
  label: string;
}

export interface RowAction {
  key: string;
  label: string;
  destructive?: boolean;
  run: () => void;
}

export interface MemberRow {
  id: string;
  name: string;
  you?: boolean;
  // The teams holding the person, absent where they were not read.
  teams?: readonly Choice[];
  role: string;
  // The roles the person may be given, absent where the role is fixed.
  choices?: readonly Choice[];
  chooseRole?: (role: string) => void;
  actions: readonly RowAction[];
}

// The value of a filter that narrows nothing.
export const ANY = "any";

// A Korean name's first character; otherwise the first letters of two
// words, or of the one word there is.
function initials(name: string) {
  const words = name.trim().split(/\s+/);
  if (/^\p{Script=Hangul}/u.test(words[0])) return words[0][0];
  return (
    words.length > 1 ? words[0][0] + words[1][0] : words[0].slice(0, 2)
  ).toUpperCase();
}

// The organization's people: looked through by name, narrowed by team
// and role, each with their role and what may be done to them.
export function MembersSettings({
  members,
  roles,
  teams,
  team,
  chooseTeam,
  role,
  chooseRole,
  busy = false,
  invite,
  failure,
  retry,
  invitations,
  tabs,
}: {
  // Absent until read.
  members?: readonly MemberRow[];
  // Every role, as the filter lists them and a row names its own.
  roles: readonly Choice[];
  // Absent where the organization has none, or they were not read.
  teams?: readonly Choice[];
  team: string;
  chooseTeam: (team: string) => void;
  role: string;
  chooseRole: (role: string) => void;
  // A change is on its way; another waits for its answer.
  busy?: boolean;
  invite?: ReactNode;
  failure?: string;
  // Present where the people were not read.
  retry?: () => void;
  invitations?: ReactNode;
  // What else the screen holds, drawn under its name. The counts are
  // then the tabs' to say.
  tabs?: ReactNode;
}) {
  const { t } = useEnv();
  const [query, setQuery] = useState("");
  const word = query.trim().toLocaleLowerCase();
  const shown = members?.filter(
    (one) =>
      one.name.toLocaleLowerCase().includes(word) &&
      (role === ANY || one.role === role) &&
      (team === ANY || one.teams?.some((held) => held.value === team)),
  );
  const filter = (
    label: string,
    all: string,
    value: string,
    choose: (value: string) => void,
    choices: readonly Choice[],
  ) => (
    <Select value={value} onValueChange={choose}>
      <SelectTrigger aria-label={label} className={cn("pl-3", SETTINGS_FIELD)}>
        <SelectValue />
      </SelectTrigger>
      <SelectContent position="popper">
        <SelectItem value={ANY}>{all}</SelectItem>
        {choices.map((one) => (
          <SelectItem key={one.value} value={one.value}>
            {one.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
  return (
    <SettingsPage
      title={t("prefs.members")}
      count={tabs ? undefined : members?.length}
      action={invite}
    >
      {tabs}
      {/* The search stands closer under the name than a box would. */}
      <div className="-mt-2 flex flex-col gap-3">
        <div className="flex flex-wrap gap-2">
          <div className="relative min-w-48 flex-1">
            <SearchIcon
              aria-hidden
              className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
            />
            <Input
              type="search"
              aria-label={t("prefs.searchName")}
              placeholder={t("prefs.searchName")}
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              className={cn("h-8 pl-9", SETTINGS_FIELD)}
            />
          </div>
          {!!teams?.length &&
            filter(
              t("prefs.team"),
              t("prefs.allTeams"),
              team,
              chooseTeam,
              teams,
            )}
          {filter(
            t("prefs.role"),
            t("prefs.allRoles"),
            role,
            chooseRole,
            roles,
          )}
        </div>
        {failure && (
          <div className="flex items-center gap-2">
            <SettingsFailure>{failure}</SettingsFailure>
            {retry && (
              <SettingsButton onClick={retry}>
                {t("prefs.retry")}
              </SettingsButton>
            )}
          </div>
        )}
        {!shown ? (
          !failure && <Rows label={t("prefs.reading")} rows={3} />
        ) : shown.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t("prefs.nobody")}</p>
        ) : (
          <SettingsGroup label={t("prefs.members")}>
            {shown.map((one) => (
              <SettingsRow
                key={one.id}
                leading={
                  <Avatar aria-hidden className="size-8">
                    <AvatarFallback className="text-xs font-normal">
                      {initials(one.name)}
                    </AvatarFallback>
                  </Avatar>
                }
                title={
                  <span data-name className="min-w-0 truncate">
                    {one.name}
                  </span>
                }
                // Held where there is nothing to do too, so the roles
                // stand in one column.
                menu={
                  <div className="w-8 shrink-0">
                    {one.actions.length > 0 && (
                      <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            disabled={busy}
                            aria-label={t("prefs.more", { name: one.name })}
                          >
                            <EllipsisIcon aria-hidden />
                          </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end" className="w-max">
                          {one.actions.map((action) => (
                            <DropdownMenuItem
                              key={action.key}
                              variant={
                                action.destructive ? "destructive" : "default"
                              }
                              onSelect={action.run}
                            >
                              {action.label}
                            </DropdownMenuItem>
                          ))}
                        </DropdownMenuContent>
                      </DropdownMenu>
                    )}
                  </div>
                }
                detail={[
                  ...(one.you ? [t("prefs.you")] : []),
                  ...(one.teams?.map((held) => held.label) ?? []),
                ].join(", ")}
              >
                {one.choices && one.chooseRole ? (
                  <Select
                    value={one.role}
                    disabled={busy}
                    onValueChange={one.chooseRole}
                  >
                    <SelectTrigger
                      aria-label={t("prefs.roleOf", { name: one.name })}
                      className={SETTINGS_FIELD}
                    >
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent position="popper">
                      {one.choices.map((choice) => (
                        <SelectItem key={choice.value} value={choice.value}>
                          {choice.label}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                ) : (
                  <span className="text-sm text-muted-foreground">
                    {roles.find((each) => each.value === one.role)?.label ??
                      one.role}
                  </span>
                )}
              </SettingsRow>
            ))}
          </SettingsGroup>
        )}
      </div>
      {invitations}
    </SettingsPage>
  );
}

export interface PendingInvitation {
  id: string;
  title: string;
  detail?: string;
  // What the cancelling button is called to a screen reader.
  revokeLabel: string;
}

// The invitations nobody has used. Nothing is drawn where there are
// none and the read worked.
export function PendingInvitations({
  invitations,
  failure,
  busy = false,
  revoke,
}: {
  invitations?: readonly PendingInvitation[];
  failure?: string;
  busy?: boolean;
  revoke: (id: string) => void;
}) {
  const { t } = useEnv();
  if (!invitations?.length && !failure) return null;
  return (
    <SettingsSection
      title={t("prefs.invitations")}
      count={invitations?.length || undefined}
    >
      {failure && <SettingsFailure>{failure}</SettingsFailure>}
      {!!invitations?.length && (
        <SettingsGroup label={t("prefs.invitations")}>
          {invitations.map((one) => (
            <SettingsRow
              key={one.id}
              leading={
                <SettingsTile>
                  <UserIcon />
                </SettingsTile>
              }
              title={one.title}
              detail={one.detail}
              wrap
            >
              <SettingsButton
                disabled={busy}
                aria-label={one.revokeLabel}
                onClick={() => revoke(one.id)}
              >
                {t("prefs.cancel")}
              </SettingsButton>
            </SettingsRow>
          ))}
        </SettingsGroup>
      )}
    </SettingsSection>
  );
}
