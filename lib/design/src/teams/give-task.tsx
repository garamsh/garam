import { useEffect, useState } from "react";

import { useEnv } from "../cowork/env/env";
import type { TaskDraft } from "../cowork/port/model";
import { refusalOf } from "../cowork/port/port";
import { taskOf } from "../cowork/task/draft";
import { DraftWindow } from "../cowork/task/draft-window";
import { useDrafts } from "../cowork/task/use-drafts";
import { refuseSending, sentAs, takeToSend } from "../cowork/window/sending";
import { useT } from "./env";
import type { Team } from "./port";

export interface GiveTaskProps {
  team: Team;
  // Who the task may be written for until another is picked, the first
  // choice first.
  candidates: string[];
  // The button the window opens from; none while it is closed.
  on?: HTMLElement;
  close: () => void;
  // The task was made.
  given: () => void;
}

// A task written from a team's page, in the window every task is
// written in. It is drawn inside the app's Cowork of the organization,
// and what is written and not sent is kept by the team.
export function GiveTask({
  team,
  candidates,
  on,
  close,
  given,
}: GiveTaskProps) {
  const env = useEnv();
  const t = useT();
  const port = env.tasks?.port;
  const page = `team/${team.id}`;
  const drafts = useDrafts(page);
  // The one begun as the window opened, so that typing keeps one draft.
  const [begun] = useState(() => crypto.randomUUID());
  const writer = env.viewer === "" ? undefined : drafts.writer;
  const ready = !!port && !!writer;
  // A press before the people are read says so; the window does not open
  // by itself later.
  const [missed, setMissed] = useState(false);
  const [pressed, setPressed] = useState(on);
  if (on !== pressed) {
    setPressed(on);
    if (on) setMissed(!ready);
  }
  // biome-ignore lint/correctness/useExhaustiveDependencies: on a press
  useEffect(() => {
    if (on && missed) close();
  }, [on, missed]);
  if (!on || !port || !writer)
    return missed ? (
      <p role="alert" className="text-sm text-muted-foreground">
        {t("team.task.unready")}
      </p>
    ) : null;
  const draft: TaskDraft = drafts.drafts[0] ?? {
    id: begun,
    writer,
    page,
    after: { id: team.id, text: "", at: 0 },
    title: "",
    assignee:
      candidates.find((id) => env.people.some((one) => one.id === id)) ?? "",
    text: "",
    buttons: [],
  };
  const send = async (written: TaskDraft) => {
    if (!takeToSend(written.id)) return;
    // A task is someone's; with nobody picked there is none to make.
    if (!written.assignee) return refuseSending(written.id, "failed");
    try {
      const task = await port.createTask({ ...taskOf(written), parent: "" });
      sentAs(written.id, task.page);
      drafts.drop(written.id);
      close();
      given();
    } catch (error) {
      refuseSending(written.id, refusalOf(error));
    }
  };
  return (
    <DraftWindow
      draft={draft}
      opener={{ element: on }}
      keep={drafts.keep}
      discard={() => {
        drafts.drop(draft.id);
        close();
      }}
      send={send}
      sending={drafts.sending.has(draft.id)}
      failed={drafts.refused.get(draft.id)}
      unkept={drafts.unkept.has(draft.id)}
      close={close}
    />
  );
}
