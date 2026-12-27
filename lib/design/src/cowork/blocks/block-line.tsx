import { FileTextIcon, LightbulbIcon, LockIcon } from "lucide-react";
import {
  createContext,
  type KeyboardEvent,
  type MouseEvent,
  type ReactNode,
  useContext,
} from "react";

import { cn } from "../../lib/class-names";
import { BotBlock, type BotBlockActions } from "../bot/bot-block";
import { plain } from "../editor/blocks";
import { safeHref } from "../editor/caret";
import { Editable } from "../editor/editable";
import { pageOf } from "../editor/inline";
import { useEnv, useName } from "../env/env";
import { FileCard, FileLine } from "../files/file-line";
import type { FileAbout } from "../files/port";
import { Canvas } from "../media/media";
import type { Block } from "../port/model";
import type { BlocksActions } from "./blocks";
import { STYLE } from "./kinds";

// The pages inside the page, as the page that draws the lines shows
// them at the line that places them.
export const CollectionContext = createContext<ReactNode>(null);

// Who wrote a line, shown faintly beside it on hover where it was not
// the person reading.
export function AuthorMark({ by }: { by: string }) {
  const name = useName();
  const { viewer, people } = useEnv();
  if (by === viewer || !people.some((p) => p.id === by)) return null;
  return (
    <span className="pointer-events-none absolute top-1.5 -right-20 w-16 truncate text-xs text-muted-foreground/0 transition-colors duration-150 group-hover/row:text-muted-foreground">
      {name(by)}
    </span>
  );
}

