import { StarIcon } from "lucide-react";
import {
  type ComponentProps,
  Fragment,
  type ReactNode,
  type Ref,
  useEffect,
  useRef,
  useState,
} from "react";

import { Rows } from "../components/rows-loading";
import { UnreadDot } from "../components/unread-dot";
import { OrgFilter, OrgMark } from "../inbox/org-filter";
import { Button } from "../ui/button";
import {
  type BotChat,
  BotChats,
  type BotChatsProps,
  BotFold,
  liveChats,
} from "./bot-chats";
import {
  ArchiveFilter,
  ChatSelectionBar,
  DeleteChatDialog,
  ManagedChatRow,
  RenameChatDialog,
} from "./manage";
import { listedWorks, rowCount, useNow, type Work } from "./work";
import { WorkCount, WorkRows } from "./work-rows";
import type { Say } from "./words";

/** As long as a chat's name may be. */
const CHAT_NAME = 80;

/** One chat as a list draws it. */
export interface ListedChat {
  // Tells the chats apart.
  id: string;
  // What the row calls it.
  name: string;
  // What the app marks the name with.
  mark?: ReactNode;
  // The face, 28 across, with how the other stands.
  face: ReactNode;
  // When a message was last said, as the app writes a time.
  when?: ReactNode;
  unread: number;
  // The organization it is of, none for the person's own.
  org?: { id: string; name: string };
  // The line under the name; doing is what the bot works on now.
  under: (doing?: string) => ReactNode;
  // A bot that is off keeps its task, and does nothing with it.
  off?: boolean;
  archived?: boolean;
  // Listed first, under the starred, where the app keeps stars.
  favorite?: boolean;
  star?: { on: boolean; label: string; toggle: () => void };
  // False for a chat that is not deleted.
  deletable?: boolean;
  // How many chats deleting the row deletes, one where not said.
  holds?: number;
  // A chat nothing is done to from here: its row has no menu and is not
  // picked.
  fixed?: boolean;
  // The person's own name for it, and the name it has without one.
  named?: string;
  own: string;
  // What its bot works on, as rows that open under it.
  works?: readonly Work[];
  // The chats of its bot. Only with two or more does the row open on
  // them; with fewer it is the bot's one chat.
  chats?: readonly BotChat[];
}

export interface ChatListWords {
  list: string;
  chats: string;
  archived: string;
  // Of the starred, where the app keeps stars: the group's name, and
  // what is read with a row's mark.
  favorites?: string;
  starred?: string;
  unread: (count: number) => string;
  // Said of the rows shaped like a list's while it is read.
  reading?: string;
  more: (name: string) => string;
  rename: string;
  archive: string;
  unarchive: string;
  select: string;
  remove: string;
  picked: (count: number) => string;
  cancel: string;
  name: string;
  save: string;
  deleteTitle: (name: string) => string;
  deleteTitleMany: (count: number) => string;
  // Said over what stayed, once the chats asked for are gone.
  deletedTitle: string;
  deletedTitleMany: (count: number) => string;
  deleting: string;
  ok: string;
  // The organizations' choice: what it is called, every one, and short.
  orgFilter: string;
  orgAll: string;
  orgAllShort: string;
}

/** How deleting came out, where not everything went. */
export interface Removed<C> {
  // The chats that stayed; confirming again goes on with them.
  left: readonly C[];
  failure?: string;
  // What stayed of the chats that did go.
  note?: string;
}

/** What is done to chats. Each answers what to say where it failed. */
export interface ChatListPort<C> {
  rename: (chat: C, name: string) => Promise<string | void>;
  archive: (chats: readonly C[], archived: boolean) => Promise<string | void>;
  // shown is every row on the screen as the chats were asked for.
  remove: (chats: readonly C[], shown: readonly C[]) => Promise<Removed<C>>;
  // The line the delete question asks under its title.
  removeLine: (chats: readonly C[]) => string;
}

/**
 * The person's chats: the starred first, then the others in the order
 * given. A row is the face with its status, the name, when it was last
 * said and whose it is, with a dot where something is unread. Its menu
 * names, archives and deletes the chat, and the archived ones are listed
 * in their place while asked for (ADR-0413).
 */
