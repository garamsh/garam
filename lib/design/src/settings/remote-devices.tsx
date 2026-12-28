// The Devices screen: the devices of the account's list, and the ways
// one is added to it or leaves it (ADR-0447 Sections 5 and 6).
import { CheckIcon } from "lucide-react";
import {
  type ComponentType,
  type ReactNode,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";

import {
  SettingsButton,
  SettingsFailure,
  SettingsGroup,
  SettingsList,
  SettingsPage,
  SettingsRow,
  SettingsSwitch,
} from "./frame";
import {
  DeviceMark,
  DialogAction,
  DialogLink,
  DialogText,
  NumberCells,
  QRCode,
  RemoteDialog,
  type RemoteT,
  ShownNumber,
  TimeLeft,
} from "./remote-approval";
import type {
  RemoteApproval,
  RemoteDevice,
  RemoteKind,
  RemotePort,
  RemoteStatus,
} from "./remote-port";
import type { RemoteWord } from "./remote-words";

// How often what the app holds is read again.
const STATUS_EVERY = 2000;
const APPROVAL_EVERY = 1000;

// What stands over the screen.
type Flow =
  // A device of kind is being added from this PC.
  | { at: "add"; kind: RemoteKind; approval: RemoteApproval }
  // This PC waits for a device of the list to begin an approval.
  | { at: "wait"; by: "pc" | "phone" }
  | { at: "join"; approval: RemoteApproval }
  | { at: "remove"; device: RemoteDevice }
  | { at: "newList" }
  | { at: "startOver" };

export interface RemoteDevicesProps {
  port: RemotePort;
  t: RemoteT;
  title: string;
  // What a failed call says.
  message: (error: unknown) => string;
  // What the code of a failed connection says.
  problem: (code: string) => string;
  formatDate: (at: number) => string;
  // The app's router link, for the mark over a dialog that covers the
  // window.
  link: ComponentType<{
    href: string;
    className?: string;
    children: ReactNode;
  }>;
}

export function RemoteDevices({
  port,
  t,
  title,
  message,
  problem,
  formatDate,
  link,
}: RemoteDevicesProps) {
  const [status, setStatus] = useState<RemoteStatus>();
  const [unread, setUnread] = useState<string>();
  const [flow, setFlow] = useState<Flow>();
  const [pending, setPending] = useState(false);
  const [failure, setFailure] = useState<string>();
  // The message of the render that shows it, without reading again for
  // every new one.
  const words = useRef(message);
  useEffect(() => {
    words.current = message;
  }, [message]);

  const read = useCallback(
    () =>
      port.status().then(
        (next) => {
          setStatus(next);
          setUnread(undefined);
        },
        (error: unknown) => setUnread(words.current(error)),
      ),
    [port],
  );
  useEffect(() => {
    void read();
    const poll = setInterval(() => void read(), STATUS_EVERY);
    return () => clearInterval(poll);
  }, [read]);

  const open = (next: Flow | undefined) => {
    setFailure(undefined);
    setFlow(next);
  };
  // How often the person took something back: what a call of theirs
  // failed with since is of no interest.
  const takenBack = useRef(0);
  // Runs one call of the person's, showing what it failed with.
  const act = async (call: () => Promise<void>) => {
    const at = takenBack.current;
    setPending(true);
    setFailure(undefined);
    try {
      await call();
    } catch (error) {
      if (at === takenBack.current) setFailure(words.current(error));
    } finally {
      setPending(false);
      await read();
    }
  };

  const approval =
    flow?.at === "add" || flow?.at === "join" ? flow.approval : undefined;
  const under =
    !!approval && approval.step !== "done" && approval.step !== "ended";
  // Puts what the app says of the approval in place of what is shown.
  const take = useCallback((next: RemoteApproval | undefined) => {
    setFlow((shown) => {
      if (shown?.at !== "add" && shown?.at !== "join") return shown;
      // A late answer of an approval that is shown no more.
      if (next && next.id !== shown.approval.id) return shown;
      if (!next || next.step === "done") return undefined;
      return { ...shown, approval: next };
    });
  }, []);
  useEffect(() => {
    if (!under) return;
    const poll = setInterval(
      () => void port.approval().then(take, () => {}),
      APPROVAL_EVERY,
    );
    return () => clearInterval(poll);
  }, [port, under, take]);

  // Leaving the screen ends an approval under way, so that none goes on
  // unwatched.
  const alive = useRef(true);
  const approving = useRef(false);
  useEffect(() => {
    approving.current =
      flow?.at === "add" || flow?.at === "join" || flow?.at === "wait";
  }, [flow]);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
      if (approving.current) void port.cancel().catch(() => {});
    };
  }, [port]);

  const add = (kind: RemoteKind) =>
    act(async () => {
      const begun = await port.add(kind);
      if (!alive.current) return port.cancel();
      open({ at: "add", kind, approval: begun });
    });

  // A new PC waits here until a device of the list begins an approval.
  const waiting = flow?.at === "wait" && !failure;
  useEffect(() => {
    if (!waiting) return;
    let over = false;
    let asking = false;
    const poll = setInterval(() => {
      if (asking) return;
      asking = true;
      void (async () => {
        try {
          if (!(await port.approvable()) || over) return;
          clearInterval(poll);
          const begun = await port.join();
          // The person left while the system asked for the password.
          if (over) await port.cancel();
          else setFlow({ at: "join", approval: begun });
        } catch (error) {
          clearInterval(poll);
          if (!over) setFailure(words.current(error));
        } finally {
          asking = false;
        }
      })();
    }, APPROVAL_EVERY);
    return () => {
      over = true;
      clearInterval(poll);
    };
  }, [port, waiting]);

  // Takes back what is under way and shows next. Where it is too late for
  // that the dialog stays, says so, and then shows what came of it.
  const cancel = (next?: Flow) => {
    void port.cancel().then(
      () => {
        takenBack.current += 1;
        open(next);
        return read();
      },
      (error: unknown) => setFailure(words.current(error)),
    );
  };

  const turn = (on: boolean) =>
    act(async () => {
      if (!on) return port.turnOff();
      // A PC of an account that has a list is added by a device of it.
      if (!status?.listed && (await port.elsewhere())) {
        open({ at: "wait", by: "pc" });
        return;
      }
      await port.turnOn();
    });

  const confirm = (id: string) =>
    act(async () => {
      try {
        take(await port.confirm(id));
      } catch (error) {
        take(await port.approval());
        throw error;
      }
    });

  const type = (id: string, number: string) =>
    act(async () => {
      try {
        take(await port.typeNumber(id, number));
      } catch (error) {
        const ended = await port.approval();
        take(ended);
        // An ended approval says why itself.
        if (ended?.step !== "ended") throw error;
      }
    });

  if (!status) {
    return (
      <SettingsPage title={title}>
        {unread && <SettingsFailure>{unread}</SettingsFailure>}
      </SettingsPage>
    );
  }

  const devices: RemoteDevice[] = status.devices.length
    ? status.devices
    : [
        {
          id: "",
          name: status.name,
          kind: "pc",
          self: true,
          added: 0,
          by: "",
          fresh: false,
          left: false,
          released: false,
        },
      ];
  const detail = (device: RemoteDevice) => {
    if (device.self) return t("remote.thisPC");
    if (device.left) return t("remote.signedOut");
    if (device.released) return t("remote.released");
    const date = formatDate(device.added);
    const added = device.by
      ? t("remote.addedBy", { date, by: isolated(device.by) })
      : t("remote.added", { date });
    const of =
      device.kind === "browser" ? t("remote.kindBrowser", { added }) : added;
    return device.fresh ? `${t("remote.fresh")} · ${of}` : of;
  };
  const adds = [
    { kind: "phone", word: "remote.addPhone", way: "remote.showQR" },
    { kind: "pc", word: "remote.addPC", way: "remote.byNumbers" },
    { kind: "browser", word: "remote.addBrowser", way: "remote.byNumbers" },
  ] as const;

  return (
    <SettingsPage title={title}>
      <div className="flex flex-col gap-5">
        {status.stopped !== "" && (
          <SettingsGroup>
            <SettingsRow title={t("remote.stopped")} wrap>
              <SettingsButton
                disabled={pending}
                onClick={() => void act(() => port.goOn())}
              >
                {t("remote.goOn")}
              </SettingsButton>
            </SettingsRow>
          </SettingsGroup>
        )}
        {unread && <SettingsFailure>{unread}</SettingsFailure>}
        {status.problem !== "" && (
          <SettingsFailure>{problem(status.problem)}</SettingsFailure>
        )}
        {status.clockWrong && (
          <SettingsFailure>{t("remote.clockWrong")}</SettingsFailure>
        )}
        {!flow && failure && <SettingsFailure>{failure}</SettingsFailure>}
        <SettingsGroup>
          <SettingsRow
            title={t("remote.use")}
            wrap
            detail={
              <>
                {t("remote.useDetail")}
                <span className="mt-1 block">{t("remote.useNames")}</span>
              </>
            }
          >
            <SettingsSwitch
              label={t("remote.use")}
              checked={status.on}
              disabled={pending}
              onChange={(on) => void turn(on)}
            />
          </SettingsRow>
          <SettingsRow
            title={t("remote.web")}
            detail={t("remote.webDetail")}
            wrap
          >
            <SettingsSwitch
              label={t("remote.web")}
              checked={status.web}
              disabled={pending || !status.listed}
              onChange={(on) => void act(() => port.serveWeb(on))}
            />
          </SettingsRow>
        </SettingsGroup>
        <SettingsList label={title}>
          {devices.map((device) => (
            <li key={device.id}>
              <SettingsRow
                leading={<RowMark kind={device.kind} />}
                title={isolated(device.name)}
                detail={detail(device)}
              >
                {device.fresh && !device.self && (
                  <SettingsButton
                    aria-label={`${t("remote.seen")}: ${device.name}`}
                    disabled={pending}
                    onClick={() => void act(() => port.seen(device.id))}
                  >
                    {t("remote.seen")}
                  </SettingsButton>
                )}
                {!device.self && (
                  <SettingsButton
                    aria-label={`${t("remote.remove")}: ${device.name}`}
                    disabled={pending}
                    onClick={() => open({ at: "remove", device })}
                  >
                    {t("remote.remove")}
                  </SettingsButton>
                )}
              </SettingsRow>
            </li>
          ))}
        </SettingsList>
        <SettingsGroup>
          {adds.map(({ kind, word, way }) => (
            <SettingsRow
              key={kind}
              leading={<RowMark kind={kind} />}
              title={t(word)}
              wrap
              detail={
                kind === "browser" && !status.web
                  ? t("remote.addBrowserNeedsWeb")
                  : undefined
              }
            >
              <SettingsButton
                aria-label={`${t(word)}: ${t(way)}`}
                disabled={pending || !status.listed}
                onClick={() => void add(kind)}
              >
                {t(way)}
              </SettingsButton>
            </SettingsRow>
          ))}
        </SettingsGroup>
        {status.listed && (
          <SettingsGroup>
            <SettingsRow
              title={t("remote.newList")}
              detail={t("remote.newListDetail")}
              wrap
            >
              <SettingsButton
                aria-label={t("remote.newList")}
                disabled={pending}
                onClick={() => open({ at: "newList" })}
              >
                {t("remote.connect")}
              </SettingsButton>
            </SettingsRow>
          </SettingsGroup>
        )}
      </div>

      {flow?.at === "remove" && (
        <RemoteDialog
          title={named(t, "remote.removeTitle", flow.device.name)}
          onClose={() => cancel()}
          failure={failure}
          actions={
            <>
              <DialogAction onClick={() => cancel()}>
                {t("remote.cancel")}
              </DialogAction>
              <DialogAction
                primary
                danger
                disabled={pending}
                onClick={() =>
                  void act(async () => {
                    await port.remove(flow.device.id);
                    open(undefined);
                  })
                }
              >
                {t("remote.remove")}
              </DialogAction>
            </>
          }
        >
          <DialogText>{t("remote.removeDetail")}</DialogText>
          {flow.device.kind === "phone" && (
            <DialogText>{t("remote.removeKept")}</DialogText>
          )}
        </RemoteDialog>
      )}

      {flow?.at === "newList" && (
        <RemoteDialog
          title={t("remote.newListTitle")}
          onClose={() => open(undefined)}
          actions={
            <>
              <DialogAction onClick={() => open(undefined)}>
                {t("remote.cancel")}
              </DialogAction>
              <DialogAction
                primary
                onClick={() => open({ at: "wait", by: "pc" })}
              >
                {t("remote.continue")}
              </DialogAction>
            </>
          }
        >
          <DialogText>{t("remote.newListLeaves")}</DialogText>
          <DialogText>{t("remote.newListKept")}</DialogText>
          <DialogText>{t("remote.newListPassword")}</DialogText>
        </RemoteDialog>
      )}

      {flow?.at === "wait" && (
        <RemoteDialog
          whole={link}
          title={t(flow.by === "pc" ? "remote.waitOld" : "remote.waitPhone")}
          onClose={() => cancel()}
          failure={failure}
          actions={
            <>
              <DialogAction onClick={() => cancel()}>
                {t("remote.cancel")}
              </DialogAction>
              {failure && (
                <DialogAction primary onClick={() => setFailure(undefined)}>
                  {t("remote.again")}
                </DialogAction>
              )}
            </>
          }
        >
          <div className="mt-4 flex flex-col items-center gap-2">
            {flow.by === "pc" && (
              <DialogLink onClick={() => open({ at: "wait", by: "phone" })}>
                {t("remote.byPhone")}
              </DialogLink>
            )}
            <DialogLink onClick={() => open({ at: "startOver" })}>
              {t("remote.noDevice")}
            </DialogLink>
          </div>
        </RemoteDialog>
      )}

      {flow?.at === "startOver" && (
        <RemoteDialog
          title={t("remote.startOverTitle")}
          onClose={() => cancel()}
          failure={failure}
          actions={
            <>
              <DialogAction onClick={() => cancel()}>
                {t("remote.cancel")}
              </DialogAction>
              <DialogAction
                primary
                danger
                disabled={pending}
                onClick={() =>
                  void act(async () => {
                    await port.startAnew();
                    open(undefined);
                  })
                }
              >
                {t("remote.startOver")}
              </DialogAction>
            </>
          }
        >
          <DialogText>{t("remote.startOverAdvice")}</DialogText>
          <DialogText>{t("remote.startOverAdviceMore")}</DialogText>
          <ul className="mt-4 flex flex-col gap-1 text-muted-foreground">
            <li>{t("remote.startOverOthers")}</li>
            <li>{t("remote.startOverChats")}</li>
            <li>{t("remote.startOverMessages")}</li>
          </ul>
        </RemoteDialog>
      )}

      {flow?.at === "add" && (
        <Adding
          t={t}
          kind={flow.kind}
          approval={flow.approval}
          pending={pending}
          failure={failure}
          cancel={() => cancel()}
          confirm={() => void confirm(flow.approval.id)}
          type={(number) => void type(flow.approval.id, number)}
          again={() => void add(flow.kind)}
        />
      )}

      {flow?.at === "join" && (
        <Joining
          t={t}
          link={link}
          approval={flow.approval}
          pending={pending}
          failure={failure}
          cancel={() => cancel()}
          confirm={() => void confirm(flow.approval.id)}
          type={(number) => void type(flow.approval.id, number)}
          again={() => open({ at: "wait", by: "pc" })}
          byPhone={() => cancel({ at: "wait", by: "phone" })}
          noDevice={() => cancel({ at: "startOver" })}
        />
      )}
    </SettingsPage>
  );
}

