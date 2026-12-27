import { MessageCircleIcon, MoreHorizontalIcon } from "lucide-react";
import { pageTitle } from "../tree/title";
import { type Ref } from "react";

import { Button } from "../../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "../../ui/dropdown-menu";
import { cn } from "../../lib/class-names";
import { Face, useDesign, useName, useT } from "../env/env";
import type { Page } from "../port/model";
import type { Keeping, Refusal } from "../port/port";
import { MenuEntries } from "./menu-entries";
import { keyLabel, type MoreItem, trashEntry } from "./more";

export type SaveState = "saved" | "saving" | "conflict" | Refusal;

// The top of a page keeps the few things that have no place in the
// text, always in sight: where the page is, who else is here, whether it
// is saved, its conversation, Share and one ⋯.
export function PageHeader({
  page,
  trail,
  here,
  save,
  kept,
  retrySave,
  resolveSave,
  chats,
  chatOpen,
  toggleChat,
  chatLabel,
  chatButton,
  shareLabel,
  openShare,
  shareButton,
  more,
  canTrash,
  trash,
  onCloseMenu,
  go,
}: {
  page: Page;
  // The pages above it, the top one first.
  trail: Page[];
  // Who else has the page open now.
  here: string[];
  save: SaveState;
  // Whether what is not saved is on this computer.
  kept?: Keeping | null;
  retrySave: () => void;
  // Which of two changes to the same words the person keeps.
  resolveSave: (keep: "mine" | "theirs") => void;
  chats: number;
  chatOpen: boolean;
  toggleChat: () => void;
  // What the bubble opens, where it is not the page's conversation.
  chatLabel?: string;
  chatButton?: Ref<HTMLButtonElement>;
  // Who the page's grants reach, in a word; empty where unread.
  shareLabel: string;
  // Absent on a page that is not shared: no Share is drawn.
  openShare?: () => void;
  shareButton: Ref<HTMLButtonElement>;
  more: MoreItem[];
  canTrash: boolean;
  trash: () => void;
  // Called as the ⋯ closes; it may keep the focus from going back to a
  // ⋯ whose page is gone.
  onCloseMenu: (event: Event) => void;
  go: (id: string) => void;
}) {
  const { t } = useT();
  const name = useName();
  const design = useDesign();
  const unkept = save !== "saved" && save !== "saving";
  // What is pressed goes under the title where large text leaves no room
  // beside it.
  return (
    <header className="sticky top-0 z-20 flex min-h-12 flex-wrap items-center gap-x-2 bg-background/90 px-4 backdrop-blur max-md:pl-14 touch:min-h-14">
      <nav
        aria-label={t("path")}
        className="flex min-w-24 flex-1 items-center gap-1 text-sm text-muted-foreground"
      >
        {trail.map((a) => (
          <span
            key={a.id}
            className="flex min-w-0 items-center gap-1 max-sm:hidden"
          >
            <button
              type="button"
              onClick={() => go(a.id)}
              className="truncate rounded px-1 hover:bg-muted hover:text-foreground touch:min-h-11"
            >
              {pageTitle(a, t)}
            </button>
            <span aria-hidden>/</span>
          </span>
        ))}
        <span className="min-w-12 truncate px-1 font-medium text-foreground">
          {pageTitle(page, t)}
        </span>
      </nav>
      {here.length > 0 && (
        <span
          title={t("hereNow", { who: here.map(name).join(", ") })}
          className="flex -space-x-1.5"
        >
          {here.map((who) => (
            <span key={who} className="rounded-full ring-2 ring-background">
              <Face id={who} size={22} />
            </span>
          ))}
        </span>
      )}
      <span
        role="status"
        className={cn(
          "text-right text-xs",
          unkept ? "text-destructive" : "text-muted-foreground max-sm:sr-only",
        )}
      >
        {t(`save.${save}`)}
        {save !== "saved" && kept && ` · ${t(`draft.${kept}`)}`}
        {unkept && save !== "conflict" && (
          <button
            type="button"
            onClick={retrySave}
            className="ml-1 inline-flex h-6 items-center rounded px-1 underline underline-offset-2 hover:bg-muted touch:h-11"
          >
            {t("save.retry")}
          </button>
        )}
        {save === "conflict" &&
          (["mine", "theirs"] as const).map((keep) => (
            <button
              key={keep}
              type="button"
              onClick={() => resolveSave(keep)}
              className="ml-1 inline-flex h-6 items-center rounded px-1 underline underline-offset-2 hover:bg-muted touch:h-11"
            >
              {t(keep === "mine" ? "save.keepMine" : "save.keepTheirs")}
            </button>
          ))}
      </span>
      {openShare && (
        <Button
          variant="outline"
          size="sm"
          ref={shareButton}
          onClick={openShare}
          className="ml-auto gap-1.5 touch:h-11"
        >
          {t("share")}
          {shareLabel && (
            <span className="text-xs font-normal text-muted-foreground max-sm:hidden">
              {shareLabel}
            </span>
          )}
        </Button>
      )}
      <Button
        variant="ghost"
        size="sm"
        ref={chatButton}
        aria-pressed={chatOpen}
        onClick={toggleChat}
        title={chatLabel ?? t("chat.aboutPage")}
        className={cn(
          "gap-1.5 touch:h-11",
          !openShare && "ml-auto",
          chatOpen && "bg-muted",
        )}
      >
        <MessageCircleIcon className="size-4" />
        <span className="tabular-nums">{chats || ""}</span>
        <span className="sr-only">{chatLabel ?? t("chat.aboutPage")}</span>
      </Button>
      {design.menu === "inline" ? (
        <span className="flex items-center gap-1">
          {more.map((m) => (
            <Button
              key={m.id}
              variant="ghost"
              size="sm"
              onClick={m.run}
              aria-pressed={m.checked}
              {...(m.key && {
                title: keyLabel(m.key),
                "aria-keyshortcuts": `Control+Alt+${m.key.toUpperCase()}`,
              })}
              className="touch:h-11"
            >
              {m.label}
            </Button>
          ))}
          {canTrash && (
            <Button
              variant="ghost"
              size="sm"
              onClick={trash}
              className="text-destructive touch:h-11"
            >
              {t("toTrash")}
            </Button>
          )}
        </span>
      ) : more.length === 0 && !canTrash ? null : (
        <DropdownMenu>
          <DropdownMenuTrigger
            data-page-more
            aria-label={t("more")}
            className="flex size-8 items-center justify-center rounded-md text-muted-foreground hover:bg-muted touch:size-11"
          >
            <MoreHorizontalIcon className="size-4" />
          </DropdownMenuTrigger>
          <DropdownMenuContent
            align="end"
            // Clear of the window's edge and under the header's line.
            alignOffset={8}
            sideOffset={8}
            className="w-58 rounded-xl border p-1.5 ring-0"
            onCloseAutoFocus={onCloseMenu}
          >
            <MenuEntries
              roomy
              entries={[...more, ...(canTrash ? [trashEntry(t, trash)] : [])]}
            />
          </DropdownMenuContent>
        </DropdownMenu>
      )}
    </header>
  );
}
