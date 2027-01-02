"use client";

import {
  FileTextIcon,
  FolderIcon,
  PlusIcon,
  SquareCheckIcon,
  UploadIcon,
} from "lucide-react";
import { useRef, useState } from "react";

import { cn } from "../../lib/class-names";
import { Button } from "../../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "../../ui/dropdown-menu";

/** A place something new is made in. */
export interface NewPlace {
  id: string;
  name: string;
  /** Who sees what is made there. */
  seen: string;
}

export interface NewWords {
  make: string;
  place: string;
  document: string;
  folder: string;
  upload: string;
  task: string;
}

/**
 * The one button that makes something in Cowork. Where there are two
 * places it asks which first, and starts on the first of them each time:
 * a mistake then shows to fewer people, not more.
 */
export function NewMenu({
  words,
  places,
  onDocument,
  onFolder,
  onUpload,
  onTask,
}: {
  words: NewWords;
  /** The person's own first. */
  places: readonly NewPlace[];
  onDocument: (place: string) => void;
  /** Absent where the app keeps no folders. */
  onFolder?: (place: string) => void;
  /** Absent where the app keeps no files. */
  onUpload?: (place: string, files: File[]) => void;
  /** A task is seen by who is in it, whatever the place. */
  onTask?: () => void;
}) {
  const first = places[0]!.id;
  const [chosen, setChosen] = useState(first);
  const place = places.find((one) => one.id === chosen) ?? places[0]!;
  const chooser = useRef<HTMLInputElement>(null);
  return (
    <>
      <DropdownMenu onOpenChange={(open) => open && setChosen(first)}>
        <DropdownMenuTrigger asChild>
          <Button size="lg" className="px-3">
            <PlusIcon aria-hidden />
            {words.make}
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-64">
          {places.length > 1 && (
            <DropdownMenuRadioGroup
              aria-label={words.place}
              value={place.id}
              onValueChange={setChosen}
              className="flex gap-1 rounded-lg bg-muted p-1"
            >
              {places.map((one) => (
                <DropdownMenuRadioItem
                  key={one.id}
                  value={one.id}
                  // Choosing a place leaves the menu open.
                  onSelect={(e) => e.preventDefault()}
                  className={cn(
                    "min-w-0 flex-1 justify-center px-2 [&>span:first-child]:hidden",
                    one.id === place.id && "bg-background shadow-xs",
                  )}
                >
                  <span className="truncate">{one.name}</span>
                </DropdownMenuRadioItem>
              ))}
            </DropdownMenuRadioGroup>
          )}
          <DropdownMenuLabel className="text-xs font-normal text-muted-foreground">
            {place.seen}
          </DropdownMenuLabel>
          <DropdownMenuItem onSelect={() => onDocument(place.id)}>
            <FileTextIcon aria-hidden />
            {words.document}
          </DropdownMenuItem>
          {onFolder && (
            <DropdownMenuItem onSelect={() => onFolder(place.id)}>
              <FolderIcon aria-hidden />
              {words.folder}
            </DropdownMenuItem>
          )}
          {onUpload && (
            <DropdownMenuItem onSelect={() => chooser.current?.click()}>
              <UploadIcon aria-hidden />
              {words.upload}
            </DropdownMenuItem>
          )}
          {onTask && (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuItem onSelect={onTask}>
                <SquareCheckIcon aria-hidden />
                {words.task}
              </DropdownMenuItem>
            </>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
      {onUpload && (
        <input
          ref={chooser}
          type="file"
          multiple
          hidden
          onChange={(e) => {
            const files = [...(e.target.files ?? [])];
            e.target.value = "";
            if (files.length) onUpload(place.id, files);
          }}
        />
      )}
    </>
  );
}
