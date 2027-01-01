import {
  ArchiveIcon,
  ArchiveRestoreIcon,
  CheckIcon,
  CheckSquareIcon,
  EllipsisIcon,
  PencilIcon,
  StarIcon,
  Trash2Icon,
  XIcon,
} from "lucide-react";
import {
  type PointerEvent,
  type ReactNode,
  useEffect,
  useRef,
  useState,
} from "react";

import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "../ui/alert-dialog";
import { Button } from "../ui/button";
import { Dialog, DialogContent, DialogTitle } from "../ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { Input } from "../ui/input";

// How long a finger rests on a row before its menu opens, and how far
// it may move meanwhile.
const HOLD_MS = 500;
const HOLD_SLACK = 8;

/**
 * One row of a chat list with what manages its chat: the menu that ⋯, a
 * right click and a held finger all open, and while chats are being
 * picked, the row's mark. The app draws the row itself.
 */
export function ManagedChatRow({
  name,
  words,
  archived = false,
  selection,
  rename,
  archive,
  remove,
  select,
  star,
  narrow = false,
  children,
}: {
  name: string;
  words: {
    more: (name: string) => string;
    rename: string;
    archive: string;
    unarchive: string;
    select: string;
    remove: string;
  };
  archived?: boolean;
  // Present while chats are being picked, where a click picks.
  selection?: { picked: boolean; toggle: () => void };
  rename: () => void;
  archive: () => void;
  // Left out where the chat is one that is not deleted.
  remove?: () => void;
  // Starts picking, with this chat picked; left out where chats are not
  // picked.
  select?: () => void;
  // Stars the chat or takes its star off; left out where stars are not
  // kept.
  star?: { label: string; toggle: () => void; on: boolean };
  // A menu no wider than its few items, for a row inside another.
  narrow?: boolean;
  children: ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const hold = useRef<{ timer: number; x: number; y: number }>(undefined);
  // The press that opened the menu ends in a click, which is not the
  // row's.
  const held = useRef(false);
  const release = () => {
    if (hold.current) window.clearTimeout(hold.current.timer);
    hold.current = undefined;
  };
  useEffect(() => release, []);
  const press = (event: PointerEvent) => {
    held.current = false;
    release();
    if (event.pointerType === "mouse" || selection) return;
    hold.current = {
      x: event.clientX,
      y: event.clientY,
      timer: window.setTimeout(() => {
        held.current = true;
        setOpen(true);
      }, HOLD_MS),
    };
  };
  if (selection) {
    // A picked chat takes a tint of its own, which the open one's
    // background gives way to, so the two are told apart.
    return (
      <li className="relative rounded-md hover:bg-sidebar-accent/60 has-[[aria-checked=true]]:bg-primary/10 has-[[aria-checked=true]]:**:aria-[current]:bg-transparent">
        {/* The row gives the box 8px before its face. */}
        <div inert className="pl-2">
          {children}
        </div>
        <button
          type="button"
          role="checkbox"
          aria-checked={selection.picked}
          aria-label={name}
          onClick={selection.toggle}
          className="absolute inset-0 flex items-center rounded-md pl-1 outline-none focus-visible:ring-2 focus-visible:ring-sidebar-ring"
        >
          <span
            aria-hidden
            className={`flex size-4 items-center justify-center rounded-sm border ${selection.picked ? "border-primary bg-primary text-primary-foreground" : "border-input bg-background"}`}
          >
            {selection.picked && <CheckIcon className="size-3" />}
          </span>
        </button>
      </li>
    );
  }
  return (
    <li
      className="group/chat relative [-webkit-touch-callout:none] touch:select-none"
      onContextMenu={(event) => {
        event.preventDefault();
        release();
        setOpen(true);
      }}
      onPointerDown={press}
      onPointerUp={release}
      onPointerCancel={release}
      onPointerMove={(event) => {
        const at = hold.current;
        if (
          at &&
          Math.hypot(event.clientX - at.x, event.clientY - at.y) > HOLD_SLACK
        )
          release();
      }}
      onClickCapture={(event) => {
        const picks = event.metaKey || event.ctrlKey;
        if (!held.current && !picks) return;
        event.preventDefault();
        event.stopPropagation();
        if (picks) select?.();
        held.current = false;
      }}
    >
      {children}
      <DropdownMenu open={open} onOpenChange={setOpen} modal={false}>
        <DropdownMenuTrigger asChild>
          <button
            type="button"
            aria-label={words.more(name)}
            className="absolute top-1/2 right-1 flex size-7 -translate-y-1/2 items-center justify-center rounded-md bg-sidebar-accent text-muted-foreground opacity-0 outline-none group-hover/chat:opacity-100 hover:text-foreground focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-sidebar-ring data-[state=open]:opacity-100 touch:pointer-events-none touch:opacity-0!"
          >
            <EllipsisIcon aria-hidden className="size-4" />
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className={narrow ? "w-37.5" : "w-44"}>
          {star && (
            <DropdownMenuItem onSelect={star.toggle}>
              <StarIcon
                aria-hidden
                className={star.on ? "fill-current text-primary" : ""}
              />
              {star.label}
            </DropdownMenuItem>
          )}
          <DropdownMenuItem onSelect={rename}>
            <PencilIcon aria-hidden />
            {words.rename}
          </DropdownMenuItem>
          <DropdownMenuItem onSelect={archive}>
            {archived ? (
              <ArchiveRestoreIcon aria-hidden />
            ) : (
              <ArchiveIcon aria-hidden />
            )}
            {archived ? words.unarchive : words.archive}
          </DropdownMenuItem>
          {select && (
            <DropdownMenuItem onSelect={select}>
              <CheckSquareIcon aria-hidden />
              {words.select}
            </DropdownMenuItem>
          )}
          {remove && (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuItem variant="destructive" onSelect={remove}>
                <Trash2Icon aria-hidden />
                {words.remove}
              </DropdownMenuItem>
            </>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
    </li>
  );
}

/** The one filter that opens the archive, and closes it again. */
export function ArchiveFilter({
  label,
  on,
  toggle,
}: {
  label: string;
  on: boolean;
  toggle: () => void;
}) {
  return (
    <Button
      type="button"
      size="sm"
      variant={on ? "secondary" : "ghost"}
      aria-pressed={on}
      onClick={toggle}
      className="rounded-full text-muted-foreground aria-pressed:text-foreground max-md:h-11"
    >
      <ArchiveIcon aria-hidden />
      {label}
    </Button>
  );
}

/**
 * What is done with the chats picked, held at the foot of their list.
 * It is one line whatever the count and the language, so its actions
 * are icons, which a narrow sidebar has room for.
 */
export function ChatSelectionBar({
  count,
  words,
  archived = false,
  archive,
  remove,
  cancel,
}: {
  count: number;
  words: {
    count: (count: number) => string;
    archive: string;
    unarchive: string;
    remove: string;
    cancel: string;
  };
  // The chats picked from are the archive's.
  archived?: boolean;
  archive: () => void;
  remove: () => void;
  cancel: () => void;
}) {
  return (
    <div className="sticky bottom-0 z-20 bg-sidebar px-1 py-1">
      <div className="flex h-11 items-center gap-1 rounded-xl border bg-muted pr-1 pl-3 max-md:h-13">
        <span role="status" className="mr-auto truncate text-sm font-semibold">
          {words.count(count)}
        </span>
        <Button
          type="button"
          size="icon-sm"
          variant="outline"
          aria-label={archived ? words.unarchive : words.archive}
          title={archived ? words.unarchive : words.archive}
          disabled={count === 0}
          onClick={archive}
          className="max-md:size-11"
        >
          {archived ? (
            <ArchiveRestoreIcon aria-hidden />
          ) : (
            <ArchiveIcon aria-hidden />
          )}
        </Button>
        <Button
          type="button"
          size="icon-sm"
          variant="outline"
          aria-label={words.remove}
          title={words.remove}
          disabled={count === 0}
          onClick={remove}
          className="text-destructive max-md:size-11"
        >
          <Trash2Icon aria-hidden />
        </Button>
        <Button
          type="button"
          size="icon-sm"
          variant="outline"
          aria-label={words.cancel}
          title={words.cancel}
          onClick={cancel}
          className="max-md:size-11"
        >
          <XIcon aria-hidden />
        </Button>
      </div>
    </div>
  );
}

/**
 * Gives a chat the person's own name for it; an empty one takes the
 * name away. save answers what to say where it failed.
 */
export function RenameChatDialog({
  words,
  name,
  placeholder,
  maxLength,
  save,
  close,
}: {
  words: { title: string; field: string; save: string; cancel: string };
  name: string;
  // The name the chat has with none of the person's own.
  placeholder: string;
  maxLength: number;
  save: (name: string) => Promise<string | void>;
  close: () => void;
}) {
  const [typed, setTyped] = useState(name);
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  return (
    <Dialog open onOpenChange={(open) => !open && !working && close()}>
      <DialogContent
        aria-describedby={undefined}
        // An Escape that cancels an input method's composition is the
        // input method's.
        onEscapeKeyDown={(event) => {
          if (event.isComposing || event.keyCode === 229)
            event.preventDefault();
        }}
      >
        <DialogTitle>{words.title}</DialogTitle>
        <form
          className="flex flex-col gap-3"
          onSubmit={(event) => {
            event.preventDefault();
            setWorking(true);
            setFailure(undefined);
            void save(typed.trim()).then((failed) => {
              if (!failed) return close();
              setFailure(failed);
              setWorking(false);
            });
          }}
        >
          <Input
            autoFocus
            aria-label={words.field}
            value={typed}
            placeholder={placeholder}
            maxLength={maxLength}
            onChange={(event) => setTyped(event.target.value)}
          />
          {failure && (
            <p role="alert" className="text-xs text-danger">
              {failure}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button
              type="button"
              variant="outline"
              disabled={working}
              onClick={close}
            >
              {words.cancel}
            </Button>
            <Button type="submit" disabled={working}>
              {words.save}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

/** How a confirmed deletion came out, where the dialog stays. */
export interface Deleted {
  // Why not everything went; confirming again goes on with the rest.
  failure?: string;
  // What stayed although a chat is gone, said beside a failure too, for
  // the chats that did go.
  note?: string;
}

/** Asks once before chats are deleted. */
export function DeleteChatDialog({
  words,
  confirm,
  close,
}: {
  words: {
    title: string;
    // What the question's title becomes once all of it went.
    deleted: string;
    line: string;
    action: string;
    working: string;
    cancel: string;
    done: string;
  };
  confirm: () => Promise<Deleted | void>;
  close: () => void;
}) {
  const [working, setWorking] = useState(false);
  const [came, setCame] = useState<Deleted>();
  // With a failure the question stands, to be confirmed again.
  const note = came?.failure ? undefined : came?.note;
  return (
    <AlertDialog open onOpenChange={(open) => !open && !working && close()}>
      <AlertDialogContent>
        <AlertDialogTitle>
          {note ? words.deleted : words.title}
        </AlertDialogTitle>
        <AlertDialogDescription>{note ?? words.line}</AlertDialogDescription>
        {came?.failure && came.note && <p className="text-sm">{came.note}</p>}
        {came?.failure && (
          <p role="alert" className="text-xs text-danger">
            {came.failure}
          </p>
        )}
        <div className="flex justify-end gap-2">
          {note ? (
            <Button onClick={close}>{words.done}</Button>
          ) : (
            <>
              <AlertDialogCancel disabled={working}>
                {words.cancel}
              </AlertDialogCancel>
              <Button
                variant="destructive"
                disabled={working}
                onClick={() => {
                  setWorking(true);
                  setCame(undefined);
                  void confirm().then((answer) => {
                    if (!answer?.failure && !answer?.note) return close();
                    setCame(answer);
                    setWorking(false);
                  });
                }}
              >
                {working ? words.working : words.action}
              </Button>
            </>
          )}
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}

/** Says what stayed of a chat deleted along with something else. */
export function KeptDialog({
  title,
  note,
  done,
  close,
}: {
  title: string;
  note: string;
  done: string;
  close: () => void;
}) {
  return (
    <AlertDialog open onOpenChange={(open) => !open && close()}>
      <AlertDialogContent>
        <AlertDialogTitle>{title}</AlertDialogTitle>
        <AlertDialogDescription>{note}</AlertDialogDescription>
        <div className="flex justify-end">
          <Button onClick={close}>{done}</Button>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}
