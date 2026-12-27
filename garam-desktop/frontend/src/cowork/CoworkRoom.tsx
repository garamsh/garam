import { useHanded } from "@garam/design/hooks/use-handed";
import {
  ReferenceChip,
  ReferenceText,
} from "@garam/design/components/reference-text";
import { ReferenceTextarea } from "@garam/design/components/reference-textarea";
import { useName } from "@garam/design/cowork/env/env";
import { Button } from "@garam/design/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@garam/design/ui/dialog";
import { Input } from "@garam/design/ui/input";
import {
  ArrowUpIcon,
  FileTextIcon,
  MessagesSquareIcon,
  UserIcon,
} from "lucide-react";
import { type ReactNode, useCallback, useMemo, useState } from "react";

import { pagesOf, useReferences } from "./CoworkReferences";
import {
  type CoworkNode,
  type CoworkSpace,
  type Meeting,
  type Person,
  type Room,
  type RoomMember,
  type RoomMessage,
  TRASH,
} from "../core/coworkCore";
import { HubAvatar } from "../components/HubAvatar";
import { useFormat, useT } from "../i18n";
import { Markdown } from "../components/Markdown";
import { message } from "../lib/message";
import { usePolled } from "../lib/usePolled";
import { useRead } from "../lib/useRead";

// A chat room of a space's Cowork (mockup 14, screen 07): its people and
// bots talk on the left, and the meeting on now, if any, opens its page
// on the right, whose body is the notes. `#` in the composer and the
// notes links a page and `@` mentions someone (ADR-0298).

type References = ReturnType<typeof useReferences>;

const initial = (name: string) => (name.trim()[0] ?? "?").toUpperCase();

// Who someone is by their ID, among the room's people and those who
// may join it. One who is neither is said as the shared screens say
// them, or by the end of an ID they have no word for.
function useNameIn(people: RoomMember[]) {
  const other = useName();
  return (id: string) => {
    const said = people.find((p) => p.id === id)?.name || other(id);
    return said === id ? id.slice(id.lastIndexOf("/") + 1) : said;
  };
}

function Avatar({ member, small }: { member: RoomMember; small?: boolean }) {
  if (member.bot)
    return (
      <span aria-hidden className="flex shrink-0 rounded-full bg-muted">
        <HubAvatar id={member.id} look={member.look} size={small ? 28 : 36} />
      </span>
    );
  return (
    <span
      aria-hidden
      className={`flex shrink-0 items-center justify-center rounded-full font-semibold ${
        small ? "size-7 text-xs" : "size-9 text-sm"
      } bg-muted text-foreground`}
    >
      {initial(member.name || member.id)}
    </span>
  );
}