// A name, kept from reordering the words around it.
const isolated = (name: string) => `\u2068${name}\u2069`;

// The sentence of word with a device's name in it, the name apart.
function named(t: RemoteT, word: RemoteWord, name: string) {
  const here = "\u0000";
  const [before, after] = t(word, { name: here }).split(here);
  return (
    <>
      {before}
      <bdi>{name}</bdi>
      {after}
    </>
  );
}

// What a device that only chats is. A PC has no line: whether it has bots
// is not known as it is added.
function deviceWord({
  kind,
}: NonNullable<RemoteApproval["other"]>): RemoteWord | undefined {
  if (kind === "browser") return "remote.deviceBrowser";
  if (kind === "phone") return "remote.devicePhone";
  return undefined;
}

// How long a question has been in view before it takes an answer, so
// that the press that brought it up does not give one.
const SETTLES = 500;

// What a row of a device starts with.
function RowMark({ kind }: { kind: RemoteKind }) {
  return (
    <span
      aria-hidden
      className="flex shrink-0 text-muted-foreground [&>svg]:size-5"
    >
      <DeviceMark kind={kind} />
    </span>
  );
}

interface Steps {
  t: RemoteT;
  approval: RemoteApproval;
  pending: boolean;
  failure?: string;
  cancel: () => void;
  confirm: () => void;
  type: (number: string) => void;
  again: () => void;
}

