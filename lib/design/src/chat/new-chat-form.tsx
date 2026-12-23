import { SearchIcon, XIcon } from "lucide-react";
import { type ReactNode, type Ref, useState } from "react";

import { Button } from "../ui/button";
import { DialogTitle } from "../ui/dialog";
import { Input } from "../ui/input";

export interface NewChatBot {
  id: string;
  name: string;
  // What stands at the row's end, such as where the bot runs.
  detail?: string;
  // What the search matches beside the name, where that is more than the
  // row's end says.
  find?: string;
}

/**
 * What a new chat's dialog holds: the bots found by name or place, one
 * of them chosen. The app draws the dialog around it and says what
 * starting and leaving do.
 */
export function NewChatForm({
  bots,
  words,
  nobody,
  mark,
  searchRef,
  autoFocus,
  start,
  cancel,
}: {
  bots: readonly NewChatBot[];
  words: {
    title: string;
    to: string;
    search: string;
    unpick: (name: string) => string;
    noMatch: string;
    // What the list is called to a screen reader.
    list: string;
    cancel: string;
    start: string;
  };
  // What is said in place of the search where there is no bot at all.
  nobody?: string;
  mark: (bot: NewChatBot) => ReactNode;
  searchRef?: Ref<HTMLInputElement>;
  autoFocus?: boolean;
  start: (id: string) => void;
  cancel: () => void;
}) {
  const [query, setQuery] = useState("");
  const [picked, setPicked] = useState<string>();
  const found = bots.filter((one) =>
    `${one.name} ${one.find ?? one.detail ?? ""}`
      .toLowerCase()
      .includes(query.trim().toLowerCase()),
  );
  // One the search hides is not chosen, so Enter starts nothing unseen.
  const chosen = found.find((one) => one.id === picked);
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        if (chosen) start(chosen.id);
      }}
      className="flex min-w-0 flex-col"
    >
      <DialogTitle className="pt-4 pr-12 pl-5 text-lg font-name">
        {words.title}
      </DialogTitle>
      <div className="flex min-w-0 flex-col gap-3.5 px-5 pt-3.5 pb-1">
        {nobody !== undefined && bots.length === 0 ? (
          <p className="text-sm text-muted-foreground">{nobody}</p>
        ) : (
          <>
            <label className="flex flex-col gap-1.5 text-xs font-medium">
              {words.to}
              <span className="relative">
                <SearchIcon
                  aria-hidden
                  className="pointer-events-none absolute top-1/2 left-2.5 size-3.75 -translate-y-1/2 text-muted-foreground"
                />
                <Input
                  ref={searchRef}
                  autoFocus={autoFocus}
                  placeholder={words.search}
                  className="h-9 pl-8 font-normal max-md:h-11"
                  value={query}
                  onChange={(event) => setQuery(event.target.value)}
                />
              </span>
            </label>
            {chosen && (
              <button
                type="button"
                onClick={() => setPicked(undefined)}
                aria-label={words.unpick(chosen.name)}
                className="flex h-7 max-w-full items-center gap-1.5 self-start rounded-full border px-2.5 text-xs max-md:h-11 touch:h-11"
              >
                <span className="truncate">{chosen.name}</span>
                <XIcon aria-hidden className="size-3 shrink-0" />
              </button>
            )}
            {found.length === 0 && (
              <p className="px-2 py-1.5 text-sm text-muted-foreground">
                {words.noMatch}
              </p>
            )}
            <fieldset className="max-h-72 min-w-0 overflow-y-auto rounded-lg border p-1">
              <legend className="sr-only">{words.list}</legend>
              {found.map((one) => (
                <label
                  key={one.id}
                  className="flex h-10 cursor-pointer items-center gap-2.5 rounded-sm px-2 text-sm hover:bg-muted max-md:h-11 touch:h-11"
                >
                  <input
                    type="radio"
                    name="chat-with"
                    checked={one.id === picked}
                    onChange={() => setPicked(one.id)}
                    className="size-4 shrink-0 accent-primary"
                  />
                  {mark(one)}
                  <span className="min-w-0 flex-1 truncate">{one.name}</span>
                  {one.detail && (
                    <span className="max-w-40 shrink-0 truncate text-xs text-muted-foreground">
                      {one.detail}
                    </span>
                  )}
                </label>
              ))}
            </fieldset>
          </>
        )}
      </div>
      <div className="flex justify-end gap-2 px-5 pt-3.5 pb-4.5">
        <Button type="button" variant="outline" onClick={cancel}>
          {words.cancel}
        </Button>
        <Button type="submit" disabled={!chosen}>
          {words.start}
        </Button>
      </div>
    </form>
  );
}