export function CoworkRoom({
  cowork,
  room,
  nodes,
  everyone,
  open,
  changed,
}: {
  cowork: CoworkSpace;
  room: CoworkNode;
  // The space's people and bots, whom @ mentions.
  everyone: Person[];
  // The space's tree, which # links pages of.
  nodes: CoworkNode[];
  open: (n: CoworkNode) => void;
  // Reads the tree again, after a meeting page or a to-do is made.
  changed: () => void;
}) {
  const t = useT();
  const format = useFormat();
  const closed = room.path === TRASH || room.path.startsWith(`${TRASH}/`);
  const readRoom = useCallback(() => cowork.room(room.id), [cowork, room.id]);
  const state = usePolled(readRoom);
  const readLatest = useCallback(
    () => cowork.roomMessages(room.id, ""),
    [cowork, room.id],
  );
  const latest = usePolled(readLatest);
  // Pages read before the latest, the oldest first, and the cursor of
  // the page before them.
  const [earlier, setEarlier] = useState<RoomMessage[]>([]);
  const [before, setBefore] = useState<string>();
  const [failure, setFailure] = useState<string>();
  const [starting, setStarting] = useState(false);
  const [choosing, setChoosing] = useState(false);
  // Counts the room's writes, so the meeting page is read again.
  const [written, setWritten] = useState(0);

  const r: Room | undefined = state.data;
  const members = r?.members ?? [];
  const people = useMemo(
    () => [
      ...(r?.members ?? []),
      ...(r?.joinable ?? []).filter(
        (j) => !(r?.members ?? []).some((m) => m.id === j.id),
      ),
    ],
    [r],
  );
  const nameOf = useNameIn(people);
  // Whom @ mentions: the space's people and bots, and anyone the room
  // holds besides.
  const mentionable = useMemo(
    () => [
      ...everyone,
      ...people
        .filter((p) => !everyone.some((e) => e.id === p.id))
        .map((p) => ({ ...p, you: false })),
    ],
    [everyone, people],
  );
  const refs = useReferences(mentionable, nodes, open);
  const shown = [...earlier, ...(latest.data?.messages ?? [])];
  const cursor = before ?? latest.data?.next;

  const write = <T,>(work: Promise<T>) =>
    work.then(
      (done) => {
        setFailure(undefined);
        state.refresh();
        latest.refresh();
        setWritten((n) => n + 1);
        changed();
        return done;
      },
      (error: unknown) => {
        setFailure(t("cowork.writeFailed", { reason: message(error, t) }));
        throw error;
      },
    );
  const readEarlier = () => {
    if (!cursor) return;
    cowork.roomMessages(room.id, cursor).then(
      (page) => {
        setEarlier((was) => [...(page.messages ?? []), ...was]);
        setBefore(page.next || "");
      },
      (error: unknown) =>
        setFailure(t("cowork.readFailed", { reason: message(error, t) })),
    );
  };

  return (
    <div className="flex min-h-0 flex-1">
      <section
        aria-label={room.name}
        className="flex min-h-0 min-w-0 flex-1 flex-col"
      >
        <header className="flex items-center gap-3 border-b px-6 py-3">
          <span className="flex size-10 items-center justify-center rounded-lg bg-primary/10 text-primary">
            <MessagesSquareIcon aria-hidden className="size-5" />
          </span>
          <div className="min-w-0 flex-1">
            <h1 className="truncate text-lg font-bold">{room.name}</h1>
            <p className="truncate text-xs text-muted-foreground">
              {t("cowork.room.subtitle")}
            </p>
          </div>
          <button
            type="button"
            onClick={() => setChoosing(true)}
            disabled={closed || !r}
            aria-label={t("cowork.room.members")}
            className="flex -space-x-1.5 rounded-full p-1 hover:bg-muted disabled:hover:bg-transparent"
          >
            {members.length === 0 ? (
              <UserIcon aria-hidden className="size-5 text-muted-foreground" />
            ) : (
              members
                .slice(0, 6)
                .map((m) => <Avatar key={m.id} member={m} small />)
            )}
          </button>
        </header>
        <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto px-6 py-4">
          {r?.live && (
            <div
              role="status"
              className="flex items-center gap-2 rounded-xl border border-primary/30 bg-primary/5 px-4 py-2 text-sm"
            >
              <span aria-hidden className="size-2 rounded-full bg-danger" />
              <span className="min-w-0 flex-1 truncate font-semibold">
                {t("cowork.room.live", {
                  name: r.live.name,
                  minutes: String(
                    Math.max(
                      0,
                      Math.floor(
                        (Date.now() - Date.parse(r.live.startedAt)) / 60_000,
                      ),
                    ),
                  ),
                })}
              </span>
              <span className="text-primary">
                {t("cowork.room.notesRight")}
              </span>
            </div>
          )}
          {(state.failure ?? latest.failure) && (
            <p role="alert" className="text-xs text-danger">
              {t("cowork.readFailed", {
                reason: state.failure ?? latest.failure ?? "",
              })}
            </p>
          )}
          {failure && (
            <p role="alert" className="text-xs text-danger">
              {failure}
            </p>
          )}
          {cursor && (
            <Button
              variant="ghost"
              size="sm"
              className="self-center"
              onClick={readEarlier}
            >
              {t("cowork.room.older")}
            </Button>
          )}
          {latest.data && shown.length === 0 && (
            <p className="text-sm text-muted-foreground">
              {t("cowork.room.empty")}
            </p>
          )}
          <ol
            aria-label={t("cowork.room.messages")}
            className="flex flex-col gap-4"
          >
            {shown.map((m) => {
              const who = people.find((p) => p.id === m.sender) ?? {
                id: m.sender,
                name: nameOf(m.sender),
                bot: false,
              };
              return (
                <li key={m.id} className="flex gap-3">
                  <Avatar member={who} />
                  <div className="min-w-0 flex-1 text-sm">
                    <p className="flex items-baseline gap-2">
                      <span className="font-semibold">{who.name}</span>
                      {who.bot && (
                        <span className="rounded bg-primary/10 px-1 text-[0.7rem] text-primary">
                          {t("cowork.room.bot")}
                        </span>
                      )}
                      <span className="text-xs text-muted-foreground">
                        {format.dateTime(m.sentAt, { timeStyle: "short" })}
                      </span>
                    </p>
                    <ReferenceText text={m.body} chip={refs.chip} />
                  </div>
                </li>
              );
            })}
          </ol>
        </div>
        {closed ? (
          <p className="border-t px-6 py-3 text-sm text-muted-foreground">
            {t("cowork.room.closed")}
          </p>
        ) : (
          <Composer
            room={room}
            nodes={nodes}
            refs={refs}
            send={(body) => write(cowork.postRoomMessage(room.id, body))}
          />
        )}
      </section>
      <aside
        aria-label={t("cowork.room.meeting")}
        className="flex w-[22rem] shrink-0 flex-col overflow-y-auto border-l"
      >
        {r?.live ? (
          <MeetingPanel
            key={`${r.live.id}-${written}`}
            cowork={cowork}
            room={room}
            meeting={r.live}
            people={people}
            members={members}
            nodes={nodes}
            refs={refs}
            open={open}
            write={write}
          />
        ) : (
          <div className="flex flex-col gap-4 px-5 py-5">
            <p className="text-sm text-muted-foreground">
              {t("cowork.room.noMeeting")}
            </p>
            {!closed && (
              <Button onClick={() => setStarting(true)} disabled={!r}>
                {t("cowork.room.start")}
              </Button>
            )}
            {(r?.meetings?.length ?? 0) > 0 && (
              <section className="flex flex-col gap-1">
                <h2 className="text-xs font-semibold text-muted-foreground">
                  {t("cowork.room.pastMeetings")}
                </h2>
                <ul className="flex flex-col">
                  {r?.meetings?.map((m) => {
                    const page = nodes.find((n) => n.id === m.page);
                    return (
                      <li key={m.id}>
                        <button
                          type="button"
                          disabled={!page}
                          onClick={() => page && open(page)}
                          className="flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-sm hover:bg-muted/50"
                        >
                          <FileTextIcon aria-hidden className="size-4" />
                          <span className="min-w-0 flex-1 truncate">
                            {m.name}
                          </span>
                          <span className="text-xs text-muted-foreground">
                            {format.dateTime(m.startedAt, {
                              dateStyle: "short",
                            })}
                          </span>
                        </button>
                      </li>
                    );
                  })}
                </ul>
              </section>
            )}
          </div>
        )}
      </aside>
      {starting && r && (
        <StartMeeting
          room={room}
          people={people}
          start={(draft) =>
            write(cowork.startMeeting(room.id, draft)).then(
              () => setStarting(false),
              () => undefined,
            )
          }
          close={() => setStarting(false)}
        />
      )}
      {choosing && r && (
        <MembersDialog
          room={r}
          save={(ids) =>
            write(cowork.setRoomMembers(room.id, ids)).then(
              () => setChoosing(false),
              () => undefined,
            )
          }
          close={() => setChoosing(false)}
        />
      )}
    </div>
  );
}