export function ChatList<C extends ListedChat>({
  chats,
  port,
  words,
  row,
  draw,
  open,
  openOrg,
  asks = 0,
  orgs: named = [],
  filterAsMenu = true,
  reading = false,
  hideEmpty = false,
  works,
  botChats,
  notices,
  orgNone,
  more,
  listRef,
  onDeleteClosed,
}: {
  chats: readonly C[];
  port: ChatListPort<C>;
  words: ChatListWords;
  // The element a row is, a button or a link to the chat.
  row: (
    chat: C,
    props: {
      className: string;
      current: boolean;
      children: ReactNode;
    },
  ) => ReactNode;
  // Draws the rows in place of this list's own, for a page's list.
  draw?: (chat: C) => ReactNode;
  // The chat on screen, and the organization it is of.
  open?: string;
  openOrg?: string;
  // How many times a chat was asked for by name, from outside the list
  // too.
  asks?: number;
  // Organizations offered besides those the listed chats are of.
  orgs?: readonly { id: string; name: string }[];
  // The choice is one button's menu however few, for a narrow column.
  filterAsMenu?: boolean;
  reading?: boolean;
  // Draws nothing where there is nothing to list.
  hideEmpty?: boolean;
  // The words of what a bot works on, how a time of it is written, and
  // how one is opened.
  works?: {
    say: Say;
    time: (at: string) => string;
    open?: (chat: C, id: string) => void;
    label: (name: string, count: number, open: boolean) => string;
  };
  // The chats under a bot that has two or more.
  botChats?: BotChatsProps<C>;
  // Lines over the rows, such as an organization that was not read.
  notices?: ReactNode;
  // Said where the chosen organization has no chat.
  orgNone?: string;
  // Reads on, where the chats come a page at a time.
  more?: {
    load?: () => void;
    pending: boolean;
    failed: boolean;
    words: { more: string; failed: string };
  };
  listRef?: Ref<HTMLElement>;
  onDeleteClosed?: () => void;
}) {
  const [inArchive, setInArchive] = useState(false);
  // The chats picked, while picking.
  const [picked, setPicked] = useState<ReadonlySet<string>>();
  const [naming, setNaming] = useState<C>();
  const [removing, setRemoving] = useState<readonly C[]>();
  const [failure, setFailure] = useState<string>();
  // The chats whose works are open as rows under them.
  const [unfolded, setUnfolded] = useState<ReadonlySet<string>>(new Set());
  const [chosen, setChosen] = useState<string>();
  // One bot's chats are open at a time, at first those of the chat on
  // screen.
  const holder = chats.find((chat) =>
    chat.chats?.some((one) => one.id === botChats?.open),
  )?.id;
  const [held, setHeld] = useState(holder);
  const [openBot, setOpenBot] = useState(holder);
  if (holder !== held) {
    setHeld(holder);
    if (holder !== undefined) setOpenBot(holder);
  }
  // A chat that opens, or is asked for, outside the chosen organization
  // brings every organization back, so its row is listed.
  const [seen, setSeen] = useState({ open, asks });
  if (seen.open !== open || seen.asks !== asks) {
    setSeen({ open, asks });
    if (chosen && open !== undefined && openOrg !== chosen)
      setChosen(undefined);
  }
  // Said once the delete question is gone and focus has gone back.
  const asked = useRef(false);
  useEffect(() => {
    if (removing) {
      asked.current = true;
      return;
    }
    if (!asked.current) return;
    asked.current = false;
    onDeleteClosed?.();
  }, [removing, onDeleteClosed]);
  const now = useNow(
    false,
    chats.some((chat) => chat.works?.length),
  );

  // A page not read yet may hold an archived one.
  const mayArchive = chats.some((chat) => chat.archived) || !!more?.load;
  // With nothing archived there is no archive to be in.
  const archive = inArchive && mayArchive;
  const inView = chats.filter((chat) => !!chat.archived === archive);
  const listed = archive
    ? inView
    : [
        ...inView.filter((chat) => chat.favorite),
        ...inView.filter((chat) => !chat.favorite),
      ];
  // The organizations the listed chats are of, with what is unread in
  // each.
  const orgs = new Map<string, { id: string; name: string; yours: number }>(
    named.map((org) => [org.id, { ...org, yours: 0 }]),
  );
  let total = 0;
  for (const chat of listed) {
    total += chat.unread;
    if (chat.org)
      orgs.set(chat.org.id, {
        ...chat.org,
        yours: (orgs.get(chat.org.id)?.yours ?? 0) + chat.unread,
      });
  }
  // Offered only where there are two organizations or more; one no
  // longer among them counts as none chosen.
  const filtered = orgs.size > 1;
  const only = filtered && chosen && orgs.has(chosen) ? chosen : undefined;
  const ofChosen = (chat: C) => !only || chat.org?.id === only;
  const hidden = listed.reduce(
    (sum, chat) => sum + (ofChosen(chat) || chat.id === open ? 0 : chat.unread),
    0,
  );
  const shown = listed.filter(ofChosen);
  // The chats the delete question is about, as the rows hold them now.
  const going = (removing ?? []).reduce(
    (sum, chat) =>
      sum + (chats.find((one) => one.id === chat.id)?.holds ?? chat.holds ?? 1),
    0,
  );
  const starred = archive ? [] : shown.filter((chat) => chat.favorite);
  const others = shown.filter((chat) => !starred.includes(chat));
  const marked = shown.filter((chat) => picked?.has(chat.id));

  if (hideEmpty && !reading && chats.length === 0 && !removing) return null;

  const stopPicking = () => setPicked(undefined);
  const flip = (id: string) =>
    setPicked((was) => {
      const next = new Set(was);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  const archiveThese = (these: readonly C[]) => {
    setFailure(undefined);
    stopPicking();
    void port
      .archive(these, !archive)
      .then((failed) => setFailure(failed || undefined));
  };
  // Only what can be deleted is asked about.
  const remove = (these: readonly C[]) => {
    const some = these.filter((chat) => chat.deletable !== false);
    if (some.length > 0) setRemoving(some);
  };

  const list = (label: string, rows: readonly C[]) => (
    <ul aria-label={label} className="flex flex-col">
      {rows.map((chat) => {
        const own = liveChats(chat.chats);
        const several = !!botChats && !draw && !archive && own.length >= 2;
        const unfoldedBot = several && openBot === chat.id;
        const count = chat.id === open ? 0 : chat.unread;
        // With its chats open, the one on screen is marked among them.
        const current =
          chat.id === open && !(unfoldedBot && holder === chat.id);
        const listedOf = listedWorks(chat.works ?? [], now);
        const beside = picked || draw || several ? 0 : rowCount(listedOf);
        // Picking takes the count away and leaves open rows open, so
        // that nothing under them moves.
        const spread =
          !draw && !several && unfolded.has(chat.id) && listedOf.length > 0;
        const inHand =
          !chat.off && listedOf.find((work) => work.state === "running");
        // What is done to several chats is done to each of them.
        const Row = chat.fixed || several ? FixedRow : ManagedChatRow;
        return (
          <Fragment key={chat.id}>
            <Row
              name={chat.name}
              words={{
                more: words.more,
                rename: words.rename,
                archive: words.archive,
                unarchive: words.unarchive,
                select: words.select,
                remove: words.remove,
              }}
              archived={archive}
              star={chat.star}
              selection={
                picked && {
                  picked: picked.has(chat.id),
                  toggle: () => flip(chat.id),
                }
              }
              rename={() => setNaming(chat)}
              archive={() => archiveThese([chat])}
              remove={
                chat.deletable === false ? undefined : () => remove([chat])
              }
              select={() => flip(chat.id)}
            >
              {draw ? (
                draw(chat)
              ) : (
                <div className="relative">
                  {row(chat, {
                    current,
                    className:
                      "flex min-h-12 w-full min-w-0 items-center gap-2 rounded-row pr-2 pl-5 text-left text-sm transition-colors outline-none [--status-surface:var(--sidebar)] hover:bg-sidebar-accent hover:[--status-surface:var(--sidebar-accent)] focus-visible:ring-3 focus-visible:ring-ring/50 aria-[current]:bg-sidebar-accent aria-[current]:[--status-surface:var(--sidebar-accent)] py-1 max-md:min-h-14",
                    children: (
                      <>
                        {chat.face}
                        <span className="flex min-w-0 flex-1 flex-col">
                          <span className="flex min-w-0 items-center gap-2">
                            <span className="min-w-0 flex-1 truncate font-[550] text-foreground">
                              {chat.name}
                            </span>
                            {chat.mark}
                            {chat.favorite && !archive && (
                              <>
                                <StarIcon
                                  aria-hidden
                                  className="size-3 shrink-0 fill-current text-muted-foreground"
                                />
                                <span className="sr-only">{words.starred}</span>
                              </>
                            )}
                            {count > 0 && (
                              <UnreadDot label={words.unread(count)} />
                            )}
                            {/* The time gives its place to the row's menu. */}
                            {chat.when && !unfoldedBot && (
                              <span className="shrink-0 text-caption leading-5 text-muted-foreground group-hover/chat:invisible group-has-[[aria-haspopup]:focus-visible]/chat:invisible group-has-[[data-state=open]]/chat:invisible touch:visible!">
                                {chat.when}
                              </span>
                            )}
                          </span>
                          <span
                            className={`flex min-w-0 items-center gap-1 text-caption leading-5 text-muted-foreground ${several && !unfoldedBot ? "pr-12 max-md:pr-20" : beside > 0 ? "pr-8 max-md:pr-12" : ""}`}
                          >
                            {/* With its rows open, they say what it does. */}
                            {chat.under(
                              several
                                ? unfoldedBot
                                  ? undefined
                                  : botChats.words.count(own.length)
                                : inHand && !spread
                                  ? inHand.name || works?.say("work.working")
                                  : undefined,
                            )}
                          </span>
                        </span>
                      </>
                    ),
                  })}
                  {several && !picked && (
                    <BotFold
                      bot={chat.name}
                      chats={own}
                      open={unfoldedBot}
                      toggle={() =>
                        setOpenBot(unfoldedBot ? undefined : chat.id)
                      }
                      newChat={
                        botChats.newChat && (() => botChats.newChat!(chat))
                      }
                      words={botChats.words}
                    />
                  )}
                  {works && (
                    <WorkCount
                      count={beside}
                      open={spread}
                      toggle={() =>
                        setUnfolded((was) => {
                          const next = new Set(was);
                          if (!next.delete(chat.id)) next.add(chat.id);
                          return next;
                        })
                      }
                      label={works.label(chat.name, beside, spread)}
                      // Above the row's menu button, which lies over this
                      // corner and takes the press even while unseen.
                      className="absolute right-1.5 bottom-1.5 z-10 px-0 text-caption text-sidebar-foreground"
                    />
                  )}
                </div>
              )}
            </Row>
            {unfoldedBot && (
              <li inert={!!picked}>
                <BotChats
                  bot={chat}
                  chats={own}
                  open={botChats.open}
                  row={botChats.row}
                  port={botChats.port}
                  all={botChats.all}
                  words={botChats.words}
                  menu={words}
                />
              </li>
            )}
            {spread && works && (
              <li inert={!!picked} className="pr-2 pb-1 pl-11">
                <WorkRows
                  works={listedOf}
                  say={works.say}
                  time={works.time}
                  open={works.open && ((id) => works.open!(chat, id))}
                />
              </li>
            )}
          </Fragment>
        );
      })}
    </ul>
  );

  return (
    <>
      <nav
        ref={listRef}
        tabIndex={-1}
        aria-label={words.list}
        className="flex flex-col rounded-md outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
      >
        {filtered && (
          <div className="flex px-2 pb-1">
            <OrgFilter
              menu={filterAsMenu}
              orgs={[...orgs.values()].sort((x, y) =>
                x.name.localeCompare(y.name),
              )}
              total={total}
              only={only}
              choose={setChosen}
              unseen={hidden > 0 ? words.unread(hidden) : undefined}
              words={{
                label: words.orgFilter,
                all: words.orgAll,
                allShort: words.orgAllShort,
              }}
            />
          </div>
        )}
        {notices}
        {failure && (
          <p role="alert" className="px-2 py-1 text-xs text-danger">
            {failure}
          </p>
        )}
        {reading && <Rows label={words.reading ?? ""} />}
        {starred.length > 0 && (
          <>
            <p className="px-2 py-1 text-caption text-muted-foreground">
              {words.favorites}
            </p>
            {list(words.favorites ?? "", starred)}
            {others.length > 0 && (
              <div aria-hidden className="mx-2 my-1 border-t" />
            )}
          </>
        )}
        {list(archive ? words.archived : words.chats, others)}
        {only && !archive && shown.length === 0 && orgNone && (
          <p role="note" className="px-2 py-1.5 text-sm text-muted-foreground">
            {orgNone}
          </p>
        )}
        {shown.length === 0 && more?.load && !more.pending && !more.failed && (
          <ReadOn more={more.load} />
        )}
        {more?.load && (
          <Button
            type="button"
            variant="ghost"
            className="justify-start px-2 text-muted-foreground max-md:h-11"
            disabled={more.pending}
            onClick={more.load}
          >
            {more.words.more}
          </Button>
        )}
        {more?.failed && (
          <p role="alert" className="px-2 text-sm text-muted-foreground">
            {more.words.failed}
          </p>
        )}
        {mayArchive && (
          <div className="flex px-2 py-1">
            <ArchiveFilter
              label={words.archived}
              on={archive}
              toggle={() => {
                setInArchive(!archive);
                stopPicking();
              }}
            />
          </div>
        )}
        {/* After the rows, so picking moves none of them from under the
            next press. */}
        {picked && (
          <ChatSelectionBar
            count={marked.length}
            words={{
              count: words.picked,
              archive: words.archive,
              unarchive: words.unarchive,
              remove: words.remove,
              cancel: words.cancel,
            }}
            archived={archive}
            archive={() => archiveThese(marked)}
            remove={() => remove(marked)}
            cancel={stopPicking}
          />
        )}
      </nav>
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
          maxLength={CHAT_NAME}
          save={(name) => port.rename(naming, name)}
          close={() => setNaming(undefined)}
        />
      )}
      {removing && (
        <DeleteChatDialog
          words={{
            title:
              going === 1
                ? words.deleteTitle(removing[0].name)
                : words.deleteTitleMany(going),
            deleted:
              going === 1 ? words.deletedTitle : words.deletedTitleMany(going),
            line: port.removeLine(removing),
            action: words.remove,
            working: words.deleting,
            cancel: words.cancel,
            done: words.ok,
          }}
          confirm={async () => {
            const came = await port.remove(removing, shown);
            stopPicking();
            // Confirming again goes on with what did not go.
            if (came.left.length > 0) setRemoving(came.left);
            return came.failure || came.note
              ? { failure: came.failure, note: came.note }
              : undefined;
          }}
          close={() => setRemoving(undefined)}
        />
      )}
    </>
  );
}

/** The row of a chat nothing is done to from here. */
function FixedRow({ children }: ComponentProps<typeof ManagedChatRow>) {
  return <li className="group/chat relative">{children}</li>;
}

/**
 * Reads the next page where those read hold nothing to list, as when
 * every chat of the first page is archived.
 */
function ReadOn({ more }: { more: () => void }) {
  const read = useRef(more);
  useEffect(() => read.current(), []);
  return null;
}

/**
 * Whose a chat is: the organization's mark, then its name with the first
 * team and how many more. A chat of no organization is the person's own.
 */
export function ChatWhose({
  org,
  you,
  line,
}: {
  org?: { id: string; name: string };
  // What stands for the person themselves, where org is none.
  you?: string;
  line: string;
}) {
  return (
    <>
      {org ? (
        <OrgMark org={org} />
      ) : (
        <span
          aria-hidden
          className="flex aspect-square min-w-3.5 shrink-0 items-center justify-center rounded-sm px-0.5 bg-foreground/22 text-badge font-semibold text-foreground"
        >
          {[...(you ?? "")][0]}
        </span>
      )}
      <span className="truncate">{line}</span>
    </>
  );
}
