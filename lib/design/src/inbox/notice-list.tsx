import type { ReactNode } from "react";

import { InboxGroupHeading, InboxRule } from "../components/inbox";
import { StageIcon } from "../cowork/task/stage";

export interface ListedRow {
  key: string;
  // Waits for the person, and stands above the rest.
  needsYou?: boolean;
  row: ReactNode;
}

/**
 * A list of the Inbox's rows: those that need the person first, under
 * their own heading, and the rest under another.
 */
export function NoticeList({
  label,
  rows,
  loading,
  empty,
  headings,
  more,
}: {
  // What the list is called.
  label: string;
  // None until the first read answers.
  rows?: readonly ListedRow[];
  loading?: ReactNode;
  empty?: string;
  headings?: { needsYou: string; earlier: string };
  // What stands after the rows, such as a way to older ones.
  more?: ReactNode;
}) {
  return (
    <ul aria-label={label} className="flex flex-col">
      {!rows && loading && <li className="px-2">{loading}</li>}
      {rows?.length === 0 && empty && (
        <li className="px-3 py-2 text-sm text-muted-foreground">{empty}</li>
      )}
      {rows?.map((one, index) => {
        const first = index === 0 || !!rows[index - 1].needsYou;
        const head =
          headings &&
          (one.needsYou
            ? index === 0 && headings.needsYou
            : first && headings.earlier);
        return (
          <li key={one.key}>
            {head && (
              <>
                {index > 0 && <InboxRule />}
                <InboxGroupHeading
                  icon={one.needsYou && <StageIcon stage="yours" />}
                  label={head}
                  yours={one.needsYou}
                />
              </>
            )}
            {one.row}
          </li>
        );
      })}
      {more}
    </ul>
  );
}

// An Inbox with nothing in it: one line in the middle, where the lists
// and the reading pane would stand.
export function InboxEmpty({ line }: { line: string }) {
  return (
    <p
      role="note"
      className="flex flex-1 items-center justify-center p-7 text-sm text-muted-foreground"
    >
      {line}
    </p>
  );
}
