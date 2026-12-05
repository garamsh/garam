import { useCallback, useEffect, useState } from "react";

import type { Connection, Registration } from "./account";
import { message } from "./message";
import type { Core } from "./place";

// How long after one answer the progress is asked for again.
export const PROGRESS_MS = 2_000;

// How far this run's connecting of the PC has come.
export type Step =
  | { step: "form"; failure?: string }
  | { step: "connecting" }
  // The daemon holds the token. Failure is why the latest read of the
  // progress failed.
  | {
      step: "held";
      place: string;
      registration: Registration;
      failure?: string;
    };

const settled = ({ state }: Registration) =>
  state === "Registered" || state === "Failed" || state === "Expired";

// useConnection connects the PC and follows the progress, whether or
// not the dialog showing it is open.
export function useConnection(core: Core) {
  const [at, setAt] = useState<Step>({ step: "form" });
  const connect = useCallback(
    (org: string, name: string) => {
      setAt({ step: "connecting" });
      core.connect(org, name).then(
        ({ place, registration }: Connection) =>
          setAt({ step: "held", place: place.name, registration }),
        (error: unknown) => setAt({ step: "form", failure: message(error) }),
      );
    },
    [core],
  );
  const reset = useCallback(() => setAt({ step: "form" }), []);

  useEffect(() => {
    if (at.step !== "held" || settled(at.registration)) return;
    let current = true;
    const next = setTimeout(() => {
      core.progress(at.registration.id).then(
        (registration) =>
          current && setAt({ step: "held", place: at.place, registration }),
        (error: unknown) =>
          current && setAt({ ...at, failure: message(error) }),
      );
    }, PROGRESS_MS);
    return () => {
      current = false;
      clearTimeout(next);
    };
  }, [at, core]);

  return { at, connect, reset };
}

export type PcConnection = ReturnType<typeof useConnection>;