// What one types into the room: Enter sends it, Shift+Enter breaks the
// line, and a # or @ offers pages or people to put there.
function Composer({
  room,
  nodes,
  refs,
  send,
}: {
  room: CoworkNode;
  nodes: CoworkNode[];
  refs: References;
  send: (body: string) => Promise<unknown>;
}) {
  const t = useT();
  const [text, setText] = useHanded(`room.text ${room.id}`, "");
  const [sending, setSending] = useState(false);
  const submit = () => {
    if (!text.trim() || sending) return;
    setSending(true);
    send(text)
      .then(
        () => setText(""),
        () => undefined,
      )
      .finally(() => setSending(false));
  };
  return (
    <div className="border-t px-6 py-3">
      <form
        className="flex items-end gap-2 rounded-2xl border px-3 py-2"
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
      >
        <ReferenceTextarea
          aria-label={t("cowork.room.message", { name: room.name })}
          value={text}
          onChange={setText}
          pages={pagesOf(nodes, room.id)}
          people={refs.people}
          labels={refs.labels}
          placement="above"
          rows={1}
          containerClassName="min-w-0 flex-1"
          onKeyDown={(e) => {
            if (
              e.key === "Enter" &&
              !e.shiftKey &&
              !e.nativeEvent.isComposing
            ) {
              e.preventDefault();
              submit();
            }
          }}
          className="max-h-40 min-h-6 w-full resize-none bg-transparent text-sm outline-none"
        />
        <Button
          type="submit"
          size="icon"
          disabled={!text.trim() || sending}
          aria-label={t("cowork.room.send")}
        >
          <ArrowUpIcon aria-hidden className="size-4" />
        </Button>
      </form>
    </div>
  );
}

