/**
 * The documents a person picks from their own device to bring into the
 * organization (ADR-0285): a file's extension says its format, its name
 * its title. A file that is none of the four formats, or is longer than
 * a document may be, is left out and said.
 */
export type ImportedFile = {
  title: string;
  format: "md" | "html" | "txt" | "canvas";
  content: string;
};

/** What a document's content may hold, in UTF-16 units at most. */
const MAX_BYTES = 131072;

const FORMATS: Record<string, ImportedFile["format"]> = {
  md: "md",
  markdown: "md",
  html: "html",
  htm: "html",
  txt: "txt",
  canvas: "canvas",
};

/** The extensions the picker offers, for its `accept`. */
export const IMPORT_ACCEPT = Object.keys(FORMATS)
  .map((ext) => `.${ext}`)
  .join(",");

/** The format a file name's extension names, if it names one. */
export function formatOfName(name: string): ImportedFile["format"] | undefined {
  const dot = name.lastIndexOf(".");
  return dot < 0 ? undefined : FORMATS[name.slice(dot + 1).toLowerCase()];
}

/** The title a file name gives: the name without its extension. */
export function titleOfName(name: string): string {
  const dot = name.lastIndexOf(".");
  return (dot > 0 ? name.slice(0, dot) : name).trim().slice(0, 200);
}

/** Reads the files, answering the documents and the names left out. */
export async function readImports(
  files: readonly File[],
): Promise<{ documents: ImportedFile[]; left: string[] }> {
  const documents: ImportedFile[] = [];
  const left: string[] = [];
  for (const file of files) {
    const format = formatOfName(file.name);
    const title = titleOfName(file.name);
    if (!format || !title || file.size > MAX_BYTES) {
      left.push(file.name);
      continue;
    }
    documents.push({ title, format, content: await file.text() });
  }
  return { documents, left };
}