export function BlockLine({
  b,
  number,
  readOnly,
  setRef,
  onInput,
  onKey,
  onPasteLines,
  onPasteOwn,
  onPasteFiles,
  onRefuseFiles,
  patch,
  toggle,
  placeholder,
  alwaysHint,
  close,
  titleOf,
  shut,
  file,
  actions,
  botActions,
}: {
  // The file the page of a page line holds, where it holds one.
  file?: FileAbout;
  titleOf: (id: string) => string | undefined;
  // Whether a page line names a page the port says the person may not
  // read.
  shut: boolean;
  actions: BlocksActions;
  botActions: BotBlockActions;
  b: Block;
  number: number;
  readOnly: boolean;
  setRef: (el: HTMLDivElement | null) => void;
  onInput: (html: string) => void;
  onKey: (e: KeyboardEvent<HTMLDivElement>) => void;
  onPasteLines: (lines: string[]) => void;
  // Lines copied from a page: false where the clipboard holds none.
  onPasteOwn: (data: DataTransfer) => boolean;
  // Absent where a file cannot be kept: what else was pasted is.
  onPasteFiles?: (files: File[]) => void;
  onRefuseFiles?: () => void;
  patch: (change: Partial<Block>) => void;
  toggle: () => void;
  placeholder: string;
  alwaysHint: boolean;
  close: () => void;
}) {
  const { t, tasks, files, openExternal } = useEnv();
  const inside = useContext(CollectionContext);
  // Ctrl or Cmd keeps this page and opens another in a tab, where the
  // app has tabs to open.
  const inTab = (e: MouseEvent) => !openExternal && (e.ctrlKey || e.metaKey);
  if (b.type === "divider") return <hr className="my-3 border-border" />;
  if (b.type === "collection")
    return <div className="my-2 [&>section]:mt-0">{inside}</div>;
  if (b.type === "page") {
    if (file && files) return <FileLine file={file} port={files} preview />;
    if (shut && tasks)
      return (
        <p className="flex items-center gap-2 py-1 text-page text-muted-foreground">
          <LockIcon aria-hidden className="size-4 shrink-0" />
          {tasks.t("task.shut")}
        </p>
      );
    const target = b.ref ? titleOf(b.ref) : undefined;
    return (
      <button
        type="button"
        onClick={(e) => {
          // A page the app holds nothing of may be one of theirs still:
          // its tree leaves out those under a task.
          if (!b.ref || (target === undefined && !tasks)) return;
          // Ctrl or Cmd keeps this page and opens the link in a tab.
          if (inTab(e)) open(`#/p/${b.ref}`, "_blank");
          else actions.go(b.ref);
        }}
        className="flex w-full items-center gap-2 rounded py-1 text-left text-page underline decoration-border underline-offset-4 hover:bg-muted/60"
      >
        <FileTextIcon className="size-4 text-muted-foreground" />
        {target || t("untitled")}
      </button>
    );
  }
  if (b.type === "bot")
    return <BotBlock b={b} patch={patch} close={close} actions={botActions} />;
  if (b.type === "canvas")
    return (
      <Canvas
        strokes={b.strokes ?? []}
        readOnly={readOnly}
        set={(strokes) => patch({ strokes })}
      />
    );
  // A file line of an older body: a name, with nothing kept to draw or
  // take.
  if (b.type === "file")
    return (
      <FileCard
        name={b.file?.name ?? ""}
        said={b.file?.onPC ? t("file.onPC") : undefined}
      />
    );
  if (b.type === "table" && b.rows?.length) {
    const [head, ...rows] = b.rows;
    return (
      <div className="my-2 overflow-x-auto rounded-lg border border-border">
        <table className="w-full border-collapse text-left text-sm">
          <thead>
            <tr className="bg-muted/50">
              {head.map((c, i) => (
                <th key={i} className="px-3 py-1.5 font-semibold">
                  {c}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((r, i) => (
              <tr key={i} className="border-t border-border">
                {r.map((c, j) => (
                  <td key={j} className="px-3 py-1.5">
                    {c}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    );
  }
  // A link in a line opens on a click, and in a tab on Ctrl+click; the
  // words of a link are changed from the keyboard.
  const follow = (e: MouseEvent) => {
    const a = (e.target as HTMLElement).closest("a");
    const href = a?.getAttribute("href");
    if (!href || !safeHref(href)) return;
    e.preventDefault();
    const page = pageOf(href);
    if (page && !inTab(e)) actions.go(page);
    else if (openExternal) openExternal(href);
    else open(href, "_blank", "noopener");
  };
  const text = (
    <Editable
      onClick={follow}
      ref={setRef}
      readOnly={readOnly}
      html={b.text}
      onChange={onInput}
      onKeyDown={onKey}
      onPasteLines={onPasteLines}
      onPasteOwn={onPasteOwn}
      onPasteFiles={onPasteFiles}
      onRefuseFiles={onRefuseFiles}
      placeholder={placeholder}
      label={t(`block.${b.type}` as "block.p")}
      className={cn(
        STYLE[b.type],
        b.type === "todo" && b.checked && "text-muted-foreground line-through",
        alwaysHint &&
          "data-[empty=true]:before:content-[attr(data-placeholder)]",
      )}
    />
  );
  switch (b.type) {
    case "bullet":
      return (
        <div className="flex gap-2">
          <span aria-hidden className="w-5 shrink-0 text-center leading-7">
            •
          </span>
          {text}
        </div>
      );
    case "number":
      return (
        <div className="flex gap-2">
          <span
            aria-hidden
            className="w-5 shrink-0 text-right leading-7 tabular-nums"
          >
            {number}.
          </span>
          {text}
        </div>
      );
    case "todo":
      return (
        <div className="flex gap-2">
          {/* As tall as one line of text (1.7em), so the box sits on
              the first line's middle; on touch, an invisible margin
              around it makes the target 44px without a taller line. */}
          <label
            data-touch-ok
            className="relative flex h-[1.7rem] w-6 shrink-0 cursor-pointer items-center justify-center self-start touch:after:absolute touch:after:-inset-x-2.5 touch:after:-inset-y-2.5 touch:after:content-['']"
          >
            <input
              type="checkbox"
              tabIndex={-1}
              aria-keyshortcuts="Control+Enter"
              checked={!!b.checked}
              onChange={toggle}
              disabled={readOnly}
              aria-label={plain(b.text) || t("block.todo")}
              className="size-4 accent-brand"
            />
          </label>
          {text}
        </div>
      );
    case "quote":
      return (
        <div className="flex border-l-[3px] border-foreground/70 pl-3">
          {text}
        </div>
      );
    case "note":
      return (
        <div className="my-1 flex gap-3 rounded-row bg-brand/10 px-4 py-3">
          <LightbulbIcon
            aria-hidden
            className="mt-1 size-4.5 shrink-0 text-brand"
          />
          {text}
        </div>
      );
    default:
      return <div className="flex">{text}</div>;
  }
}
