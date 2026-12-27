import {
  FolderIcon,
  CalendarIcon,
  FileTextIcon,
  MessagesSquareIcon,
  PaperclipIcon,
  PenToolIcon,
  SquareCheckBigIcon,
  type LucideIcon,
} from "lucide-react";
import { Button } from "@garam/design/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@garam/design/ui/dialog";
import { Input } from "@garam/design/ui/input";
import { useState } from "react";

import { MAX_DEPTH, NodeType } from "../core/coworkCore";
import { useT } from "../i18n";
import type { Word } from "../messages.en";

// The types a new node may be, in the order the picker lists them.
export const TYPES = [
  NodeType.NodeDrawer,
  NodeType.NodePage,
  NodeType.NodeChatRoom,
  NodeType.NodeSchedule,
  NodeType.NodeTodo,
  NodeType.NodeFile,
  NodeType.NodeCanvas,
];

export const TYPE_ICONS: Record<NodeType, LucideIcon> = {
  [NodeType.$zero]: FileTextIcon,
  [NodeType.NodeDrawer]: FolderIcon,
  [NodeType.NodePage]: FileTextIcon,
  [NodeType.NodeChatRoom]: MessagesSquareIcon,
  [NodeType.NodeSchedule]: CalendarIcon,
  [NodeType.NodeTodo]: SquareCheckBigIcon,
  [NodeType.NodeFile]: PaperclipIcon,
  [NodeType.NodeCanvas]: PenToolIcon,
};

// The icon of a page's kind; one of no kind known here is a page's.
export const kindIcon = (kind: string | undefined): LucideIcon =>
  TYPE_ICONS[kind as NodeType] ?? FileTextIcon;

export const typeWord = (type: NodeType) => `cowork.type.${type}` as Word;
const aboutWord = (type: NodeType) => `cowork.about.${type}` as Word;

// The + of a drawer: the new node's name and its type, the drawer's
// default chosen, in one step. A drawer is not offered where it would
// nest deeper than drawers may.
export function TypePicker({
  into,
  depth,
  defaultType,
  chosen = defaultType,
  create,
  close,
}: {
  // The name of the drawer the node goes into.
  into: string;
  // The depth the new node would stand at.
  depth: number;
  defaultType: NodeType;
  // The type chosen at first, where it is not the drawer's default.
  chosen?: NodeType;
  create: (type: NodeType, name: string) => Promise<void>;
  close: () => void;
}) {
  const t = useT();
  const tooDeep = (one: NodeType) =>
    one === NodeType.NodeDrawer && depth > MAX_DEPTH;
  const [type, setType] = useState(
    tooDeep(chosen) ? NodeType.NodePage : chosen,
  );
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent className="max-w-md gap-3">
        <DialogTitle>{t("cowork.addTo", { name: into })}</DialogTitle>
        <DialogDescription className="sr-only">
          {t("cowork.addTo", { name: into })}
        </DialogDescription>
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            if (!name.trim()) return;
            setBusy(true);
            create(type, name.trim()).finally(() => setBusy(false));
          }}
        >
          <label className="flex flex-col gap-1 text-sm">
            {t("cowork.name")}
            <Input
              autoFocus
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          <fieldset className="flex flex-col gap-1">
            <legend className="sr-only">{t("cowork.type")}</legend>
            {TYPES.map((one) => {
              const Icon = TYPE_ICONS[one];
              return (
                <label
                  key={one}
                  title={
                    tooDeep(one)
                      ? t("cowork.tooDeep", { max: MAX_DEPTH })
                      : undefined
                  }
                  className="flex items-center gap-3 rounded-lg p-2 hover:bg-muted has-checked:bg-muted has-focus-visible:outline-2 has-focus-visible:outline-ring has-disabled:opacity-50"
                >
                  <input
                    type="radio"
                    name="type"
                    checked={type === one}
                    disabled={tooDeep(one)}
                    onChange={() => setType(one)}
                    className="sr-only"
                  />
                  <span className="flex size-8 shrink-0 items-center justify-center rounded-md bg-muted">
                    <Icon aria-hidden className="size-4" />
                  </span>
                  <span className="flex min-w-0 flex-1 flex-col">
                    <span className="text-sm font-semibold">
                      {t(typeWord(one))}
                    </span>
                    <span className="text-xs text-muted-foreground">
                      {t(aboutWord(one))}
                    </span>
                  </span>
                  {one === defaultType && (
                    <span className="rounded-full border border-primary px-2 text-xs font-semibold text-primary">
                      {t("cowork.drawerDefault")}
                    </span>
                  )}
                </label>
              );
            })}
          </fieldset>
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={close}>
              {t("cowork.cancel")}
            </Button>
            <Button type="submit" disabled={busy || !name.trim()}>
              {t("cowork.create")}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

// A node's new name: a rename is a move within its drawer.
export function RenameDialog({
  name,
  rename,
  close,
}: {
  name: string;
  rename: (name: string) => Promise<void>;
  close: () => void;
}) {
  const t = useT();
  const [value, setValue] = useState(name);
  const [busy, setBusy] = useState(false);
  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent className="max-w-md gap-3">
        <DialogTitle>{t("cowork.renameTitle", { name })}</DialogTitle>
        <DialogDescription className="sr-only">
          {t("cowork.renameTitle", { name })}
        </DialogDescription>
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            if (!value.trim()) return;
            setBusy(true);
            rename(value.trim()).finally(() => setBusy(false));
          }}
        >
          <label className="flex flex-col gap-1 text-sm">
            {t("cowork.name")}
            <Input
              autoFocus
              value={value}
              onChange={(e) => setValue(e.target.value)}
            />
          </label>
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={close}>
              {t("cowork.cancel")}
            </Button>
            <Button
              type="submit"
              disabled={busy || !value.trim() || value.trim() === name}
            >
              {t("cowork.save")}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