// The dialog of an approval that ended without adding a device.
function Ended({
  t,
  approval,
  whole,
  browser,
  cancel,
  again,
  failure,
}: Pick<Steps, "t" | "approval" | "cancel" | "again" | "failure"> & {
  whole?: RemoteDevicesProps["link"];
  browser?: boolean;
}) {
  const reason = approval.reason;
  const retried = reason !== "tries";
  return (
    <RemoteDialog
      whole={whole}
      title={t(
        reason === "number"
          ? "remote.wrongNumber"
          : reason === "tries"
            ? "remote.tooMany"
            : reason === "late"
              ? "remote.tooLate"
              : "remote.ended",
      )}
      onClose={cancel}
      failure={failure}
      actions={
        <>
          {(!whole || !retried) && (
            <DialogAction onClick={cancel}>{t("remote.close")}</DialogAction>
          )}
          {retried && (
            <DialogAction primary onClick={again}>
              {t("remote.again")}
            </DialogAction>
          )}
        </>
      }
    >
      {reason === "tries" && (
        <DialogText>{t("remote.tooManyDetail")}</DialogText>
      )}
      {(reason === "number" || reason === "late") && (
        <DialogText>
          {t(
            browser
              ? "remote.startNumbersAgainBrowser"
              : "remote.startNumbersAgain",
          )}
        </DialogText>
      )}
    </RemoteDialog>
  );
}

