import { useName } from "@garam/design/cowork/env/env";
import type { MoreItem } from "@garam/design/cowork/page/more";
import type { usePage } from "@garam/design/cowork/page/use-page";
import { canEdit } from "@garam/design/cowork/tree/tree";

import type { CoworkNode, CoworkSpace, PageSharing } from "../core/coworkCore";
import { useT } from "../i18n";
import { AskDialog } from "./CoworkAsk";
import { askable, ExportDialog, PublishDialog, shareable } from "./CoworkShare";
import type { Port } from "./coworkPort";

export type PageDialog = "export" | "publish" | "ask";

// What the desktop adds to the page's menus.
export function pageMenu({
  cowork,
  node,
  sharing,
  kind,
  role,
  pinned,
  pin,
  setDialog,
  setAsked,
  t,
  botsHere,
}: {
  cowork: CoworkSpace;
  node: CoworkNode | undefined;
  sharing: PageSharing | undefined;
  kind: NonNullable<ReturnType<Port["stored"]>>["kind"] | undefined;
  role: ReturnType<typeof usePage>["role"];
  pinned: boolean;
  pin: (on: boolean) => void;
  setDialog: (dialog: PageDialog) => void;
  setAsked: (asked: string | undefined) => void;
  t: ReturnType<typeof useT>;
  // Whether there is a bot of this PC to ask.
  botsHere: boolean;
}) {
  const ask =
    node && askable(node) && botsHere && cowork.askBot
      ? () => {
          setAsked(undefined);
          setDialog("ask");
        }
      : undefined;
  const extra: MoreItem[] = [];
  // Listed in the Share dialog; see PageView.
  const sent: MoreItem[] = [];
  // A file and a canvas have no lines to send out as text.
  const worded = kind !== "file" && kind !== "canvas";
  if (node) {
    extra.push({
      id: "pin",
      label: pinned ? t("cowork.unpin") : t("cowork.pin"),
      key: "p",
      run: () => pin(!pinned),
    });
    if (worded)
      sent.push({
        id: "export",
        label: t("cowork.export"),
        key: "e",
        run: () => setDialog("export"),
      });
    if (cowork.publish && shareable(node) && sharing)
      sent.push({
        id: "publish",
        label: sharing.publicLink ? t("cowork.published") : t("cowork.publish"),
        key: "u",
        run: () => setDialog("publish"),
      });
    // A reader has no command menu to ask from, so the ⋯ holds it.
    if (ask && !canEdit(role))
      extra.push({ id: "ask", label: t("cowork.ask"), key: "a", run: ask });
  }
  return { ask, extra, sent, worded };
}

// The dialogs the page's menus open.
export function PageDialogs({
  cowork,
  node,
  sharing,
  dialog,
  close,
  shared,
  setAsked,
}: {
  cowork: CoworkSpace;
  node: CoworkNode | undefined;
  sharing: PageSharing | undefined;
  dialog: PageDialog | undefined;
  close: () => void;
  // Takes what publishing answered of the sharing.
  shared: (sharing: PageSharing | undefined) => void;
  setAsked: (asked: string) => void;
}) {
  const t = useT();
  const name = useName();
  return (
    <>
      {dialog === "export" && node && (
        <ExportDialog cowork={cowork} node={node} close={close} />
      )}
      {dialog === "publish" && node && sharing && cowork.publish && (
        <PublishDialog
          cowork={cowork}
          node={node}
          sharing={sharing}
          changed={shared}
          close={close}
        />
      )}
      {dialog === "ask" && node && (
        <AskDialog
          cowork={cowork}
          node={node}
          sent={(bot) =>
            setAsked(t("cowork.asked", { name: bot.name || name(bot.id) }))
          }
          close={close}
        />
      )}
    </>
  );
}
