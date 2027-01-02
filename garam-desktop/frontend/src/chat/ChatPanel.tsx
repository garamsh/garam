import { type Made, madeIn, type Said } from "@garam/design/chat/made";
import {
  ChatOverview,
  PanelBack,
  PanelFrame,
  PanelHead,
  PanelPage,
} from "@garam/design/chat/panel";
import { stepText, workTitle } from "@garam/design/chat/work";
import { WorkCard } from "@garam/design/chat/work-card";
import { WorkRecord } from "@garam/design/chat/work-rows";
import { WorkStepView } from "@garam/design/chat/work-step";
import type { Worker } from "@garam/design/chat/workers/model";
import { WorkerList, WorkersLine } from "@garam/design/chat/workers/list";
import { WorkerView } from "@garam/design/chat/workers/view";
import { sizeOf } from "@garam/design/cowork/files/size";
import { useEarlier, useMadeByBot } from "@garam/design/chat/use-panel-reads";
import { Button } from "@garam/design/ui/button";
import { type ReactNode, useCallback, useMemo, useState } from "react";

import { type CoworkCore, NodeType } from "../core/coworkCore";
import { bytesOf, download } from "../lib/download";
import type { ChatPage, Upload } from "../core/hub";
import { HubAvatar } from "../components/HubAvatar";
import { useFormat, useT } from "../i18n";
import { RowsLoading } from "../components/Loading";
import { Markdown } from "../components/Markdown";
import { message } from "../lib/message";
import { sentWhen } from "../lib/sentWhen";
import type { ChatWorkRecord, ViewedWork } from "./useChatWork";
import { useWorkers, type WorkersPort } from "./useWorkers";
import { useRead } from "../lib/useRead";
import { usePanelKeys } from "../lib/usePanelKeys";
import { useSay } from "./works";

