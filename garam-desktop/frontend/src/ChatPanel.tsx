import { type Made, madeIn, type Said } from "@garam/design/chat/made";
import {
  ChatOverview,
  PanelBack,
  PanelFrame,
  PanelHead,
  PanelPage,
} from "@garam/design/chat/panel";
import { Button } from "@garam/design/ui/button";
import {
  type ReactNode,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";

import { type CoworkCore, NodeType } from "./coworkCore";
import { bytesOf, download } from "./download";
import type { ChatPage, Upload } from "./hub";
import { HubAvatar } from "./HubAvatar";
import { useFormat, useT } from "./i18n";
import { RowsLoading } from "./Loading";
import { Markdown } from "./Markdown";
import { message } from "./message";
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
  said,
  earlier,
  file,
  profile,
  cowork,
  space,
  openCowork,
}: {
  bot: { id: string; name: string };
  view: PanelView;
  show: (view: PanelView) => void;
  close: () => void;
  // The chat's messages the screen holds, oldest first.
  said: readonly Said[];
  // Reads the chat back from the page a token names; absent where said
  // is the whole chat.
  earlier?: (token: string) => Promise<ChatPage>;
  // The file at an index of a message; absent, files are only named.
  file?: (message: string, index: number) => Promise<Upload>;
  profile: (close: () => void) => ReactNode;
  // Where a page the bot made is read; absent, none is listed, since
  // who made one is not known.
  cowork?: CoworkCore;
  // The space of the chat's pages: the person's own is "".
  space: string;
  openCowork?: (space: string, page: string) => void;
}) {
  const t = useT();
  const format = useFormat();
  const back = {
    label: t("chatPanel.back"),
    back: () => show({ view: "chat" }),
  };
  const read = useEarlier(said, earlier);
  const made = useMadeByBot(madeIn(read.said, bot.id), cowork, space, bot.id);
  const [failure, setFailure] = useState<string>();
  if (view.view === "bot") {
    return (
      <PanelBack.Provider value={back}>{profile(close)}</PanelBack.Provider>
    );
  }
  const openFile =
    file &&
    ((one: Extract<Made, { kind: "file" }>) => {
      setFailure(undefined);
      file(one.message, one.index).then(
        (got) => download(got.name, got.type, bytesOf(got.data ?? "")),
        (error) =>
          setFailure(
            t("conversation.downloadFailed", { reason: message(error) }),
          ),
      );
    });
  const failed = failure ?? read.failure;
  return (
    <Panel close={close} view={view.view === "page" ? view.id : ""}>
      {view.view === "page" && cowork ? (
        <PanelBack.Provider value={back}>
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
          {failed && (
            <p role="alert" className="px-5 pt-3 text-xs text-danger">
              {failed}
            </p>
          )}
          <ChatOverview
            labels={{
              made: t("chatPanel.made"),
              bot: t("chatPanel.bot"),
              settings: t("chatPanel.settings", { name: bot.name }),
            }}
            made={made}
            time={(at) => sentWhen(at, new Date(), format)}
            openPage={(page) =>
              show({
                view: "page",
                id: page.id,
                name: page.name,
                at: made.find(
                  (one) => one.kind === "page" && one.id === page.id,
                )!.at,
              })
            }
            openFile={openFile}
            older={
              read.more && {
                label: t("chatPanel.earlier"),
                busy: read.busy,
                load: read.more,
              }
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

// Every message of the chat seen while the panel stands, so that none is
// lost as the latest page moves on, with the way to read earlier ones
// where there are more.
function useEarlier(
  said: readonly Said[],
  earlier?: (token: string) => Promise<ChatPage>,
) {
  const t = useT();
  const [seen, setSeen] = useState<ReadonlyMap<string, Said>>(new Map());
  const [next, setNext] = useState("");
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const add = useCallback((more: readonly Said[]) => {
    setSeen((now) => {
      const fresh = more.filter((one) => !now.has(one.id));
      if (!fresh.length) return now;
      return new Map([...now, ...fresh.map((one) => [one.id, one] as const)]);
    });
  }, []);
  useEffect(() => add(said), [add, said]);
  const load = useCallback(
    (token: string) => {
      if (!earlier) return;
      setBusy(true);
      setFailure(undefined);
      earlier(token)
        .then(
          (page) => {
            add(
              (page.messages ?? []).map((entry) => ({
                id: entry.id,
                sender: entry.sender,
                sentAt: entry.sentAt,
                text: entry.body,
              })),
            );
            setNext(page.next);
          },
          (error) =>
            setFailure(
              t("conversation.readFailed", { reason: message(error) }),
            ),
        )
        .finally(() => setBusy(false));
    },
    [earlier, add, t],
  );
  // The latest page is read once for where the earlier ones start.
  const asked = useRef(false);
  useEffect(() => {
    if (asked.current) return;
    asked.current = true;
    load("");
  }, [load]);
  return {
    said: [...seen.values()].sort(
      (a, b) => Date.parse(a.sentAt) - Date.parse(b.sentAt),
    ),
    more: next ? () => load(next) : undefined,
    busy,
    failure,
  };
}

// What of made the bot made itself: a page it only links is another's.
function useMadeByBot(
  made: readonly Made[],
  cowork: CoworkCore | undefined,
  space: string,
  bot: string,
) {
  const [own, setOwn] = useState<ReadonlyMap<string, boolean>>(new Map());
  const asked = useRef(new Set<string>());
  const unread = made
    .flatMap((one) => (one.kind === "page" && !own.has(one.id) ? [one.id] : []))
    .join(" ");
  useEffect(() => {
    if (!cowork) return;
    for (const id of unread.split(" ")) {
      if (!id || asked.current.has(id)) continue;
      asked.current.add(id);
      cowork
        .coworkSpace(space)
        .node(id)
        .then(
          (node) => setOwn((now) => new Map(now).set(id, node.author === bot)),
          // Asked again when the list next changes.
          () => asked.current.delete(id),
        );
    }
  }, [cowork, space, bot, unread]);
  return made.filter((one) => one.kind === "file" || own.get(one.id));
}

function Panel({
  close,
  view,
  children,
}: {
  close: () => void;
  view: string;
  children: ReactNode;
}) {
  const t = useT();
  const keys = usePanelKeys(close, view);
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
  const elsewhere = node.data && node.data.type !== NodeType.NodePage;
  return (
    <PanelPage
      title={node.data?.name || page.name}
      face={<HubAvatar id={bot.id} size={16} />}
      author={bot.name}
      time={
        <time dateTime={page.at}>{sentWhen(page.at, new Date(), format)}</time>
      }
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
    >
      {node.failure !== undefined ? (
        <p role="alert" className="text-sm text-danger">
          {t("chatPanel.readFailed", { reason: node.failure })}
        </p>
      ) : !node.data ? (
        <RowsLoading rows={4} />
      ) : elsewhere ? (
        <p className="text-sm text-muted-foreground">
          {t("chatPanel.elsewhere")}
        </p>
      ) : node.data.body ? (
        <Markdown page text={node.data.body} />
      ) : (
        <p className="text-sm text-muted-foreground">{t("chatPanel.empty")}</p>
      )}
    </PanelPage>
  );
}