// The dialogs of the PC in use while it adds a device.
function Adding({
  kind,
  t,
  approval,
  pending,
  failure,
  cancel,
  confirm,
  type,
  again,
}: Steps & { kind: RemoteKind }) {
  const browser = kind === "browser";
  // The number typed here, which stays in view beside the one to give.
  const [typed, setTyped] = useState("");
  if (approval.step === "ended") {
    return (
      <Ended
        t={t}
        approval={approval}
        browser={browser}
        cancel={cancel}
        again={again}
        failure={failure}
      />
    );
  }
  const stop = (
    <DialogAction onClick={cancel}>{t("remote.cancel")}</DialogAction>
  );
  if (approval.way === "qr" && approval.step === "other") {
    return (
      <RemoteDialog
        title={t("remote.scanTitle")}
        onClose={cancel}
        failure={failure}
        actions={stop}
      >
        <DialogText>{t("remote.scanDetail")}</DialogText>
        <QRCode rows={approval.qr} label={t("remote.scanTitle")} />
        <TimeLeft t={t} ends={approval.ends} />
      </RemoteDialog>
    );
  }
  // Kept while the list is written, so that a refused password comes
  // back to the question and not to the number.
  const asked = approval.step === "confirm" || approval.step === "list";
  if (asked && approval.number !== "") {
    return (
      <Numbers
        key={approval.id}
        t={t}
        approval={approval}
        typed={typed}
        browser={browser}
        failure={failure}
        cancel={cancel}
        pending={pending}
        confirm={confirm}
      />
    );
  }
  if (approval.step === "other" || approval.step === "number") {
    return (
      <RemoteDialog
        title={t(browser ? "remote.browser" : "remote.newPC")}
        onClose={cancel}
        failure={failure}
        actions={stop}
      >
        {browser && <DialogText>{t("remote.signInBrowser")}</DialogText>}
        <NumberCells
          label={t(browser ? "remote.shownOnBrowser" : "remote.shownOnNew")}
          disabled={pending || approval.step === "other"}
          onTyped={(number) => {
            setTyped(number);
            type(number);
          }}
        />
      </RemoteDialog>
    );
  }
  return (
    <Allow
      key={approval.id}
      t={t}
      approval={approval}
      pending={pending}
      failure={failure}
      cancel={cancel}
      confirm={confirm}
    />
  );
}

