import type { ReplyStore } from "../port/port";

// A file page as the screens draw it (ADR-0387 decisions 1 and 4): the
// type is the one the server read from its bytes.
export interface FileAbout {
  page: string;
  name: string;
  type: string;
  size: number;
  version: number;
}

// The room for files (ADR-0387 decision 2), in bytes.
export interface FileRoom {
  // False where no file can be kept at all.
  usable: boolean;
  // The most one file may be.
  fileLimit: number;
  left: number;
  // What deleted files still take and will give back, and when the
  // first of it does.
  returning: number;
  returnsAt?: number;
}

// A new page under `parent`, or the next version of the file of `page`.
export type UploadTarget =
  { parent: string } | { page: string; version: number };

export interface UploadStart {
  name: string;
  size: number;
  target: UploadTarget;
}

export interface Upload {
  id: string;
  size: number;
  partSize: number;
  // The numbers of the parts kept, from 0.
  parts: number[];
}

// What a refused call of a FilePort rejects with, beside its message:
// the status and code of `CoworkPort`'s errors, and what garam says
// with `cowork.file_size` and `cowork.files_full`.
export interface FileRefusal extends Error {
  status?: number;
  code?: string;
  limit?: number;
  left?: number;
  returning?: number;
  returnsAt?: number;
  // How long the server says to wait before the same call, in ms.
  retryAfter?: number;
}

// The one way the screens and their renderers reach the bytes of a file
// (ADR-0387 decision 5). Its ReplyStore keeps the ID of an upload that
// is not finished, so that the same file chosen again goes on.
export interface FilePort extends ReplyStore {
  // Null where the page holds no file.
  about(page: string): Promise<FileAbout | null>;
  // An address of the file's bytes that answers a range, and that the
  // app's own page may fetch.
  readAddress(page: string): Promise<string>;
  // An address that shows the file apart from the app; absent where
  // the app has no such origin.
  viewAddress?(page: string): Promise<string>;
  // Saves the file to the person's device.
  download(page: string): Promise<void>;
  room(): Promise<FileRoom>;
  // The pages under `parent`, its files among them, in their order: read
  // before the order of files sent into a folder is mended.
  listChildren(parent: string): Promise<string[]>;
  // Puts the page under `parent` right after `after`, one of its pages,
  // or first where `after` is empty: what mends that order.
  movePage(page: string, parent: string, after: string): Promise<void>;

  startUpload(start: UploadStart): Promise<Upload>;
  // Rejects once `signal` aborts.
  putPart(
    upload: string,
    part: number,
    bytes: Blob,
    signal: AbortSignal,
  ): Promise<void>;
  getUpload(upload: string): Promise<Upload>;
  // Makes the page or its version; asked again, answers the same one.
  finishUpload(upload: string): Promise<FileAbout>;
  cancelUpload(upload: string): Promise<void>;
}