// The meeting on now: its page, whose body is the notes, its fields,
// and its action items, which become to-dos.
function MeetingPanel({
  cowork,
  room,
  meeting,
  people,
  members,
  nodes,
  refs,
  open,
  write,
}: {
  cowork: CoworkSpace;
  room: CoworkNode;
  meeting: Meeting;
  people: RoomMember[];
  members: RoomMember[];
  nodes: CoworkNode[];
  refs: References;
  open: (n: CoworkNode) => void;
  write: <T>(work: Promise<T>) => Promise<T>;
}) {
  const t = useT();
  const nameOf = useNameIn(people);
  const format = useFormat();
  const read = useCallback(
    () => cowork.node(meeting.page),
    [cowork, meeting.page],
  );
  const page = useRead(read);
  const [editing, setEditing] = useHanded<string>(`room.notes ${meeting.id}`);
  const [item, setItem] = useHanded(`room.item ${meeting.id}`, "");
  const n = page.data;
  const taker = meeting.noteTaker ? nameOf(meeting.noteTaker) : undefined;
  const fields: [string, ReactNode][] = [
    [
      t("cowork.room.date"),
      format.dateTime(meeting.startedAt, {
        dateStyle: "medium",
        timeStyle: "short",
      }),
    ],
    [t("cowork.room.attendees"), members.map((m) => m.name || m.id).join(", ")],
    [t("cowork.room.room"), <ReferenceChip kind="node" name={room.name} />],
    ...(taker
      ? ([
          [
            t("cowork.room.takesNotes"),
            <ReferenceChip kind="person" name={taker} />,
          ],
        ] as [string, ReactNode][])
      : []),
  ];
  return (
    <div className="flex flex-col gap-4 px-5 py-4">
      <div className="flex items-center gap-2 text-sm text-muted-foreground">
        <span className="min-w-0 flex-1 truncate">
          {meeting.pagePath.includes("/")
            ? meeting.pagePath
                .slice(0, meeting.pagePath.lastIndexOf("/"))
                .split("/")
                .join(" / ")
            : ""}
        </span>
        <Button
          variant="outline"
          size="sm"
          disabled={!n}
          onClick={() => {
            const at = nodes.find((one) => one.id === meeting.page) ?? n;
            if (at) open(at);
          }}
        >
          {t("cowork.room.openPage")}
        </Button>
      </div>
      <h2 className="text-2xl font-bold tracking-tight">{meeting.name}</h2>
      <dl className="grid grid-cols-[5.5rem_1fr] gap-x-3 gap-y-1.5 border-b pb-4 text-sm">
        {fields.map(([label, value]) => (
          <div key={label} className="contents">
            <dt className="text-muted-foreground">{label}</dt>
            <dd className="min-w-0">{value}</dd>
          </div>
        ))}
      </dl>
      {[...members, ...people.filter((p) => p.id === meeting.noteTaker)].some(
        (m) => m.bot,
      ) && (
        <p className="text-xs text-muted-foreground">
          {t("cowork.room.botNotWoken")}
        </p>
      )}
      {page.failure && (
        <p role="alert" className="text-xs text-danger">
          {t("cowork.readFailed", { reason: page.failure })}
        </p>
      )}
      {n &&
        (editing === undefined ? (
          <div className="flex flex-col gap-2">
            {n.body ? (
              <Markdown text={n.body} chip={refs.chip} />
            ) : (
              <p className="text-sm text-muted-foreground">
                {t("cowork.room.noNotes")}
              </p>
            )}
            <Button
              variant="ghost"
              size="sm"
              className="self-start"
              onClick={() => setEditing(n.body)}
            >
              {t("cowork.room.editNotes")}
            </Button>
          </div>
        ) : (
          <form
            className="flex flex-col gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              write(
                cowork.change(n.id, {
                  body: editing,
                  version: n.version,
                  properties: null,
                  drawer: null,
                  schedule: null,
                  todo: null,
                }),
              ).then(
                () => setEditing(undefined),
                () => undefined,
              );
            }}
          >
            <ReferenceTextarea
              aria-label={t("cowork.room.notes")}
              value={editing}
              onChange={setEditing}
              pages={pagesOf(nodes, n.id)}
              people={refs.people}
              labels={refs.labels}
              rows={12}
              className="w-full rounded-lg border bg-transparent p-2 font-mono text-sm"
            />
            <p className="text-xs text-muted-foreground">
              {t("cowork.ref.hint")}
            </p>
            <div className="flex justify-end gap-2">
              <Button
                type="button"
                variant="ghost"
                onClick={() => setEditing(undefined)}
              >
                {t("cowork.cancel")}
              </Button>
              <Button type="submit">{t("cowork.room.saveNotes")}</Button>
            </div>
          </form>
        ))}
      <form
        className="flex gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          if (!item.trim()) return;
          write(
            cowork.addActionItem(room.id, meeting.id, { name: item.trim() }),
          ).then(
            () => setItem(""),
            () => undefined,
          );
        }}
      >
        <Input
          aria-label={t("cowork.room.actionItem")}
          placeholder={t("cowork.room.actionItem")}
          value={item}
          onChange={(e) => setItem(e.target.value)}
        />
        <Button type="submit" variant="outline" disabled={!item.trim()}>
          {t("cowork.room.addActionItem")}
        </Button>
      </form>
      <Button
        variant="outline"
        onClick={() =>
          void write(cowork.endMeeting(room.id, meeting.id)).catch(
            () => undefined,
          )
        }
      >
        {t("cowork.room.end")}
      </Button>
    </div>
  );
}