// The number the new device is to be given, after its own was typed
// here, and then the question whether it is allowed.
function Numbers({
  t,
  approval,
  typed,
  browser,
  pending,
  failure,
  cancel,
  confirm,
}: Pick<
  Steps,
  "t" | "approval" | "pending" | "failure" | "cancel" | "confirm"
> & { typed: string; browser: boolean }) {
  const [given, setGiven] = useState(false);
  if (given) {
    return (
      <Allow
        t={t}
        approval={approval}
        pending={pending}
        failure={failure}
        cancel={cancel}
        confirm={confirm}
      />
    );
  }
  return (
    <RemoteDialog
      title={t(browser ? "remote.browser" : "remote.newPC")}
      onClose={cancel}
      actions={
        <>
          <DialogAction onClick={cancel}>{t("remote.cancel")}</DialogAction>
          <DialogAction primary onClick={() => setGiven(true)}>
            {t("remote.next")}
          </DialogAction>
        </>
      }
    >
      <ShownNumber
        small
        mark={<CheckIcon aria-hidden className="size-4 text-ok" />}
        label={t(browser ? "remote.shownOnBrowser" : "remote.shownOnNew")}
        number={typed}
      />
      <hr className="mt-7 border-border" />
      <ShownNumber
        label={t(browser ? "remote.typeOnBrowser" : "remote.typeOnNew")}
        number={approval.number}
      />
    </RemoteDialog>
  );
}

