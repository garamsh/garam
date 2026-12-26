import { block } from "../editor/blocks";
import type { Word } from "../env/words";
import type { T } from "../env/env";
import type { Block, BlockType } from "../port/model";

// The templates every Cowork has. They are data of the screens and are
// stored nowhere else; their words are the app's, as every word is.
export interface BuiltinTemplate {
  id: `builtin:${"meeting" | "todo" | "project" | "folder" | "weekly"}`;
  name: Word;
  // What its card says it is for.
  about: Word;
  // The lines it writes, each with its words; none leaves the body as
  // it is.
  lines: [BlockType, Word?][];
  // What the page becomes beside its lines: a table or a board of the
  // pages inside it, which have a status, an assignee and a due date as
  // every page's children do, or a folder.
  makes?: "table" | "board" | "folder";
}

export const BUILTIN_TEMPLATES: BuiltinTemplate[] = [
  {
    id: "builtin:meeting",
    name: "template.meeting",
    about: "template.meeting.about",
    lines: [
      ["p", "template.meeting.who"],
      ["h2", "template.meeting.agenda"],
      ["p"],
      ["h2", "template.decisions"],
      ["p"],
      ["h2", "template.meeting.todos"],
      ["todo"],
    ],
  },
  {
    id: "builtin:project",
    name: "template.project",
    about: "template.project.about",
    lines: [
      ["h2", "template.project.goals"],
      ["p"],
      ["h2", "template.project.scope"],
      ["p"],
      ["h2", "template.project.schedule"],
      ["p"],
      ["h2", "template.decisions"],
      ["p"],
    ],
    makes: "board",
  },
  {
    id: "builtin:folder",
    name: "template.folder",
    about: "template.folder.about",
    lines: [],
    makes: "folder",
  },
  {
    id: "builtin:weekly",
    name: "template.weekly",
    about: "template.weekly.about",
    lines: [
      ["h2", "template.weekly.done"],
      ["p"],
      ["h2", "template.weekly.next"],
      ["p"],
      ["h2", "template.weekly.blocked"],
      ["p"],
    ],
  },
  // Behind "see all".
  {
    id: "builtin:todo",
    name: "template.todo",
    about: "template.todo.about",
    lines: [],
    makes: "table",
  },
];

export const templateLines = (
  template: BuiltinTemplate,
  t: T,
  by: string,
): Block[] =>
  template.lines.map(([type, word]) =>
    block(
      type,
      by,
      word ? t(word) : "",
      type === "todo" ? { checked: false } : {},
    ),
  );
