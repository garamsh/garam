import type { ReactNode } from "react";

import type { Head } from "./Head";

// The Teams menu's "People and bots" tab: the app's teams, or the
// person's own bots, under the frame's head.
export function TeamPeople({
  head,
  today,
  action,
}: {
  head: Head;
  // What the screen offers beside the name.
  action?: ReactNode;
  // The screen the old menus show for this.
  today: ReactNode;
}) {
  return (
    <>
      {head(action)}
      <div className="flex min-h-0 flex-1 flex-col">{today}</div>
    </>
  );
}