// Whether the device of the approval is allowed into the list.
function Allow({
  t,
  approval,
  pending,
  failure,
  cancel,
  confirm,
}: Pick<
  Steps,
  "t" | "approval" | "pending" | "failure" | "cancel" | "confirm"
>) {
  const other = approval.other;
  const name = other?.name ?? "";
  const word = other && deviceWord(other);
  const browser = other?.kind === "browser";
  const writing = approval.step === "list";
  const [settled, setSettled] = useState(false);
  useEffect(() => {
    const wait = setTimeout(() => setSettled(true), SETTLES);
    return () => clearTimeout(wait);
  }, []);
  return (
    <RemoteDialog
      mark={other && <DeviceMark kind={other.kind} />}
      title={
        browser
          ? t("remote.allowBrowserTitle")
          : named(t, "remote.allowTitle", name)
      }
      onClose={cancel}
      failure={failure}
      actions={
        <>
          <DialogAction onClick={cancel}>{t("remote.cancel")}</DialogAction>
          <DialogAction
            primary
            disabled={!settled || pending || writing}
            onClick={confirm}
          >
            {t("remote.allow")}
          </DialogAction>
        </>
      }
    >
      {browser && (
        <p className="mt-2 font-semibold wrap-anywhere">
          <bdi>{name}</bdi>
        </p>
      )}
      {word && <p className="mt-2 font-semibold">{t(word)}</p>}
      {browser ? (
        <>
          <DialogText>{t("remote.browserReads")}</DialogText>
        </>
      ) : (
        <>
          <DialogText>{t("remote.allowReads")}</DialogText>
          <DialogText>{t("remote.allowTalks")}</DialogText>
        </>
      )}
      <DialogText>{t("remote.allowIfYou")}</DialogText>
    </RemoteDialog>
  );
}

// The dialogs of a new PC while a device of the list approves it.
function Joining({
  t,
  link,
  approval,
  pending,
  failure,
  cancel,
  confirm,
  type,
  again,
  byPhone,
  noDevice,
}: Steps & {
  link: RemoteDevicesProps["link"];
  byPhone: () => void;
  noDevice: () => void;
}) {
  if (approval.step === "ended") {
    return (
      <Ended
        t={t}
        approval={approval}
        whole={link}
        cancel={cancel}
        again={again}
        failure={failure}
      />
    );
  }
  const stop = (
    <DialogAction onClick={cancel}>{t("remote.cancel")}</DialogAction>
  );
  if (approval.way === "qr" && approval.step === "other") {
    return (
      <RemoteDialog
        whole={link}
        title={t("remote.scanNewTitle")}
        onClose={cancel}
        failure={failure}
        actions={stop}
      >
        <DialogText>{t("remote.scanNewDetail")}</DialogText>
        <QRCode rows={approval.qr} label={t("remote.scanNewTitle")} />
        <TimeLeft t={t} ends={approval.ends} />
      </RemoteDialog>
    );
  }
  if (approval.step === "other" || approval.step === "number") {
    return (
      <RemoteDialog
        whole={link}
        title={t("remote.oldPC")}
        onClose={cancel}
        failure={failure}
        actions={stop}
      >
        {approval.number !== "" && (
          <ShownNumber label={t("remote.typeOnOld")} number={approval.number} />
        )}
        <NumberCells
          label={t("remote.shownOnOld")}
          disabled={pending || approval.step === "other"}
          onTyped={type}
        />
        <div className="mt-4 flex flex-col items-center gap-2">
          <DialogLink onClick={byPhone}>{t("remote.byPhone")}</DialogLink>
          <DialogLink onClick={noDevice}>{t("remote.noDevice")}</DialogLink>
        </div>
      </RemoteDialog>
    );
  }
  const other = approval.other;
  const phone = other?.kind === "phone";
  const waits = approval.step === "list";
  return (
    <RemoteDialog
      whole={link}
      mark={other && <DeviceMark kind={other.kind} />}
      title={
        waits
          ? t("remote.waitList")
          : named(t, "remote.followTitle", other?.name ?? "")
      }
      onClose={cancel}
      failure={failure}
      actions={
        <>
          {stop}
          <DialogAction primary disabled={pending || waits} onClick={confirm}>
            {t("remote.connect")}
          </DialogAction>
        </>
      }
    >
      <DialogText>
        {t(phone ? "remote.followAlsoPhone" : "remote.followAlsoPC")}
      </DialogText>
    </RemoteDialog>
  );
}
