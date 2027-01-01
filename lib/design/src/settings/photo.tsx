import {
  CameraIcon,
  ImageIcon,
  Trash2Icon,
  TriangleAlertIcon,
  XIcon,
} from "lucide-react";
import { type ComponentProps, useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";

import { useMedia } from "../hooks/use-media";
import { cn } from "../lib/class-names";
import { orgColor } from "../lib/org-color";
import { personInitials } from "../lib/person-initials";
import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { Sheet, SheetContent, SheetTitle } from "../ui/sheet";
import { useEnv } from "./env";
import { type Picture, PhotoCrop } from "./photo-crop";

export type ProfilePhotoPort = {
  // Where the person's picture is read from; absent while they have none.
  url?: string;
  // Takes the square the person framed; absent where the app takes no new
  // picture, and one that is there can still be taken away.
  save?: (square: Blob) => Promise<void>;
  remove: () => Promise<void>;
};

const TYPES = ["image/jpeg", "image/png", "image/webp"];
const LARGEST = 10 * 1024 * 1024;

// Reads a chosen file, turned the way it says it was taken. It rejects
// what cannot be opened here.
async function read(file: File): Promise<Picture> {
  if (!TYPES.includes(file.type) || file.size > LARGEST) {
    throw new Error("not a picture that can be opened");
  }
  const source = await createImageBitmap(file);
  return {
    source,
    width: source.width,
    height: source.height,
    url: URL.createObjectURL(file),
  };
}

// The person's mark, which is where their picture is set where the app
// keeps one, and the notice of what went wrong with it.
export function ProfilePhoto({
  name,
  photo,
  notice,
}: {
  name: string;
  photo?: ProfilePhotoPort;
  // Where the notice is drawn, which is apart from the mark.
  notice: HTMLElement | null;
}) {
  const { t } = useEnv();
  const phone = useMedia("(max-width: 767px)");
  const input = useRef<HTMLInputElement>(null);
  const [picture, setPicture] = useState<Picture>();
  const [failed, setFailed] = useState<"open" | "remove">();
  // The picture being taken away, which is not shown meanwhile.
  const [removed, setRemoved] = useState<string>();
  const [sheet, setSheet] = useState(false);
  const url = photo?.url === removed ? undefined : photo?.url;

  useEffect(
    () => () => {
      if (!picture) return;
      URL.revokeObjectURL(picture.url);
      picture.source.close();
    },
    [picture],
  );

  const pick = () => input.current?.click();

  async function chosen(file: File) {
    setFailed(undefined);
    try {
      setPicture(await read(file));
    } catch {
      setPicture(undefined);
      setFailed("open");
    }
  }

  function remove() {
    if (!photo) return;
    setSheet(false);
    setFailed(undefined);
    setRemoved(photo.url);
    photo.remove().catch(() => {
      setRemoved(undefined);
      setFailed("remove");
    });
  }

  const mark = url ? (
    <img
      alt=""
      src={url}
      className="size-22 rounded-full object-cover max-md:size-17"
    />
  ) : (
    <span
      aria-hidden
      className={cn(
        "grid size-22 place-items-center rounded-full text-2xl font-semibold max-md:size-17 max-md:text-xl",
        orgColor(name),
      )}
    >
      {personInitials(name)}
    </span>
  );
  if (!photo || (!url && !photo.save)) {
    return <span className="shrink-0">{mark}</span>;
  }
  const save = photo.save;

  const button = (props: ComponentProps<"button">) => (
    <button
      type="button"
      aria-label={t("prefs.photo")}
      className="relative shrink-0 rounded-full outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
      {...props}
    >
      {mark}
      <span
        aria-hidden
        className="absolute -right-0.5 -bottom-0.5 grid size-8 place-items-center rounded-full border border-input bg-popover text-foreground"
      >
        {save ? (
          <CameraIcon className="size-4" />
        ) : (
          <Trash2Icon className="size-4" />
        )}
      </span>
    </button>
  );

  return (
    <>
      {!url ? (
        button({ onClick: pick })
      ) : phone ? (
        <>
          {button({ onClick: () => setSheet(true) })}
          <Sheet open={sheet} onOpenChange={setSheet}>
            <SheetContent
              side="bottom"
              showCloseButton={false}
              aria-describedby={undefined}
              className="gap-1 rounded-t-2xl p-3"
            >
              <SheetTitle className="sr-only">{t("prefs.photo")}</SheetTitle>
              {save && (
                <Button
                  variant="ghost"
                  className="h-13 justify-start gap-3.5 px-4 text-base"
                  onClick={() => {
                    setSheet(false);
                    pick();
                  }}
                >
                  <ImageIcon />
                  {t("prefs.photoChange")}
                </Button>
              )}
              <Button
                variant="ghost"
                className="h-13 justify-start gap-3.5 px-4 text-base text-danger"
                onClick={remove}
              >
                <Trash2Icon />
                {t("prefs.photoRemove")}
              </Button>
            </SheetContent>
          </Sheet>
        </>
      ) : (
        <DropdownMenu>
          <DropdownMenuTrigger asChild>{button({})}</DropdownMenuTrigger>
          <DropdownMenuContent className="w-46">
            {save && (
              <DropdownMenuItem className="h-9 gap-3 px-3" onSelect={pick}>
                <ImageIcon />
                {t("prefs.photoChange")}
              </DropdownMenuItem>
            )}
            <DropdownMenuItem
              variant="destructive"
              className="h-9 gap-3 px-3"
              onSelect={remove}
            >
              <Trash2Icon />
              {t("prefs.photoRemove")}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      )}
      {save && (
        <input
          ref={input}
          type="file"
          accept={TYPES.join(",")}
          className="hidden"
          data-testid="photo-file"
          onChange={(event) => {
            const file = event.target.files?.[0];
            // The same file can be chosen again.
            event.target.value = "";
            if (file) void chosen(file);
          }}
        />
      )}
      {failed &&
        notice &&
        createPortal(
          <div
            role="alert"
            className="mb-6 flex flex-wrap items-center gap-3 rounded-xl border border-danger/50 bg-danger/5 py-2 pr-4 pl-5 text-sm"
          >
            <TriangleAlertIcon className="size-4 shrink-0 text-danger" />
            <span className="min-w-0 flex-1 basis-48">
              {t(
                failed === "open"
                  ? "prefs.photoBad"
                  : "prefs.photoRemoveFailed",
              )}
            </span>
            {failed === "open" && (
              <Button variant="outline" className="h-8 px-3" onClick={pick}>
                {t("prefs.photoAgain")}
              </Button>
            )}
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t("prefs.cancel")}
              onClick={() => setFailed(undefined)}
            >
              <XIcon />
            </Button>
          </div>,
          notice,
        )}
      {picture && save && (
        <PhotoCrop
          // Another picture is framed afresh.
          key={picture.url}
          picture={picture}
          save={async (square) => {
            await save(square);
            setRemoved(undefined);
          }}
          pickAnother={pick}
          close={() => setPicture(undefined)}
        />
      )}
    </>
  );
}
