import type { Made } from "@garam/design/chat/made";
import {
  ChatOverview,
  PanelBack,
  PanelFrame,
  PanelHead,
} from "@garam/design/chat/panel";
import { Button } from "@garam/design/ui/button";
import { useCallback, type ReactNode } from "react";

import { type CoworkCore, NodeType } from "./coworkCore";
import { HubAvatar } from "./HubAvatar";
import { useFormat, useT } from "./i18n";
import { Markdown } from "./Markdown";
import { sentWhen } from "./sentWhen";
import { useRead } from "./useRead";
import { usePanelKeys } from "./usePanelKeys";

// What the panel of a chat shows: what it says of the chat, the bot's
// settings, or a page the bot made.
export type PanelView =
  | { view: "chat" }
  | { view: "bot" }
  | { view: "page"; id: string; name: string; at: string };

// The panel beside a chat with a bot (ADR-0365). profile draws the
// bot's settings, which open in its place and go back to it.
export function ChatPanel({
  bot,
  view,
  show,
  close,
  made,
  profile,
  cowork,
  space,
  openCowork,
}: {
  bot: { id: string; name: string };
  view: PanelView;
  show: (view: PanelView) => void;
  close: () => void;
  made: readonly Made[];
  profile: (close: () => void) => ReactNode;
  // Where a page the bot made is read; absent, pages are only named.
  cowork?: CoworkCore;
  // The space of the chat's pages: the person's own is "".
  space: string;
  openCowork?: (space: string, page: string) => void;
}) {
  const t = useT();
  const format = useFormat();
  if (view.view === "bot") {
    return (
      <PanelBack.Provider
        value={{
          label: t("chatPanel.back"),
          back: () => show({ view: "chat" }),
        }}
      >
        {profile(close)}
      </PanelBack.Provider>
    );
  }
  return (
    <Panel close={close}>
      {view.view === "page" && cowork ? (
        <PanelBack.Provider
          value={{
            label: t("chatPanel.back"),
            back: () => show({ view: "chat" }),
          }}
        >
          <Page
            key={view.id}
            bot={bot}
            page={view}
            cowork={cowork}
            space={space}
            open={openCowork}
            close={close}
          />
        </PanelBack.Provider>
      ) : (
        <>
          <PanelHead
            title={t("chatPanel.title")}
            close={close}
            closeLabel={t("chatPanel.close")}
          />
          <ChatOverview
            labels={{
              made: t("chatPanel.made"),
              bot: t("chatPanel.bot"),
              settings: t("chatPanel.settings", { name: bot.name }),
            }}
            made={made}
            time={(at) => sentWhen(at, new Date(), format)}
            openPage={
              cowork
                ? (page) =>
                    show({
                      view: "page",
                      id: page.id,
                      name: page.name,
                      at: made.find(
                        (one) => one.kind === "page" && one.id === page.id,
                      )!.at,
                    })
                : undefined
            }
            bot={{
              face: <HubAvatar id={bot.id} size={28} />,
              open: () => show({ view: "bot" }),
            }}
          />
        </>
      )}
    </Panel>
  );
}

function Panel({
  close,
  children,
}: {
  close: () => void;
  children: ReactNode;
}) {
  const t = useT();
  const keys = usePanelKeys(close);
  return (
    <PanelFrame
      {...keys}
      tabIndex={-1}
      aria-label={t("chatPanel.title")}
      resizeLabel={t("chatPanel.resize")}
    >
      {children}
    </PanelFrame>
  );
}

function Page({
  bot,
  page,
  cowork,
  space,
  open,
  close,
}: {
  bot: { id: string; name: string };
  page: { id: string; name: string; at: string };
  cowork: CoworkCore;
  space: string;
  open?: (space: string, page: string) => void;
  close: () => void;
}) {
  const t = useT();
  const format = useFormat();
  const read = useCallback(
    () => cowork.coworkSpace(space).node(page.id),
    [cowork, space, page.id],
  );
  const node = useRead(read);
  const title = node.data?.name || page.name;
  return (
    <>
      <PanelHead
        title={title}
        close={close}
        closeLabel={t("chatPanel.close")}
        action={
          open && (
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => open(space, page.id)}
            >
              {t(
                space === ""
                  ? "chatPanel.openInDocuments"
                  : "chatPanel.openInCowork",
              )}
            </Button>
          )
        }
      />
      <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-7 text-[0.9375rem] leading-7 max-md:px-5 max-md:py-6 max-md:text-base">
        <h1 className="text-2xl font-semibold break-words">{title}</h1>
        <p className="flex items-center gap-2 text-sm text-muted-foreground">
          <HubAvatar id={bot.id} size={20} />
          {bot.name}
          <time dateTime={page.at}>
            {sentWhen(page.at, new Date(), format)}
          </time>
        </p>
        {node.failure !== undefined && (
          <p role="alert" className="text-sm text-danger">
            {t("chatPanel.readFailed", { reason: node.failure })}
          </p>
        )}
        {node.data?.body && node.data.type === NodeType.NodePage && (
          <Markdown page text={node.data.body} />
        )}
      </div>
    </>
  );
}