// What the panel of a chat shows: what it says of the chat, the bot's
// settings, or a page the bot made.
export type PanelView =
  | { view: "chat" }
  | { view: "bot" }
  // One work of the bot's, or one step of it.
  | { view: "work"; id: string; step?: string }
  | { view: "worker"; id: string }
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
  record,
  workers,
  chat = bot.id,
  tell,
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
  // The chat's works, and the one view names.
  record?: ChatWorkRecord;
  // Where the bot's workers are read; absent, none is shown.
  workers?: WorkersPort;
  // The chat the panel is beside; the first chat's ID is the bot's.
  chat?: string;
  // Puts a worker over the box of the chat's next message.
  tell?: (worker: { id: string; name: string }) => void;
}) {
  const t = useT();
  const say = useSay();
  const format = useFormat();
  const back = {
    label: t("chatPanel.back"),
    back: () => show({ view: "chat" }),
  };
  const readEarlier = useMemo(
    () =>
      earlier &&
      (async (token: string) => {
        const page = await earlier(token);
        return {
          said: (page.messages ?? []).map((entry) => ({
            id: entry.id,
            sender: entry.sender,
            sentAt: entry.sentAt,
            text: entry.body,
          })),
          next: page.next,
        };
      }),
    [earlier],
  );
  const authorOf = useMemo(
    () =>
      cowork &&
      (async (page: string) =>
        (await cowork.coworkSpace(space).node(page)).author),
    [cowork, space],
  );
  const read = useEarlier(said, readEarlier);
  const made = useMadeByBot(madeIn(read.said, bot.id), bot.id, authorOf);
  const [failure, setFailure] = useState<string>();
  const held = useWorkers(
    workers,
    bot.id,
    view.view === "worker" ? view.id : undefined,
    chat,
  );
  const words = {
    bot: bot.name,
    say,
    workerSay: t,
    time: (at: string) => sentWhen(at, new Date(), format),
  };
  // What was asked of the workers and did not happen.
  const [actFailure, setActFailure] = useState<string>();
  const act = (asked: Promise<void>) => {
    setActFailure(undefined);
    asked.catch((error: unknown) => setActFailure(message(error, t)));
  };
  const acts = workers && {
    stop: (id: string) => act(workers.stopWorker(id)),
    stopAll: () => act(workers.stopWorkers(bot.id, chat)),
    // What changed since it was looked at is looked at again.
    remove: (id: string, checked: string) =>
      act(
        workers.deleteWorkerFiles(id, checked).catch((error: unknown) => {
          held.lookAgain();
          throw error;
        }),
      ),
  };
  const workersFailed =
    held.failure && t("conversation.readFailed", { reason: held.failure });
  if (view.view === "bot") {
    return (
      <PanelBack.Provider value={back}>{profile(close)}</PanelBack.Provider>
    );
  }
  if (view.view === "work") {
    return (
      <Panel close={close} view={`${view.id}/${view.step ?? ""}`}>
        <PanelBack.Provider
          value={
            view.step
              ? {
                  label: t("chatPanel.back"),
                  back: () => show({ view: "work", id: view.id }),
                }
              : back
          }
        >
          <WorkView
            viewed={record?.viewed}
            step={view.step}
            open={(step) => show({ view: "work", id: view.id, step })}
            close={close}
            workers={held.of(view.id)}
            openWorkers={() => show({ view: "chat" })}
          />
        </PanelBack.Provider>
      </Panel>
    );
  }
  if (view.view === "worker") {
    return (
      <Panel close={close} view={view.id}>
        <PanelBack.Provider value={back}>
          {held.opened ? (
            <>
              <WorkerView
                {...words}
                worker={
                  held.left
                    ? { ...held.opened, kept: held.left.bytes }
                    : held.opened
                }
                unknown={held.left?.unknown}
                size={sizeOf}
                stop={acts && (() => acts.stop(view.id))}
                removeFiles={
                  acts &&
                  held.left &&
                  (() => acts.remove(view.id, held.left!.checked))
                }
                tell={
                  tell && (() => tell({ id: view.id, name: held.opened!.name }))
                }
                close={close}
                closeLabel={t("chatPanel.close")}
              />
              {actFailure && (
                <p
                  role="alert"
                  className="shrink-0 px-5 py-2 text-xs text-danger"
                >
                  {actFailure}
                </p>
              )}
            </>
          ) : (
            <>
              <PanelHead
                title={t("chatPanel.title")}
                close={close}
                closeLabel={t("chatPanel.close")}
              />
              {workersFailed ? (
                <p role="alert" className="px-5 pt-3 text-xs text-danger">
                  {workersFailed}
                </p>
              ) : (
                <div className="px-5 py-5">
                  <RowsLoading rows={4} />
                </div>
              )}
            </>
          )}
        </PanelBack.Provider>
      </Panel>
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
  const failed =
    failure ??
    actFailure ??
    workersFailed ??
    (read.failed &&
      t("conversation.readFailed", {
        reason: message(read.failed.error),
      }));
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
            workers={
              held.workers.length > 0 && (
                <WorkerList
                  {...words}
                  workers={held.workers}
                  size={sizeOf}
                  open={(id) => show({ view: "worker", id })}
                  stop={acts?.stop}
                  stopAll={acts?.stopAll}
                />
              )
            }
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
            record={
              record &&
              record.works.length > 0 && (
                <WorkRecord
                  works={record.works}
                  say={say}
                  open={(id) => show({ view: "work", id })}
                />
              )
            }
            older={
              read.more && {
                label: t(read.failed ? "chatPanel.again" : "chatPanel.earlier"),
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

// One work of the chat in the panel: every step held of it, or one
// step with its output.
function WorkView({
  viewed,
  step,
  open,
  close,
  workers,
  openWorkers,
}: {
  // Those this work started.
  workers: readonly Worker[];
  openWorkers: () => void;
  viewed?: ViewedWork;
  step?: string;
  open: (step: string) => void;
  close: () => void;
}) {
  const t = useT();
  const say = useSay();
  const chosen = viewed?.steps?.find((one) => one.id === step);
  return (
    <>
      <PanelHead
        title={
          chosen
            ? stepText(chosen, say).title
            : viewed
              ? workTitle(viewed.work, say)
              : t("work.working")
        }
        close={close}
        closeLabel={t("chatPanel.close")}
      />
      {viewed?.failure && (
        <p role="alert" className="px-5 pt-3 text-xs text-danger">
          {t("conversation.readFailed", { reason: viewed.failure })}
        </p>
      )}
      {chosen ? (
        <WorkStepView step={chosen} say={say} />
      ) : (
        <div className="min-h-0 flex-1 overflow-y-auto px-3 py-5">
          {viewed?.steps ? (
            <WorkCard
              key={viewed.work.id}
              work={viewed.work}
              steps={viewed.steps}
              total={viewed.total}
              say={say}
              open={open}
              all
              after={
                <WorkersLine workers={workers} say={t} open={openWorkers} />
              }
            />
          ) : (
            !viewed?.failure && <RowsLoading rows={4} />
          )}
        </div>
      )}
    </>
  );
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
