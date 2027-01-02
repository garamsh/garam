// The window a phone's request opens on a PC (ADR-0514). It stands in a
// corner over the app and takes nothing from what is being done there:
// no focus, and no click beside it ends it.
import { useCallback, useEffect, useRef, useState } from "react";

import { SettingsFailure } from "./frame";
import {
  DialogAction,
  DialogLink,
  DialogText,
  QRCode,
  type RemoteT,
  TimeLeft,
} from "./remote-approval";
import type { RemoteApproval, RemotePort, RemoteRequest } from "./remote-port";

const REQUEST_EVERY = 2000;
const APPROVAL_EVERY = 1000;
// How long what came of it is shown before the window goes.
export const REQUEST_DONE_FOR = 3000;

export function RemoteRequestWindow({
  port,
  t,
  message,
}: {
  port: RemotePort;
  t: RemoteT;
  message: (error: unknown) => string;
}) {
  const requests = port.requests;
  const [request, setRequest] = useState<RemoteRequest>();
  const [approval, setApproval] = useState<RemoteApproval>();
  const [failure, setFailure] = useState<string>();
  const [pending, setPending] = useState(false);
  const words = useRef(message);
  useEffect(() => {
    words.current = message;
  }, [message]);

  useEffect(() => {
    if (!requests) return;
    const read = () =>
      void requests.request().then(setRequest, () => setRequest(undefined));
    read();
    const off = requests.onRequest(read);
    const poll = setInterval(read, REQUEST_EVERY);
    return () => {
      off();
      clearInterval(poll);
    };
  }, [requests]);

  const id = request?.id;
  const accept = useCallback(async () => {
    if (!requests || !id) return;
    setPending(true);
    setFailure(undefined);
    try {
      setApproval(await requests.accept(id));
    } catch (error) {
      setFailure(words.current(error));
    } finally {
      setPending(false);
    }
  }, [requests, id]);

  // What came of one request says nothing of the next.
  const [shown, setShown] = useState(id);
  if (shown !== id) {
    setShown(id);
    setApproval(undefined);
    setFailure(undefined);
  }

  // With remote use on there is nothing to ask before the code: it is
  // opened once for each request.
  const opened = useRef<string>(undefined);
  const on = request?.on;
  useEffect(() => {
    if (opened.current === id) return;
    opened.current = id;
    if (!requests || !id || !on) return;
    void requests
      .accept(id)
      .then(setApproval, (error) => setFailure(words.current(error)));
  }, [id, on, requests]);

  const close = useCallback(
    async (never: boolean) => {
      if (!requests || !id) return;
      try {
        await requests.close(id, never);
        setRequest(undefined);
      } catch (error) {
        setFailure(words.current(error));
      }
    },
    [requests, id],
  );

  const step = approval?.step;
  const under = !!step && step !== "done" && step !== "ended";
  const approvalID = approval?.id;
  useEffect(() => {
    if (!under) return;
    const poll = setInterval(() => {
      void port.approval().then(
        (next) => {
          if (next?.id === approvalID) setApproval(next);
        },
        () => {},
      );
    }, APPROVAL_EVERY);
    return () => clearInterval(poll);
  }, [port, under, approvalID]);

  // It goes by itself once the phone is in, after saying so, and when the
  // time of its code is over.
  const late = step === "ended" && approval?.reason === "late";
  useEffect(() => {
    if (step !== "done" && !late) return;
    const timer = setTimeout(
      () => void close(false),
      late ? 0 : REQUEST_DONE_FOR,
    );
    return () => clearTimeout(timer);
  }, [step, late, close]);

  if (!request) return null;

  const confirm = async () => {
    if (!approval) return;
    setPending(true);
    setFailure(undefined);
    try {
      setApproval(await port.confirm(approval.id));
    } catch (error) {
      setFailure(words.current(error));
      setApproval(await port.approval().catch(() => approval));
    } finally {
      setPending(false);
    }
  };

  const title =
    step === "done"
      ? t("remote.requestAdded")
      : step === "confirm" && approval?.other
        ? t("remote.allowTitle", { name: approval.other.name })
        : t("remote.requestTitle", {
            name: request.name || t("remote.requestPhone"),
          });

  return (
    <section
      aria-label={title}
      className="fixed right-4 bottom-4 z-40 flex max-h-[calc(100vh-2rem)] w-80 flex-col overflow-y-auto rounded-2xl border bg-popover p-5 text-center text-name shadow-lg"
    >
      <h2 className="text-lg leading-snug font-semibold break-keep wrap-anywhere">
        {title}
      </h2>
      {!approval && !request.on && (
        <DialogText>{t("remote.requestOnDetail")}</DialogText>
      )}
      {approval && step === "other" && approval.qr.length > 0 && (
        <>
          <DialogText>{t("remote.requestScan")}</DialogText>
          <QRCode rows={approval.qr} label={t("remote.scanTitle")} />
          <TimeLeft t={t} ends={approval.ends} />
        </>
      )}
      {step === "confirm" && (
        <>
          <DialogText>{t("remote.allowReads")}</DialogText>
          <DialogText>{t("remote.allowTalks")}</DialogText>
          <DialogText>{t("remote.allowIfYou")}</DialogText>
        </>
      )}
      {step === "list" && <DialogText>{t("remote.waitList")}</DialogText>}
      {step === "ended" && !late && (
        <DialogText>{t("remote.ended")}</DialogText>
      )}
      {failure && (
        <div className="mt-3">
          <SettingsFailure>{failure}</SettingsFailure>
        </div>
      )}
      {step !== "done" && (
        <>
          <div className="mt-4 flex gap-2">
            <DialogAction onClick={() => void close(false)}>
              {t(step === "confirm" ? "remote.cancel" : "remote.close")}
            </DialogAction>
            {!approval && (!request.on || failure) && (
              <DialogAction
                primary
                disabled={pending}
                onClick={() => void accept()}
              >
                {t(request.on ? "remote.again" : "remote.requestOn")}
              </DialogAction>
            )}
            {step === "confirm" && (
              <DialogAction
                primary
                disabled={pending}
                onClick={() => void confirm()}
              >
                {t("remote.allow")}
              </DialogAction>
            )}
          </div>
          <div className="mt-3">
            <DialogLink onClick={() => void close(true)}>
              {t("remote.requestNever")}
            </DialogLink>
          </div>
        </>
      )}
    </section>
  );
}