// Starts a meeting: its page's name and who takes the notes.
function StartMeeting({
  room,
  people,
  start,
  close,
}: {
  room: CoworkNode;
  people: RoomMember[];
  start: (draft: {
    name: string;
    body: string;
    noteTaker?: string;
  }) => Promise<unknown>;
  close: () => void;
}) {
  const t = useT();
  const today = new Date();
  const [name, setName] = useState(
    `${room.name} ${String(today.getMonth() + 1).padStart(2, "0")}-${String(
      today.getDate(),
    ).padStart(2, "0")}`,
  );
  const [taker, setTaker] = useState("");
  const [working, setWorking] = useState(false);
  return (
    <Dialog open onOpenChange={(o) => !o && !working && close()}>
      <DialogContent className="max-w-md gap-3">
        <DialogTitle>{t("cowork.room.start")}</DialogTitle>
        <DialogDescription>{t("cowork.room.startDetail")}</DialogDescription>
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            setWorking(true);
            start({
              name: name.trim(),
              body: t("cowork.room.notesTemplate"),
              noteTaker: taker || undefined,
            }).finally(() => setWorking(false));
          }}
        >
          <label className="flex flex-col gap-1 text-sm">
            {t("cowork.room.meetingName")}
            <Input value={name} onChange={(e) => setName(e.target.value)} />
          </label>
          <label className="flex flex-col gap-1 text-sm">
            {t("cowork.room.noteTaker")}
            <select
              value={taker}
              onChange={(e) => setTaker(e.target.value)}
              className="h-9 rounded-md border bg-transparent px-2 text-sm"
            >
              <option value="">{t("cowork.room.noNoteTaker")}</option>
              {people.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.bot ? `${p.name} (${t("cowork.room.bot")})` : p.name}
                </option>
              ))}
            </select>
          </label>
          <div className="flex justify-end gap-2">
            <Button
              type="button"
              variant="ghost"
              disabled={working}
              onClick={close}
            >
              {t("cowork.cancel")}
            </Button>
            <Button type="submit" disabled={working || !name.trim()}>
              {t("cowork.room.startNow")}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

