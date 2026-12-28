import { useHanded } from "@garam/design/hooks/use-handed";
import { InboxGroupHeading, InboxRule } from "@garam/design/components/inbox";
import { InboxTabs } from "@garam/design/inbox/heading";
import { InboxEmpty, NoticeList } from "@garam/design/inbox/notice-list";
import { InboxChoose } from "@garam/design/inbox/reading";
import type { RowAction } from "@garam/design/inbox/row";
import { Button } from "@garam/design/ui/button";
import {
  CheckIcon,
  ExternalLinkIcon,
  MessageCircleIcon,
  PencilIcon,
} from "lucide-react";
import { useEffect, useRef, useState } from "react";

import type { CoworkCore } from "../core/coworkCore";
import type { OrgMailPage } from "../core/orgMail";
import { OrgFilter, OrgUnread } from "./OrgFilter";
import { type HubCore, OWNER } from "../core/hub";
import { Avatar } from "./InboxRow";
import type { Core } from "../core/place";
import { useT } from "../i18n";
import { useBotsHere } from "../lib/platform";
import { type SeatCore, seatWaits } from "./InboxSeat";
import { DetailHead, InboxThread } from "./InboxThread";
import { taskKey, TaskPane, TaskRows } from "./InboxTasks";
import { InColumn } from "../menu/ListColumn";
import { RowsLoading } from "../components/Loading";
import { message } from "../lib/message";
import type { Word } from "../messages.en";
import {
  NO_ORGANIZATIONS,
  tagNames,
  type OrganizationNames,
} from "./organizationTags";
import { type Registration, type SeatView } from "../core/registeredBots";
import { answeredInTime } from "../core/tasks";
import type * as document from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import type { SeatLink } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import { needsYou, type Notice, noticeKey, type Thread } from "./inboxNotices";
import { MessageThreads } from "./MessageThreads";
import { NewMessage } from "./NewMessage";
import { NoticeRow } from "./NoticeRow";
import { OtherInboxes } from "./OtherInboxes";
import { useHeldNames } from "./useHeldNames";
import { useSenders } from "./useSenders";
import { useInboxReads } from "./useInboxReads";
import { useNoticeFrom } from "./useNoticeFrom";
import { NoticePane } from "./NoticePane";

type Tab = "tasks" | "notifications";

// Whether a task counts in the person's number, as garam's `counts.yours`
// does: their turn, not put off, and not one they gave themselves, have
// not begun and are asked nothing in.
const counted = (task: document.Task) =>
  task.stage === "yours" &&
  !task.later &&
  (task.questions > 0 ||
    task.status !== "planned" ||
    task.requestedBy.id !== task.assignee.id);

// The Inbox: the tasks that name the person, and notifications, what
// needs the owner pinned on top, with the messages under them, one
// thread for each counterpart. The owner reads a bot's own Inbox too,
// without marking or answering it. composing shows a new message being
// written; openChat opens a bot's chat at a message, and openCowork a
// page of a space's Cowork.
export function Inbox(props: Parameters<typeof InboxOf>[0]) {
  // What one account read is not kept for the next.
  return <InboxOf key={props.account ?? ""} {...props} />;
}

