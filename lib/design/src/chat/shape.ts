// The sizes of an open chat that the web and the desktop both draw: its
// head, the column its messages stand in and the place where one is
// written.

export const chatHead =
  "flex h-18 shrink-0 items-center gap-3 border-b px-8 max-md:h-15 max-md:gap-2.5 max-md:pr-1.5 max-md:pl-0";

// The face of whom the chat is with, in its head.
export const CHAT_FACE = 38;

// What holds that face, which a phone draws at 36px.
export const chatFace = "flex shrink-0 max-md:[zoom:calc(36/38)]";

export const chatColumn =
  "mx-auto flex w-full max-w-184 flex-col gap-3.5 py-8.5 max-md:py-4.5";

export const chatFoot =
  "mx-auto w-full max-w-204 shrink-0 px-10 pb-6 max-md:px-3 max-md:pb-3";
