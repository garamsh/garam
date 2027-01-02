import { PlusIcon, SearchIcon } from "lucide-react";
import { type ReactNode, useState } from "react";

import { Button } from "../ui/button";
import { Input } from "../ui/input";
import {
  type BotChat,
  BotChatMark,
  type BotChatsPort,
  liveChats,
} from "./bot-chats";
import { DeleteChatDialog, ManagedChatRow, RenameChatDialog } from "./manage";

/** One chat as the list of all of them draws it. */
export interface WholeChat extends BotChat {
  // The line under the name: what it was last about.
  line?: ReactNode;
}

export interface AllChatsWords {
  list: string;
  search: string;
  newChat: string;
  archived: string;
  noMatch: string;
  noArchived: string;
  working: string;
  yours: string;
  more: (name: string) => string;
  rename: string;
  archive: string;
  unarchive: string;
  select: string;
  remove: string;
  cancel: string;
  name: string;
  save: string;
  deleteTitle: (name: string) => string;
  deletedTitle: string;
  deleting: string;
  ok: string;
}

const ROW =
  "grid min-h-14 w-full grid-cols-[1rem_minmax(0,1fr)_auto] items-center gap-x-3 rounded-lg px-3 text-left outline-none hover:bg-muted hover:[--status-surface:var(--muted)] focus-visible:ring-3 focus-visible:ring-ring/50 aria-[current]:bg-muted";

/**
 * Every chat of one bot in the middle of the window: found by name, each
 * with its menu, and the archived ones in their place while asked for.
 */
export function AllChats({
  chats,
  open,
  row,
  port,
  newChat,
  words,
}: {
  chats: readonly WholeChat[];
  // The chat on screen before this list was asked for.
  open?: string;
  row: (
    chat: WholeChat,
    props: { className: string; current: boolean; children: ReactNode },
  ) => ReactNode;
  port: BotChatsPort;
  // Absent where the app begins no further chat, and then not offered.
  newChat?: () => void;
  words: AllChatsWords;
}) {
  const [typed, setTyped] = useState("");
  const [inArchive, setInArchive] = useState(false);
  const [naming, setNaming] = useState<WholeChat>();
  const [removing, setRemoving] = useState<WholeChat>();
  const [failure, setFailure] = useState<string>();
  const query = typed.trim().toLocaleLowerCase();
  const inView = inArchive
    ? chats.filter((chat) => chat.archived)
    : (liveChats(chats) as WholeChat[]);
  const shown = inView
    .filter((chat) => chat.name.toLocaleLowerCase().includes(query))
    .sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
  return (
    <div className="mx-auto flex min-h-0 w-full max-w-200 flex-1 flex-col px-8 pt-7 max-md:px-4">
      <div className="flex flex-wrap gap-2.5 pb-3.5">
        <span className="relative min-w-48 flex-1">
          <SearchIcon
            aria-hidden
            className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
          />
          <Input
            type="search"
            aria-label={words.search}
            placeholder={words.search}
            className="h-9.5 py-0 pr-3 pl-9.5 max-md:h-11"
            value={typed}
            onChange={(event) => setTyped(event.target.value)}
          />
        </span>
        {newChat && (
          <Button
            type="button"
            variant="outline"
            className="h-9.5 px-3.5 max-md:h-11"
            onClick={newChat}
          >
            <PlusIcon aria-hidden />
            {words.newChat}
          </Button>
        )}
        <Button
          type="button"
          variant={inArchive ? "secondary" : "outline"}
          aria-pressed={inArchive}
          className="h-9.5 px-3.5 max-md:h-11"
          onClick={() => setInArchive(!inArchive)}
        >
          {words.archived}
        </Button>
      </div>
      {failure && (
        <p role="alert" className="py-1 text-xs text-danger">
          {failure}
        </p>
      )}
      {shown.length === 0 && (
        <p role="note" className="py-2 text-sm text-muted-foreground">
          {inArchive && inView.length === 0 ? words.noArchived : words.noMatch}
        </p>
      )}
      <ul
        aria-label={inArchive ? words.archived : words.list}
        className="-mx-3 min-h-0 flex-1 overflow-y-auto pb-6"
      >
        {shown.map((chat) => (
          <ManagedChatRow
            key={chat.id}
            name={chat.name}
            words={words}
            narrow
            archived={inArchive}
            rename={() => setNaming(chat)}
            archive={() => {
              setFailure(undefined);
              void port
                .archive(chat, !inArchive)
                .then((failed) => setFailure(failed || undefined));
            }}
            remove={
              chat.deletable === false ? undefined : () => setRemoving(chat)
            }
          >
            {row(chat, {
              className: ROW,
              current: chat.id === open,
              children: (
                <>
                  <BotChatMark state={chat.state} words={words} />
                  <span className="flex min-w-0 flex-col">
                    <span className="truncate text-sm leading-5.25 font-choice">
                      {chat.name}
                    </span>
                    {chat.line && (
                      <span className="truncate text-xs leading-4.75 text-muted-foreground">
                        {chat.line}
                      </span>
                    )}
                  </span>
                  <span className="text-xs text-muted-foreground group-hover/chat:invisible group-has-[[aria-haspopup]:focus-visible]/chat:invisible group-has-[[data-state=open]]/chat:invisible touch:visible!">
                    {chat.when}
                  </span>
                </>
              ),
            })}
          </ManagedChatRow>
        ))}
      </ul>
      {naming && (
        <RenameChatDialog
          words={{
            title: words.rename,
            field: words.name,
            save: words.save,
            cancel: words.cancel,
          }}
          name={naming.named ?? ""}
          placeholder={naming.own}
          maxLength={80}
          save={(name) => port.rename(naming, name)}
          close={() => setNaming(undefined)}
        />
      )}
      {removing && (
        <DeleteChatDialog
          words={{
            title: words.deleteTitle(removing.name),
            deleted: words.deletedTitle,
            line: port.removeLine(removing),
            action: words.remove,
            working: words.deleting,
            cancel: words.cancel,
            done: words.ok,
          }}
          confirm={async () => {
            const failed = await port.remove(removing);
            return failed ? { failure: failed } : undefined;
          }}
          close={() => setRemoving(undefined)}
        />
      )}
    </div>
  );
}
