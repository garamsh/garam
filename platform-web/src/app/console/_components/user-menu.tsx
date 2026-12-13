"use client";

import { useEffect, useState, useTransition } from "react";
import {
  KeyRound,
  LogOut,
  Monitor,
  Moon,
  Settings,
  Sun,
  UserRound,
} from "lucide-react";

import { Avatar, AvatarFallback } from "@garam/design/ui/avatar";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import {
  logOut,
  readNotifications,
  setNotification,
  setNotificationAddress,
  type NotificationChoice,
  type NotificationsState,
} from "@/features/auth/actions";
import { Input } from "@garam/design/ui/input";
import { useTheme } from "@/hooks/use-theme";
import { LOCALES, isLocale } from "@/lib/locale";
import { useLocale, useTranslator } from "@/lib/messages/locale-context";
import { setLocale } from "@/lib/set-locale";
import { parseThemePreference } from "@garam/design/lib/theme";

import { IntentLink } from "./intent-link";

const THEMES = [
  { value: "system", label: "shell.theme.system", icon: Monitor },
  { value: "light", label: "shell.theme.light", icon: Sun },
  { value: "dark", label: "shell.theme.dark", icon: Moon },
] as const;

const NOTIFICATIONS = [
  { kind: "chats", label: "shell.notifications.chats" },
  { kind: "handOffs", label: "shell.notifications.handOffs" },
  { kind: "faults", label: "shell.notifications.faults" },
  { kind: "email", label: "shell.notifications.email" },
] as const satisfies readonly { kind: NotificationChoice; label: string }[];

/**
 * The member's notification choices, read from the platform each
 * time the menu opens and written back one kind at a time (ADR-0280).
 * What a checkbox shows is what the platform answered it holds.
 */
function NotificationChoices() {
  const t = useTranslator();
  const [state, setState] = useState<NotificationsState | null>(null);
  const [failed, setFailed] = useState(false);
  const [address, setAddress] = useState<string | null>(null);

  useEffect(() => {
    let current = true;
    void readNotifications().then((read) => {
      if (!current) return;
      setState(read);
      if (read.status === "ok") setAddress(read.notifications.address);
    });
    return () => {
      current = false;
    };
  }, []);

  const choose = (kind: NotificationChoice, on: boolean) => {
    void setNotification(kind, on).then((saved) => {
      setFailed(saved.status !== "ok");
      if (saved.status === "ok") setState(saved);
    });
  };

  // The address is written when the member leaves the field or presses
  // Enter, and only if it changed; what the platform answers is shown,
  // so a refused address does not look kept.
  const saveAddress = (value: string) => {
    if (state?.status !== "ok" || value.trim() === state.notifications.address)
      return;
    void setNotificationAddress(value.trim()).then((saved) => {
      setFailed(saved.status !== "ok");
      if (saved.status === "ok") {
        setState(saved);
        setAddress(saved.notifications.address);
      }
    });
  };

  return (
    <>
      <DropdownMenuLabel className="text-xs text-muted-foreground">
        {t("shell.notifications")}
      </DropdownMenuLabel>
      {state === null ? null : state.status === "unavailable" ? (
        <p role="status" className="px-2 py-1.5 text-sm text-muted-foreground">
          {t("shell.notifications.unavailable")}
        </p>
      ) : (
        NOTIFICATIONS.map(({ kind, label }) => (
          <DropdownMenuCheckboxItem
            key={kind}
            checked={state.notifications[kind]}
            disabled={kind === "email" && state.notifications.address === ""}
            onSelect={(event) => event.preventDefault()}
            onCheckedChange={(on) => choose(kind, on)}
          >
            {t(label)}
          </DropdownMenuCheckboxItem>
        ))
      )}
      {state?.status === "ok" && (
        <div className="px-2 py-1.5">
          <Input
            type="email"
            aria-label={t("shell.notifications.address")}
            placeholder={t("shell.notifications.address")}
            maxLength={254}
            value={address ?? ""}
            onChange={(event) => setAddress(event.target.value)}
            onBlur={(event) => saveAddress(event.target.value)}
            onKeyDown={(event) => {
              // The menu would take letters for a search and Enter for a
              // choice.
              event.stopPropagation();
              if (event.key === "Enter") saveAddress(event.currentTarget.value);
            }}
          />
          <p className="mt-1.5 max-w-56 text-xs text-muted-foreground">
            {t("shell.notifications.mailed")}
          </p>
        </div>
      )}
      {failed && (
        <p role="alert" className="px-2 py-1.5 text-sm text-destructive">
          {t("shell.notifications.saveFailed")}
        </p>
      )}
    </>
  );
}

/**
 * The app's own settings, the gear at the rail's foot (mockup 8,
 * decision 2): the console's theme and language, which belong to this
 * browser, and the member's notifications, which belong to them.
 */
export function AppSettingsMenu() {
  const locale = useLocale();
  const t = useTranslator();
  const [, choose] = useTransition();
  const { theme, setTheme } = useTheme();

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          type="button"
          aria-label={t("shell.settings")}
          title={t("shell.settings")}
          className="flex size-9 items-center justify-center rounded-xl text-muted-foreground outline-none hover:bg-sidebar-accent focus-visible:ring-3 focus-visible:ring-ring/50"
        >
          <Settings className="size-5" />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        className="min-w-56"
        align="end"
        side="right"
        sideOffset={8}
      >
        <DropdownMenuLabel className="text-xs text-muted-foreground">
          {t("shell.theme")}
        </DropdownMenuLabel>
        <DropdownMenuRadioGroup
          value={theme}
          onValueChange={(value) => setTheme(parseThemePreference(value))}
        >
          {THEMES.map(({ value, label, icon: Icon }) => (
            <DropdownMenuRadioItem key={value} value={value}>
              <Icon />
              {t(label)}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
        <DropdownMenuSeparator />
        <DropdownMenuLabel className="text-xs text-muted-foreground">
          {t("locale.label")}
        </DropdownMenuLabel>
        <DropdownMenuRadioGroup
          value={locale}
          onValueChange={(value) => {
            if (isLocale(value)) choose(() => setLocale(value));
          }}
        >
          {LOCALES.map((choice) => (
            <DropdownMenuRadioItem key={choice} value={choice}>
              {t(`locale.${choice}`)}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
        <DropdownMenuSeparator />
        <NotificationChoices />
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/**
 * The signed-in identity and the way out. `nickname` is null when the
 * API did not say who is signed in; the sessions page and signing out
 * stay offered, since neither needs the answer.
 */
export function UserMenu({ nickname }: { nickname: string | null }) {
  const t = useTranslator();

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          type="button"
          aria-label={t("shell.account")}
          title={nickname ?? t("shell.account")}
          className="rounded-full outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
        >
          <Avatar className="size-8">
            <AvatarFallback className="text-xs">
              {nickname ? (
                nickname.slice(0, 2).toUpperCase()
              ) : (
                <UserRound className="size-4" />
              )}
            </AvatarFallback>
          </Avatar>
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        className="min-w-56"
        align="end"
        side="right"
        sideOffset={8}
      >
        <DropdownMenuItem asChild>
          <IntentLink href="/console/sessions">
            <KeyRound />
            {t("shell.sessions")}
          </IntentLink>
        </DropdownMenuItem>
        <form action={logOut}>
          <DropdownMenuItem asChild>
            <button type="submit" className="w-full">
              <LogOut />
              {t("shell.signOut")}
            </button>
          </DropdownMenuItem>
        </form>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