function InboxOf({
  core,
  organizations = NO_ORGANIZATIONS,
  composing = false,
  setComposing = () => {},
  openChat,
  orgMail,
  olderOrgMail,
  orgMailOf,
  seats,
  keeper,
  linked,
  onLinked,
  review = false,
  registrations,
  cowork,
  account,
  openCowork,
  openLink = () => {},
  newBot = () => {},
  openAccounts = () => {},
}: {
  core: HubCore & Partial<Pick<Core, "presence">>;
  // Goes to making a bot.
  newBot?: () => void;
  // Goes to Settings' AI accounts.
  openAccounts?: () => void;
  // The Cowork the tasks and the notices of pages are read from;
  // without tasks in it, neither is shown.
  cowork?: CoworkCore;
  // Who is signed in.
  account?: string;
  openCowork?: (space: string, page: string, comment?: string) => void;
  // Opens an address outside the app.
  openLink?: (url: string) => void;
  // Reads the newest page of the mail the organizations sent to every
  // member.
  orgMail?: () => Promise<OrgMailPage>;
  // Reads the page of older mail the token of the last page read names.
  olderOrgMail?: (pageToken: string) => Promise<OrgMailPage>;
  // Reads the newest page of one organization's mail.
  orgMailOf?: (org: string) => Promise<OrgMailPage>;
  // Opens on the notifications, where the applications to review are.
  review?: boolean;
  // The seats of the organizations, and their answers; without it no
  // request for one is shown.
  seats?: SeatCore;
  // Reads and answers the applications for the seats the person keeps;
  // without it none is shown.
  keeper?: Core;
  // The request a garam:// address named, which is opened where it is
  // the person's, and told of once looked for.
  linked?: SeatLink;
  onLinked?: (link: SeatLink) => void;
  // This PC's registrations, which say whose bot each registered one is.
  registrations?: () => Promise<Registration[]>;
  // The organizations this PC joined, for the organization of a message.
  organizations?: OrganizationNames;
  composing?: boolean;
  setComposing?: (composing: boolean) => void;
  openChat?: (participant: string, message: string) => void;
}) {
  const t = useT();
  const botsHere = useBotsHere();
  // Whose Inbox is shown: the owner's, or a bot's.
  const [box, setBox] = useHanded<string>("inbox.box", OWNER);
  const mine = box === OWNER;
  const inbox = useInboxReads({
    core,
    box,
    organizations,
    keeper,
    account,
    cowork,
    seats,
    orgMail,
    olderOrgMail,
    orgMailOf,
    registrations,
  });
  const {
    participants,
    names,
    bots,
    isBot,
    mails,
    failure,
    refresh,
    heldTasks,
    heldComments,
    orgCards,
    seatsRead,
    calls,
    skillsEnv,
    alone,
    heldMails,
    nextToken,
    olderFailure,
    showOlder,
    reread,
    tags,
    registered,
    ownBots,
    connectorName,
    tasks,
    lock,
    pageNotices,
    threads,
    notices,
    failedOrgs,
    partial,
    reads,
    standingOf,
    readFailure,
    noticesRead,
  } = inbox;
  // What came of the last decision of a held task or comment.
  const [taskSaid, setTaskSaid] = useState<string>();
  const [tab, setTab] = useHanded<Tab>(
    "inbox.tab",
    calls && !review ? "tasks" : "notifications",
  );
  const [selected, setSelected] = useHanded<string>("inbox.selected");
  const [others, setOthers] = useHanded("inbox.others", false);
  const [markFailure, setMarkFailure] = useState<string>();

  // Why the notice of a comment last pressed opened no page.
  const [unopened, setUnopened] = useState<string>();
  const pressed = useRef("");
  // An answer that comes once the Inbox is left moves no screen.
  useEffect(
    () => () => {
      pressed.current = "";
    },
    [],
  );

  const orgsOfTasks = tasks.open.data?.tasks ?? [];
  // The organizations to narrow to: those garam names, or those of
  // what is listed where it names none.
  const named = new Map<string, string>(
    reads.length > 0
      ? reads.map((one) => [one.org, one.name])
      : [
          ...orgsOfTasks.flatMap((one) =>
            one.org ? [[one.org, one.orgName || one.org] as const] : [],
          ),
          ...heldMails.map(
            (one) => [one.organization, one.organizationName] as const,
          ),
          ...(orgCards.data ?? []).map(
            (one) => [one.org, one.orgName || one.org] as const,
          ),
        ],
  );
  const filtered = [...named].map(([id, name]) => ({
    id,
    name,
    yours: orgsOfTasks.filter((one) => one.org === id && counted(one)).length,
  }));
  const [chosenOrg, setOnly] = useHanded<string>("inbox.org");
  const only = mine && named.has(chosenOrg ?? "") ? chosenOrg : undefined;
  const inOrg = (list: typeof tasks.open) =>
    only && list.data
      ? {
          ...list,
          data: {
            ...list.data,
            tasks: list.data.tasks.filter((one) => one.org === only),
          },
        }
      : list;
  const listedTasks = {
    ...tasks,
    narrowed: !!only,
    open: inOrg(tasks.open),
    done: inOrg(tasks.done),
  };
  const listed = only
    ? notices.filter(
        (one) =>
          ("cowork" in one && one.cowork.org === only) ||
          ("card" in one && one.card.org === only) ||
          ("orgMail" in one && one.orgMail.organization === only) ||
          ("seat" in one && one.seat.organization === only) ||
          ("skills" in one && one.skills.organization === only) ||
          ("application" in one && one.application.org === only),
      )
    : notices;
  const retry = (org: string) => {
    alone.retry(org);
    reread(org);
  };
  const waiting = notices.filter(needsYou).length;
  const unreadThreads = threads.filter((one) => one.unread > 0).length;
  const unreadPages = notices.filter(
    (one) => "cowork" in one && !one.cowork.read,
  ).length;

  const { from, counterpart } = useSenders({
    registered,
    organizations,
    tags,
    names,
    isBot,
  });

  const heldNames = useHeldNames({
    cowork,
    registered,
    participants,
    heldTasks: heldTasks.data,
    heldComments: heldComments.data,
  });
  const { noName, toName, mentioned } = heldNames;

  const noticeFrom = useNoticeFrom({
    organizations,
    names,
    isBot,
    from,
    standingOf,
  });
  const threadHead = (of: Thread) => {
    const received = [...of.mails].reverse().find((one) => one.sender !== box);
    const who = from(
      of.with,
      of.mails[of.mails.length - 1].id,
      received?.standing,
    );
    const name = who.sender ?? who.organization ?? t("inbox.unknownSender");
    return (
      <DetailHead
        avatar={<Avatar id={of.with} bot={isBot(of.with)} name={name} />}
        name={name}
        organization={who.sender ? who.organization : undefined}
        note={who.note}
        standing={received?.standing}
      />
    );
  };

  // Focus follows what is opened, into the screen's section.
  const pane = useRef<HTMLElement>(null);
  const opened = useRef(false);
  // The pane draws its focus ring only where the keyboard moved focus
  // there.
  const [byPointer, setByPointer] = useState(false);
  useEffect(() => {
    if (opened.current) pane.current?.focus();
  }, [selected, composing]);

  const open = (key: string, pointer: boolean) => {
    pressed.current = key;
    setByPointer(pointer);
    opened.current = true;
    setComposing(false);
    setSelected(key);
    setMarkFailure(undefined);
    setTaskSaid(undefined);
  };
  const markThread = (thread: Thread) => {
    const unread = thread.mails.filter(
      (one) => one.sender !== OWNER && !one.read,
    );
    if (unread.length === 0) return;
    setMarkFailure(undefined);
    Promise.all(unread.map((one) => core.markRead(one.id))).then(
      refresh,
      (error) =>
        setMarkFailure(t("inbox.markFailed", { reason: message(error) })),
    );
  };
  const openThread = (thread: Thread, pointer: boolean) => {
    open(`thread:${thread.with}`, pointer);
    if (mine) markThread(thread);
  };
  // Opens the page at the conversation a comment's notice names, once
  // the page is read: permission is asked at each read (ADR-0379
  // decision 8).
  const openConversation = (one: Notice) => {
    pressed.current = noticeKey(one);
    setUnopened(undefined);
    if (!("cowork" in one) || !cowork || !openCowork) return;
    const { org = "", page, thread } = one.cowork;
    if (!page || !thread) return;
    answeredInTime(cowork.coworkSpace(org).pages.get(page)).then(
      () => {
        if (pressed.current === noticeKey(one)) openCowork(org, page, thread);
      },
      (error: unknown) => {
        if (pressed.current === noticeKey(one))
          setUnopened(t("inbox.pageUnopened", { reason: message(error, t) }));
      },
    );
  };
  const markNotice = (one: Notice) => {
    if (!("cowork" in one) || one.cowork.read || !calls) return;
    answeredInTime(
      calls.readNotice(!!one.cowork.fromServer, one.cowork.id),
    ).then(pageNotices.refresh, (error) =>
      setMarkFailure(t("inbox.markFailed", { reason: message(error) })),
    );
  };
  const openNotice = (one: Notice, pointer: boolean) => {
    open(noticeKey(one), pointer);
    openConversation(one);
    markNotice(one);
  };
  // Opens a page's notice where it was said.
  const openPage = (one: Notice) => {
    if (!("cowork" in one) || !openCowork) return;
    if (one.cowork.thread) openConversation(one);
    else openCowork(one.cowork.org ?? "", one.cowork.page ?? "");
  };
  const chatAction = (bot: string, message: string): RowAction => ({
    key: "chat",
    label: t("inbox.chatWith", { name: names(bot) }),
    icon: MessageCircleIcon,
    quick: true,
    run: () => openChat?.(bot, message),
  });
  const readAction = (run: () => void): RowAction => ({
    key: "read",
    label: t("inbox.markRead"),
    icon: CheckIcon,
    quick: true,
    run,
  });
  const noticeActions = (one: Notice): RowAction[] => {
    if ("answer" in one)
      return openChat ? [chatAction(one.answer.with, one.answer.last.id)] : [];
    if (!("cowork" in one)) return [];
    return [
      ...(openCowork && one.cowork.page
        ? [
            {
              key: "cowork",
              label: t("inbox.openInCowork"),
              icon: ExternalLinkIcon,
              quick: true,
              run: () => openPage(one),
            },
          ]
        : []),
      ...(!one.cowork.read && calls ? [readAction(() => markNotice(one))] : []),
    ];
  };
  const threadActions = (of: Thread): RowAction[] => [
    ...(mine && of.unread > 0 ? [readAction(() => markThread(of))] : []),
    ...(mine && openChat && isBot(of.with) ? [chatAction(of.with, "")] : []),
  ];
  // The address is only matched against the person's own requests, so
  // one that names no such request shows the Inbox and no more
  // (ADR-0426). Another organization's is shown narrowed to it, which
  // changes no organization the person is working in.
  const looked = useRef<SeatLink>(undefined);
  useEffect(() => {
    if (!seats || !linked || looked.current === linked) return;
    looked.current = linked;
    const before = pressed.current;
    void seats
      .seats()
      .then((list) => {
        const seat = list.find(
          (one) =>
            seatWaits(one) &&
            one.organization === linked.organization &&
            one.request?.id === linked.request,
        );
        // Something else opened meanwhile stays open.
        if (!seat || !organizations.has(seat.organization)) return;
        if (pressed.current !== before) return;
        chooseBox(OWNER);
        setOnly(seat.organization);
        open(noticeKey({ seat }), false);
        seatsRead.refresh();
      })
      .catch(() => {})
      .finally(() => onLinked?.(linked));
  }, [linked, seats]);
  const chooseBox = (id: string) => {
    setBox(id);
    setTab("notifications");
    setSelected(undefined);
    setOthers(false);
    setComposing(false);
    opened.current = false;
  };

  const thread = threads.find((one) => selected === `thread:${one.with}`);
  const notice = notices.find((one) => selected === noticeKey(one));
  const openTasks = tasks.open.data?.tasks ?? [];
  const found = [...openTasks, ...(tasks.done.data?.tasks ?? [])].find(
    (one) => selected === taskKey(one),
  );
  // The task last found, which stays open over a read the organizations
  // did not answer, with what is being written in it.
  const [seen, setSeen] = useState(found);
  if (found && found !== seen) setSeen(found);
  const unread = tasks.open.data?.orgsUnread || tasks.done.data?.orgsUnread;
  const task =
    found ?? (unread && seen && selected === taskKey(seen) ? seen : undefined);
  const shown: Tab = mine ? tab : "notifications";
  // A list not yet read has no number: its none is not known.
  const tabOf = (key: Tab, label: string, count: number, read: boolean) => ({
    key,
    label,
    count: count > 0 || read ? `${count}${partial ? "+" : ""}` : undefined,
  });
  // With nothing in the list shown there is nothing to choose, and the
  // list's own line says so; the pane beside it stays blank.
  const nothing =
    shown === "tasks"
      ? !!tasks.open.data && openTasks.length === 0 && !tasks.doneOpen
      : !!mails &&
        threads.length === 0 &&
        (!mine || (noticesRead && notices.length === 0));

  // A seat's bot by the name the owner knows it by.
  const botAt = (seat: SeatView) =>
    ownBots.find((one) => one.id === seat.bot)?.name ?? seat.terms.name;
  const noticeRow = (one: Notice) => (
    <NoticeRow
      one={one}
      shownAs={noticeFrom(one)}
      current={selected === noticeKey(one) && !composing}
      open={(pointer) => openNotice(one, pointer)}
      actions={noticeActions(one)}
      names={names}
      connectorName={connectorName}
      toName={toName}
      noName={noName}
      mentioned={mentioned}
      skillsEnv={skillsEnv}
      botAt={botAt}
    />
  );
  // Nothing has come at all: the screen is its name and one line.
  const empty =
    mine &&
    !composing &&
    !only &&
    !partial &&
    !readFailure &&
    !lock.locked &&
    !taskSaid &&
    !markFailure &&
    noticesRead &&
    notices.length === 0 &&
    !!mails &&
    threads.length === 0 &&
    failedOrgs.length === 0 &&
    !nextToken &&
    (!calls ||
      (!!tasks.open.data &&
        openTasks.length === 0 &&
        !tasks.open.data.counts.done &&
        !tasks.doneOpen));

  const otherBoxes = mine && bots.length > 0 && (
    <OtherInboxes
      bots={bots}
      open={others}
      setOpen={setOthers}
      choose={chooseBox}
    />
  );

  const heading = (
    <InboxTabs
      title={t("inbox.parts")}
      label={t("inbox.parts")}
      shown={shown}
      show={setTab}
      tabs={
        mine
          ? [
              ...(calls
                ? [
                    tabOf(
                      "tasks",
                      t("inbox.tasks"),
                      tasks.open.data?.counts.yours ?? 0,
                      !!tasks.open.data,
                    ),
                  ]
                : []),
              tabOf(
                "notifications",
                t("inbox.notifications"),
                waiting + unreadThreads + unreadPages,
                noticesRead,
              ),
            ]
          : []
      }
    >
      {/* Where no bot runs and there is nobody to write to, no
          message is started. */}
      {(botsHere || bots.length > 0) && (
        <Button
          variant="ghost"
          size="icon-xs"
          aria-label={t("inbox.newMessage")}
          title={t("inbox.newMessage")}
          aria-pressed={composing}
          onClick={() => setComposing(!composing)}
        >
          <PencilIcon aria-hidden />
        </Button>
      )}
    </InboxTabs>
  );

  if (empty)
    return (
      <div className="flex min-h-0 flex-1 flex-col">
        <div className="w-full max-w-80 px-2 min-[1100px]:max-w-105">
          {heading}
        </div>
        <InboxEmpty line={t("inbox.empty")} />
        {otherBoxes}
      </div>
    );

  return (
    <div className="flex min-h-0 flex-1">
      <InColumn pane="flex w-80 shrink-0 flex-col overflow-y-auto border-r min-[1100px]:w-105">
        <div className="flex min-h-full flex-col px-2">
          {heading}
          <div className="flex flex-col gap-2 px-3 pb-1 empty:hidden">
            {!mine && (
              <div className="flex items-center gap-2 rounded-lg bg-muted px-2 py-1.5 text-xs">
                <span className="min-w-0 flex-1 truncate font-semibold">
                  {t("inbox.botsInbox", { name: names(box) })}
                </span>
                <button
                  type="button"
                  onClick={() => chooseBox(OWNER)}
                  className="shrink-0 font-semibold text-brand hover:underline"
                >
                  {t("inbox.backToYours")}
                </button>
              </div>
            )}
            {/* A locked personal Cowork adds no task and nothing held. */}
            {mine && lock.locked && (
              <p role="status" className="text-xs text-muted-foreground">
                {t(`error.${lock.locked}` as Word)}
              </p>
            )}
            {mine && (
              <OrgFilter
                orgs={filtered}
                total={tasks.open.data?.counts.yours ?? 0}
                only={only}
                choose={setOnly}
              />
            )}
            {mine &&
              failedOrgs.map((one) => (
                <OrgUnread
                  key={one.org}
                  name={one.name}
                  retry={() => retry(one.org)}
                />
              ))}
            {taskSaid && (
              <p role="alert" className="text-xs text-danger">
                {taskSaid}
              </p>
            )}
            {readFailure && (
              <p role="alert" className="text-xs text-danger">
                {t("inbox.readFailed", { reason: readFailure })}
              </p>
            )}
          </div>
          {shown === "tasks" ? (
            <TaskRows
              tasks={listedTasks}
              standingOf={standingOf}
              current={composing ? undefined : selected}
              open={open}
              participants={participants ?? []}
              openCowork={openCowork}
            />
          ) : (
            <>
              {mine && (
                <NoticeList
                  label={t("inbox.notifications")}
                  loading={!readFailure && <RowsLoading />}
                  empty={t("inbox.noNotifications")}
                  headings={{
                    needsYou: t("inbox.needs"),
                    earlier: t("inbox.earlier"),
                  }}
                  rows={
                    noticesRead
                      ? listed.map((one) => ({
                          key: noticeKey(one),
                          needsYou: needsYou(one),
                          row: noticeRow(one),
                        }))
                      : undefined
                  }
                  more={
                    <>
                      {olderFailure && (
                        <li
                          role="alert"
                          className="px-4 py-2 text-sm text-destructive"
                        >
                          {olderFailure}
                        </li>
                      )}
                      {nextToken && (
                        <li className="px-4 py-2">
                          <Button
                            variant="outline"
                            size="sm"
                            onClick={showOlder}
                          >
                            {t("inbox.orgMailOlder")}
                          </Button>
                        </li>
                      )}
                    </>
                  }
                />
              )}
              {mine && !only && (
                <>
                  <InboxRule />
                  <InboxGroupHeading label={t("inbox.messages")} />
                </>
              )}
              {!only && (
                <MessageThreads
                  threads={mails ? threads : undefined}
                  failure={failure}
                  box={box}
                  selected={composing ? undefined : selected}
                  open={openThread}
                  actions={threadActions}
                  from={from}
                  isBot={isBot}
                />
              )}
            </>
          )}
          {otherBoxes}
        </div>
      </InColumn>
      <section
        ref={pane}
        tabIndex={-1}
        aria-label={t("inbox.opened")}
        className={`flex min-h-0 min-w-0 flex-1 flex-col outline-none ${byPointer ? "focus-visible:ring-0" : ""}`}
        // Escape puts a new message away, as a dialog's would; not one
        // that cancels an input method's composition, nor one a popup
        // inside already took.
        onKeyDown={(event) => {
          if (
            event.key !== "Escape" ||
            !composing ||
            event.defaultPrevented ||
            event.nativeEvent.isComposing ||
            event.keyCode === 229
          ) {
            return;
          }
          setComposing(false);
        }}
      >
        {markFailure && (
          <p role="alert" className="px-7 pt-3 text-xs text-danger">
            {markFailure}
          </p>
        )}
        {composing ? (
          <NewMessage
            bots={bots}
            counterpart={counterpart}
            send={async (to, body) => {
              await core.sendMail(to, body, "");
              refresh();
              setComposing(false);
              setTab("notifications");
              setSelected(`thread:${to}`);
            }}
          />
        ) : shown === "tasks" && task && calls && cowork ? (
          <TaskPane
            key={taskKey(task)}
            core={{ ...cowork, tasks: calls }}
            task={task}
            viewer={tasks.viewers.get(task.org ?? "")}
            standingOf={standingOf}
            account={account}
            openCowork={openCowork}
            openLink={openLink}
            changed={tasks.refresh}
            participants={participants ?? []}
            newBot={newBot}
            openChat={openChat && ((bot) => openChat(bot, ""))}
          />
        ) : thread ? (
          <InboxThread
            key={`${box}/${thread.with}`}
            other={counterpart(thread.with)}
            head={threadHead(thread)}
            mails={thread.mails}
            reader={box}
            organizationsOf={(id) => tagNames(tags, id, organizations)}
            reply={
              mine
                ? async (body, repliedTo) => {
                    await core.sendMail(thread.with, body, repliedTo);
                    refresh();
                  }
                : undefined
            }
            chat={
              mine && isBot(thread.with) && openChat
                ? () => openChat(thread.with, "")
                : undefined
            }
          />
        ) : notice ? (
          <NoticePane
            notice={notice}
            core={core}
            inbox={inbox}
            heldNames={heldNames}
            shownAs={noticeFrom(notice)}
            cowork={cowork}
            seats={seats}
            organizations={organizations}
            openChat={openChat}
            openCowork={openCowork}
            openAccounts={openAccounts}
            botAt={botAt}
            openConversation={openConversation}
            unopened={unopened}
            said={setTaskSaid}
            leave={() => setSelected(undefined)}
          />
        ) : nothing ? null : (
          <InboxChoose
            line={t(shown === "tasks" ? "inbox.chooseTask" : "inbox.choose")}
          />
        )}
      </section>
    </div>
  );
}
