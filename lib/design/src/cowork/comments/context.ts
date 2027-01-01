import { createContext, useContext } from "react";

// A task that is begun from a comment: what it is called, and the
// comment, by its place in garam.
export interface FromComment {
  // The comment's words, a line for each of its lines.
  text: string;
  origin: string;
  // The line the words are in; absent for one about the page.
  block?: string;
}

// What the page's comments and its lines, which the app draws between
// them, ask of each other.
export interface CommentLink {
  // Begins a conversation on some words; absent where the person may
  // not comment, or an old version is shown.
  begin?: (words: Range) => void;
  // The lines say how a task is begun in them, for as long as they can
  // be written.
  takeTasks: (begin: ((from: FromComment) => void) | null) => void;
}

const LinkContext = createContext<CommentLink | null>(null);

export const CommentLinkProvider = LinkContext.Provider;
export const useCommentLink = () => useContext(LinkContext);
