import type { ReactNode, Ref } from "react";

import {
  inboxHeadAction,
  InboxDetailHead,
  OrgBadge,
} from "../components/inbox";
import type { Stage } from "../cowork/port/model";
import { TaskFrame } from "../cowork/task/task-frame";
import { Button } from "../ui/button";
import type { RowLink } from "./row";
import { StageGlyph } from "./stage-glyph";

// A button of the head: it leads to an address, drawn with the app's
// link, or does what the app does.
export interface PaneAction {
  key: string;
  label: string;
  run?: () => void;
  href?: string;
  link?: RowLink;
  disabled?: boolean;
}

// A task read beside the list: whom it is with and what can be done at
// the head, how it begins and what it asks in the middle, the box for
// words at the foot. The app reads all of it and places the questions.
export function InboxTaskPane({
  avatar,
  name,
  organization,
  lead,
  actions,
  beginning,
  stage,
  title,
  state,
  headingRef,
  children,
  after,
  problem,
  foot,
}: {
  avatar: ReactNode;
  name: string;
  // Said where it is not already the name.
  organization?: string;
  // What stands before the head's buttons.
  lead?: ReactNode;
  actions: readonly PaneAction[];
  beginning?: string;
  stage: Stage;
  title: string;
  // The stage, as it is called.
  state: string;
  headingRef?: Ref<HTMLHeadingElement>;
  // The questions.
  children?: ReactNode;
  // What follows the task's card.
  after?: ReactNode;
  // Why what was last asked for did not happen.
  problem?: string;
  foot?: ReactNode;
}) {
  return (
    <article className="flex min-h-0 min-w-0 flex-1 flex-col">
      <InboxDetailHead
        avatar={avatar}
        name={name}
        affiliation={
          organization &&
          organization !== name && <OrgBadge name={organization} />
        }
      >
        {lead}
        {actions.map(({ key, label, run, href, link: Link, disabled }) => (
          <Button
            key={key}
            asChild={!!(href && Link)}
            variant="outline"
            size="sm"
            className={inboxHeadAction}
            disabled={disabled}
            onClick={run}
          >
            {href && Link ? <Link href={href}>{label}</Link> : label}
          </Button>
        ))}
      </InboxDetailHead>
      <div className="flex min-h-0 flex-1 flex-col overflow-y-auto px-8 py-9 max-md:px-4">
        {beginning && (
          <p className="mb-6 max-w-159 shrink-0 text-read wrap-anywhere whitespace-pre-line text-foreground/90">
            {beginning}
          </p>
        )}
        <div className="shrink-0 wrap-anywhere">
          <TaskFrame
            stage={stage}
            mark={<StageGlyph stage={stage} />}
            title={title}
            state={state}
            headingRef={headingRef}
          >
            {children}
          </TaskFrame>
        </div>
        {after}
        {problem && (
          <p role="alert" className="mt-3 text-xs text-destructive">
            {problem}
          </p>
        )}
      </div>
      <div className="shrink-0 px-8 pb-7 max-md:px-4">{foot}</div>
    </article>
  );
}