// Who is in the room: the people and bots who may join, ticked where
// they are in it.
function MembersDialog({
  room,
  save,
  close,
}: {
  room: Room;
  save: (ids: string[]) => Promise<unknown>;
  close: () => void;
}) {
  const t = useT();
  const [chosen, setChosen] = useState<ReadonlySet<string>>(
    new Set((room.members ?? []).map((m) => m.id)),
  );
  const [working, setWorking] = useState(false);
  // Who left the space keeps their place until they are unticked.
  const joinable = room.joinable ?? [];
  const listed = [
    ...joinable,
    ...(room.members ?? []).filter((m) => !joinable.some((j) => j.id === m.id)),
  ];
  return (
    <Dialog open onOpenChange={(o) => !o && !working && close()}>
      <DialogContent className="max-w-md gap-3">
        <DialogTitle>{t("cowork.room.members")}</DialogTitle>
        <DialogDescription>{t("cowork.room.membersDetail")}</DialogDescription>
        <ul className="flex max-h-80 flex-col overflow-y-auto">
          {listed.map((p) => (
            <li key={p.id}>
              <label className="flex items-center gap-3 rounded px-2 py-1.5 text-sm hover:bg-muted/50">
                <input
                  type="checkbox"
                  checked={chosen.has(p.id)}
                  onChange={() =>
                    setChosen((was) => {
                      const next = new Set(was);
                      if (!next.delete(p.id)) next.add(p.id);
                      return next;
                    })
                  }
                />
                <Avatar member={p} small />
                <span className="min-w-0 flex-1 truncate">
                  {p.name || p.id}
                </span>
                {p.bot && (
                  <span className="text-xs text-muted-foreground">
                    {t("cowork.room.bot")}
                  </span>
                )}
              </label>
            </li>
          ))}
        </ul>
        <div className="flex justify-end gap-2">
          <Button variant="ghost" disabled={working} onClick={close}>
            {t("cowork.cancel")}
          </Button>
          <Button
            disabled={working}
            onClick={() => {
              setWorking(true);
              save([...chosen]).finally(() => setWorking(false));
            }}
          >
            {t("cowork.save")}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
