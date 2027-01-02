import { ChevronDownIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { useHeld, useHeldAct } from "../hooks/use-held";
import {
  chipClass,
  ChipRow,
  ComposeText,
  ComposeWindow,
} from "../components/compose-window";
import {
  Command,
  CommandItem,
  CommandLineInput,
  CommandList,
} from "../ui/command";
import { Popover, PopoverContent, PopoverTrigger } from "../ui/popover";
import { SpaceBadge } from "./badge";
import { useEnv } from "./env";
import { Face } from "./face";
import type { Space } from "./model";
import type { Composing, Reached, Recipient } from "./port";

const DRAFT = { org: "", screen: "arrivalsNewMessage" };

// How long typing a name rests before it is looked for.
const REST = 150;

interface Written {
  to?: Recipient;
  body: string;
  // What was last sent and under which ID, so that the same message
  // sent again arrives once.
  sent?: { said: string; requestId: string };
}

const keyOf = (one: Recipient) => `${one.org ?? ""}\n${one.id}`;

/**
 * The window a new message is written in, open while it is mounted. It
 * offers only whom a message reaches, and what was written stays until
 * it is sent or given up.
 */
export function NewMessage({
  compose,
  close,
}: {
  compose: Composing;
  close: () => void;
}) {
  const { t, why } = useEnv();
  const [all, setAll] = useState<Reached>();
  const [unread, setUnread] = useState<string>();
  const [written, write, drop] = useHeld<Written>(DRAFT, { body: "" });
  // Counts the messages given up, so that the send of one says nothing
  // on the next one's window.
  const [nth, setNth] = useHeld(
    { ...DRAFT, screen: "arrivalsNewMessageNth" },
    0,
  );
  const [{ busy, failure }, act] = useHeldAct({
    ...DRAFT,
    screen: "arrivalsNewMessageSend",
    id: String(nth),
  });

  // Read each time the window opens, as whom it reaches changes.
  useEffect(() => {
    let gone = false;
    const show = (read: Reached) => !gone && setAll(read);
    compose
      .recipients("", show)
      .then(show, (error: unknown) => !gone && setUnread(why(error)));
    return () => {
      gone = true;
    };
  }, [compose, why]);

  // One who is no longer reached is chosen no longer. Where not all
  // were read, the one chosen stands and the server decides.
  const read = all?.list.find(
    (one) => written.to && keyOf(one) === keyOf(written.to),
  );
  const to = read ?? (!all || all.partial ? written.to : undefined);
  // The organization is said where it tells the entries apart, and
  // where not all were read it may.
  const spaced =
    !all ||
    !!all.partial ||
    new Set(all.list.map((one) => one.space?.id)).size > 1 ||
    all.list.some((one) => one.space?.own);
  const ready = !!all && !!to && written.body.trim() !== "" && !busy;
  const send = () => {
    if (!ready) return;
    const { body } = written;
    const said = `${keyOf(to)}\n${body}`;
    const requestId =
      written.sent?.said === said
        ? written.sent.requestId
        : crypto.randomUUID();
    write((was) => ({ ...was, sent: { said, requestId } }));
    act(
      () =>
        compose.send(to, body, requestId).then(() => {
          // Only what still reads as it was sent goes: words written
          // since, or another message, stay.
          let same = false;
          write((was) => {
            same =
              was.sent?.requestId === requestId &&
              was.body === body &&
              !!was.to &&
              keyOf(was.to) === keyOf(to);
            return was;
          });
          if (!same) return;
          drop();
          close();
        }),
      why,
    );
  };

  const unreadLine = all?.failed
    ? why(all.failed)
    : all?.unread?.length
      ? t("arrivals.new.unread", { name: all.unread.join(", ") })
      : unread;

  return (
    <ComposeWindow
      label={t("arrivals.new")}
      close={close}
      cancel={{
        label: t("arrivals.new.cancel"),
        run: () => {
          if (busy) setNth((was) => was + 1);
          drop();
          close();
        },
      }}
      submit={{
        label: t("arrivals.new.send"),
        run: send,
        disabled: !ready,
        busy,
      }}
    >
      <ComposeText
        alone
        autoFocus
        value={written.body}
        aria-label={t("arrivals.new.text")}
        placeholder={t("arrivals.new.text")}
        onChange={(event) => {
          const body = event.target.value;
          write((was) => ({ ...was, body }));
        }}
        onKeyDown={(event) => {
          // An Enter that ends an input method's composition, as in
          // Korean, sends nothing. WebKit reports that one with
          // isComposing already false and this key code.
          if (
            event.key !== "Enter" ||
            event.shiftKey ||
            event.nativeEvent.isComposing ||
            event.keyCode === 229
          )
            return;
          event.preventDefault();
          send();
        }}
      />
      <ChipRow>
        <Picker
          compose={compose}
          all={all?.list}
          chosen={to}
          spaced={spaced}
          pick={(one) => write((was) => ({ ...was, to: one }))}
        />
      </ChipRow>
      {all?.list.length === 0 && !all.partial && (
        <p className="px-6 pb-3 text-sm text-muted-foreground">
          {t("arrivals.new.noOne")}
        </p>
      )}
      {(failure ?? unreadLine) && (
        <p role="alert" className="px-6 pb-3 text-sm text-danger">
          {failure ?? unreadLine}
        </p>
      )}
    </ComposeWindow>
  );
}

// A recipient's organization, as wide as its words, so that it ends
// where the row or the chip does.
function Of({ one, space }: { one: Recipient; space: Space }) {
  return (
    <span className="flex shrink-0 [&>span]:min-w-0">
      <SpaceBadge space={space} team={one.team} />
    </span>
  );
}

// The chip that says whom the message is to, and the list that finds
// them by name.
function Picker({
  compose,
  all,
  chosen,
  spaced,
  pick,
}: {
  compose: Composing;
  // Everyone reached, none while that is read.
  all?: readonly Recipient[];
  chosen?: Recipient;
  spaced: boolean;
  pick: (one: Recipient) => void;
}) {
  const { t, why } = useEnv();
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [found, setFound] = useState<{
    query: string;
    list: readonly Recipient[];
    // Why it could not be looked for.
    failed?: unknown;
  }>();
  const name = query.trim();

  useEffect(() => {
    if (!name) return;
    let gone = false;
    const timer = setTimeout(() => {
      const show = (read: Reached) =>
        !gone &&
        setFound({ query: name, list: read.list, failed: read.failed });
      compose
        .recipients(name, show)
        .then(
          show,
          (failed: unknown) =>
            !gone && setFound({ query: name, list: [], failed }),
        );
    }, REST);
    return () => {
      gone = true;
      clearTimeout(timer);
    };
  }, [compose, name]);

  // Until a name has been looked for, the last answer stays.
  const list = name ? (found?.list ?? all) : all;
  const answered = !!name && found?.query === name ? found : undefined;
  // Where it could not be looked for, no name is said to be missing.
  const failed = answered?.failed;
  const none = !!answered && !failed && answered.list.length === 0;

  return (
    <Popover
      modal
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (!next) {
          setQuery("");
          setFound(undefined);
        }
      }}
    >
      <PopoverTrigger
        // The name replaces the chip's words, so it says who is chosen.
        aria-label={
          chosen
            ? t("arrivals.new.toNamed", {
                name: [
                  chosen.name,
                  (spaced || chosen.team) && chosen.space?.name,
                  chosen.team,
                ]
                  .filter(Boolean)
                  .join(", "),
              })
            : t("arrivals.new.to")
        }
        className={`${chipClass(!!chosen)} flex items-center gap-2`}
      >
        {chosen ? (
          <>
            <Face sender={chosen} size={24} />
            {chosen.name}
            {(spaced || chosen.team) && chosen.space && (
              <Of one={chosen} space={chosen.space} />
            )}
          </>
        ) : (
          t("arrivals.new.to")
        )}
        <ChevronDownIcon aria-hidden className="size-4 opacity-50" />
      </PopoverTrigger>
      <PopoverContent
        align="start"
        sideOffset={8}
        className="w-75 p-0"
        // The Escape that ends a composed character closes nothing.
        onEscapeKeyDown={(event) => {
          if (event.isComposing || event.keyCode === 229)
            event.preventDefault();
        }}
      >
        <Command
          shouldFilter={false}
          label={t("arrivals.new.to")}
          className="p-0"
        >
          <CommandLineInput
            placeholder={t("arrivals.new.find")}
            value={query}
            onValueChange={setQuery}
          />
          {!!failed && (
            <p role="alert" className="px-3 pt-2 text-sm text-danger">
              {why(failed)}
            </p>
          )}
          {/* There before it has words, so that they are announced. */}
          <div role="status">
            {none && (
              <p className="px-3 py-2 text-sm text-muted-foreground">
                {t("arrivals.new.noName")}
              </p>
            )}
          </div>
          {/* Six rows of 38 pixels, and then it scrolls. */}
          <CommandList className="max-h-59 p-1">
            {!none &&
              list?.map((one) => (
                <CommandItem
                  key={keyOf(one)}
                  value={keyOf(one)}
                  // No tick: the badge stands at the row's end.
                  className="h-9.5 gap-2 [&>svg]:hidden"
                  onSelect={() => {
                    pick(one);
                    setOpen(false);
                    setQuery("");
                    setFound(undefined);
                  }}
                >
                  <Face sender={one} size={24} />
                  <span className="min-w-0 flex-1 truncate">{one.name}</span>
                  {(spaced || one.team) && one.space && (
                    <Of one={one} space={one.space} />
                  )}
                </CommandItem>
              ))}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}
