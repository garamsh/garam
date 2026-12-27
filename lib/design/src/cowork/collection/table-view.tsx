import { ArrowUpRightIcon, FileIcon, GripVerticalIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { cn } from "../../lib/class-names";
import { Editable } from "../editor/editable";
import {
  ago,
  Face,
  useDesign,
  useEnv,
  useName,
  usePerson,
  useT,
} from "../env/env";
import { reveal } from "../env/design";
import { AddProp } from "../props/add-prop";
import { PropName } from "../props/prop-name";
import { sizeOf } from "../files/size";
import { PropValue } from "../props/prop-value";
import { ValueText } from "../props/value-text";
import { ScrollRow } from "../page/scroll-row";
import type { Page } from "../port/model";
import type { CollectionActions, ViewProps } from "./actions";
import { lineClass, NewRow, useDropLine } from "./rows";
import { RowMenu } from "./row-menu";
import { useTitle } from "./use-title";

// The bot that last set one of a row's values, for the face at its end.
const botOf = (
  table: Page,
  row: Page,
  viewer: string,
  isBot: (id: string) => boolean,
) =>
  table.sheet
    .map((d) => row.valueBy[d.id])
    .find((by) => by && by !== viewer && isBot(by));

export function TableView({
  page,
  children,
  actions,
  readOnly,
  sorted,
  ends,
  fresh,
  done,
  create,
  drag,
  setDrag,
}: ViewProps) {
  const { t } = useT();
  const design = useDesign();
  const name = useName();
  const { viewer } = useEnv();
  const person = usePerson();
  const editor = (row: Page) =>
    botOf(page, row, viewer, (id) => !!person(id)?.bot);
  const { over, setOver, onOver } = useDropLine();
  const [colOver, setColOver] = useState<{ id: string; after: boolean } | null>(
    null,
  );
  const dropRow = () => {
    if (drag?.kind === "row" && over) {
      const at = children.findIndex((c) => c.id === over.id);
      const before = over.after ? (children[at + 1]?.id ?? null) : over.id;
      if (before !== drag.id) actions.movePage(drag.id, before);
    }
    setOver(null);
    setDrag(null);
  };
  const dropCol = () => {
    if (drag?.kind === "prop" && colOver) {
      const rest = page.sheet.filter((d) => d.id !== drag.id);
      const at = rest.findIndex((d) => d.id === colOver.id);
      const before = colOver.after ? rest[at + 1]?.id : colOver.id;
      const now = page.sheet[page.sheet.findIndex((d) => d.id === drag.id) + 1];
      if (at >= 0 && before !== now?.id)
        actions.moveProp(drag.id, before ?? null);
    }
    setColOver(null);
    setDrag(null);
  };
  // With no row the table is its heading, which a button would cover.
  return (
    <ScrollRow className="-mx-1 pb-2" buttons={children.length > 0}>
      <table className="w-full min-w-max border-collapse text-sm">
        <thead>
          <tr className="group/item border-b border-border/70 text-left">
            <th className="w-[30%] min-w-40 py-1 pr-2 font-normal text-muted-foreground">
              <span className="px-1.5">{t("title")}</span>
            </th>
            {page.sheet.map((d) => (
              <th
                key={d.id}
                draggable={!readOnly && !d.builtin}
                onDragStart={() => setDrag({ kind: "prop", id: d.id })}
                onDragOver={(e) => {
                  if (drag?.kind !== "prop") return;
                  // The built-in columns stand first, so nothing is
                  // dropped among them.
                  if (d.builtin) return setColOver(null);
                  e.preventDefault();
                  const box = e.currentTarget.getBoundingClientRect();
                  const after = e.clientX > box.left + box.width / 2;
                  if (colOver?.id !== d.id || colOver.after !== after)
                    setColOver({ id: d.id, after });
                }}
                onDrop={dropCol}
                className={cn(
                  "min-w-[8.5rem] py-1 pr-2 font-normal",
                  drag?.id === d.id && "opacity-40",
                  colOver?.id === d.id &&
                    (colOver.after
                      ? "shadow-[2px_0_0_0_var(--color-primary)]"
                      : "shadow-[-2px_0_0_0_var(--color-primary)]"),
                )}
              >
                {readOnly ? (
                  <span className="px-1.5 text-muted-foreground">{d.name}</span>
                ) : (
                  <PropName
                    def={d}
                    rename={(n) => actions.renameProp(d.id, n)}
                    remove={() => actions.removeProp(d.id)}
                  />
                )}
              </th>
            ))}
            {!readOnly && (
              <th className="w-24 py-1 font-normal">
                <AddProp add={(n, k) => void actions.addProp(n, k)} />
              </th>
            )}
          </tr>
        </thead>
        <tbody>
          {children.map((c) => (
            <tr
              key={c.id}
              onDragOver={(e) => drag?.kind === "row" && onOver(e, c.id)}
              onDrop={dropRow}
              className={cn(
                "group/row border-b border-border/50",
                drag?.id === c.id && "opacity-40",
                lineClass(over?.id === c.id, !!over?.after),
              )}
            >
              <td className="relative py-0.5 pr-2">
                {!readOnly && !sorted && (
                  <span
                    draggable
                    onDragStart={() => setDrag({ kind: "row", id: c.id })}
                    className={cn(
                      "absolute top-2 -left-5 cursor-grab text-muted-foreground",
                      reveal(design, "row"),
                    )}
                  >
                    <GripVerticalIcon className="size-4" />
                  </span>
                )}
                <div className="flex items-center gap-1 px-1.5">
                  {c.file && (
                    <FileIcon
                      aria-hidden
                      className="size-4 shrink-0 text-muted-foreground"
                    />
                  )}
                  <TitleCell
                    item={c}
                    readOnly={readOnly}
                    fresh={c.id === fresh}
                    done={done}
                    setTitle={actions.setTitle}
                  />
                  <button
                    type="button"
                    aria-label={t("open")}
                    title={t("open")}
                    onClick={() => actions.go(c.id)}
                    className={cn(
                      "flex size-6 shrink-0 items-center justify-center rounded text-muted-foreground hover:bg-muted touch:size-11",
                      reveal(design, "row"),
                    )}
                  >
                    <ArrowUpRightIcon className="size-3.5" />
                  </button>
                  {c.file && (
                    <span className="shrink-0 text-xs text-muted-foreground">
                      {sizeOf(c.file.size)}
                    </span>
                  )}
                  <RowMenu item={c} actions={actions} readOnly={readOnly} />
                </div>
              </td>
              {page.sheet.map((d) => (
                <td key={d.id} className="py-0.5 pr-2">
                  {readOnly ? (
                    <span className="px-1.5">
                      <ValueText def={d} value={c.values[d.id] ?? null} />
                    </span>
                  ) : (
                    <PropValue
                      def={d}
                      page={c}
                      quiet
                      set={(v) => actions.setValue(c.id, d.id, v)}
                      addOption={(n) => actions.addOption(d.id, n)}
                      handTo={(bot) => actions.handTo(c.id, bot)}
                    />
                  )}
                </td>
              ))}
              {!readOnly && (
                <td className="py-0.5">
                  {editor(c) && (
                    <span
                      title={t("botEdited", {
                        bot: name(editor(c)!),
                        when: ago(t, c.at),
                      })}
                      className="flex pl-1.5 opacity-60"
                    >
                      <Face id={editor(c)!} size={14} />
                    </span>
                  )}
                </td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
      {!readOnly && ends && <NewRow onClick={() => create()} />}
    </ScrollRow>
  );
}

// A title cell written in place, as a spreadsheet's is; the arrow
// beside it opens the page. A page just made is ready to be named.
function TitleCell({
  item,
  readOnly,
  fresh,
  done,
  setTitle,
}: {
  item: Page;
  readOnly: boolean;
  fresh: boolean;
  done: () => void;
  setTitle: CollectionActions["setTitle"];
}) {
  const { t } = useT();
  const draft = useTitle(item, setTitle);
  const cell = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (fresh) cell.current?.focus();
  }, [fresh]);
  return (
    <div
      className="contents"
      onBlur={() => {
        draft.leave();
        if (fresh) done();
      }}
    >
      <Editable
        plain
        ref={cell}
        readOnly={readOnly}
        html={draft.title}
        label={t("untitled")}
        placeholder={t("untitled")}
        onChange={draft.write}
        onKeyDown={(e) => {
          if (e.nativeEvent.isComposing || e.keyCode === 229) return;
          if (e.key === "Enter" || (fresh && e.key === "Escape")) {
            e.preventDefault();
            e.currentTarget.blur();
          }
        }}
        className="min-h-7 py-1 text-sm font-medium data-[empty=true]:before:content-[attr(data-placeholder)]"
      />
    </div>
  );
}
