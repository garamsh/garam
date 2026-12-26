import type { ComponentType } from "react";

import type { FileAbout, FilePort } from "./port";

export interface FileViewProps {
  file: FileAbout;
  port: FilePort;
  // Set in the large view, unset in a page.
  large: boolean;
  // Set in the preview a page draws it in, whose box it fills.
  framed?: boolean;
  // Says the page at the top of what is in sight, of how many.
  at?: (page: number, count: number) => void;
  // Says the file cannot be drawn: an error outside a render reaches
  // no error boundary.
  fail: () => void;
}

// One format's renderer (ADR-0387 decision 5). A new format is one
// entry and its test.
export interface Renderer {
  types: readonly string[];
  // Narrows the types to the names that match.
  names?: RegExp;
  // The most bytes it reads. A larger file is not drawn, unless the
  // renderer draws the start of one.
  reads: number;
  startOnly?: true;
  runs: "inPage" | "isolated";
  // Set for a picture or a PDF, which a page draws as a preview
  // (ADR-0437 decision 8): the height of the box it fills there.
  preview?: "h-49" | "h-90";
  load: () => Promise<ComponentType<FileViewProps>>;
}

const MiB = 1024 * 1024;

const CODE =
  /(\.(c|h|cc|cpp|hpp|cs|rs|go|java|kt|swift|py|rb|php|pl|lua|r|dart|scala|js|jsx|mjs|cjs|ts|tsx|css|scss|less|sh|bash|zsh|fish|ps1|sql|json|jsonc|ya?ml|toml|ini|xml|proto|tf|mk|gradle|vue|svelte)|(^|\/)(Makefile|Dockerfile))$/i;

const text = () => import("./renderers/text");

// The first entry that takes a file draws it.
export const RENDERERS: readonly Renderer[] = [
  {
    types: ["image/png", "image/jpeg", "image/gif", "image/webp"],
    reads: 50 * MiB,
    runs: "inPage",
    preview: "h-49",
    load: () => import("./renderers/picture").then((m) => m.Picture),
  },
  {
    types: ["application/pdf"],
    // Read by range as its pages come into sight.
    reads: Infinity,
    runs: "inPage",
    preview: "h-90",
    load: () => import("./renderers/pdf").then((m) => m.Pdf),
  },
  {
    types: ["text/html", "image/svg+xml"],
    reads: Infinity,
    runs: "isolated",
    load: () => import("./renderers/html").then((m) => m.Html),
  },
  {
    types: ["text/markdown"],
    reads: MiB,
    startOnly: true,
    runs: "inPage",
    load: () => import("./renderers/markdown").then((m) => m.Markdown),
  },
  {
    types: ["text/csv"],
    reads: 5 * MiB,
    startOnly: true,
    runs: "inPage",
    load: () => import("./renderers/csv").then((m) => m.Csv),
  },
  {
    types: ["text/plain", "application/json"],
    names: CODE,
    reads: MiB,
    startOnly: true,
    runs: "inPage",
    load: () => text().then((m) => m.Code),
  },
  {
    types: ["text/plain", "application/json"],
    reads: MiB,
    startOnly: true,
    runs: "inPage",
    load: () => text().then((m) => m.Text),
  },
  {
    types: ["video/mp4", "video/webm", "video/ogg"],
    // Read by range as it plays.
    reads: Infinity,
    runs: "inPage",
    load: () => import("./renderers/playback").then((m) => m.Video),
  },
  {
    types: ["audio/mpeg", "audio/mp4", "audio/webm", "audio/ogg", "audio/wav"],
    reads: Infinity,
    runs: "inPage",
    load: () => import("./renderers/playback").then((m) => m.Sound),
  },
];

export function rendererOf(
  renderers: readonly Renderer[],
  file: FileAbout,
): Renderer | undefined {
  const entry = renderers.find(
    (r) => r.types.includes(file.type) && (r.names?.test(file.name) ?? true),
  );
  if (entry && !entry.startOnly && file.size > entry.reads) return undefined;
  return entry;
}
