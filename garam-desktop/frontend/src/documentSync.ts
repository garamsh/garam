import { Events } from "@wailsio/runtime";
import * as Y from "yjs";

import { DocumentService } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as document from "../bindings/github.com/garamsh/garam/garam-desktop/internal/document";

// The events the core sends of documents, which internal/app spells
// too.
export const DOCUMENT_UPDATE = "document-update";
export const DOCUMENT_CHANGED = "document-changed";

// An update to a document's content, as the core sends it: Yjs bytes
// in base64, made by the editor of session, empty for the hub's own
// change.
export interface DocumentUpdated {
  document: string;
  update: string;
  session: string;
}

// What a page's editor exchanges with the hub to edit a document live
// (ADR-0228). hubDocumentLink is it.
export interface DocumentLink {
  join(id: string): Promise<document.Session>;
  push(session: string, update: string): Promise<void>;
  leave(session: string): Promise<void>;
  // Calls see with every update the hub sends, until the answered stop
  // is called.
  updates(see: (u: DocumentUpdated) => void): () => void;
}

// The hub's documents, through the bindings and the core's events.
export const hubDocumentLink: DocumentLink = {
  join: async (id) => await DocumentService.JoinDocument(id),
  push: async (session, update) => {
    await DocumentService.PushDocumentUpdate(session, update);
  },
  leave: async (session) => {
    await DocumentService.LeaveDocument(session);
  },
  updates: (see) =>
    Events.On(DOCUMENT_UPDATE, (event) => see(event.data as DocumentUpdated)),
};

// A document joined for live editing: the Y.Doc an editor binds to,
// whose Y.Text "content" is the document's text, kept in step with the
// hub and every other editor.
export interface SyncedDocument {
  doc: Y.Doc;
  text: Y.Text;
  // What the owner may do here: edit, or only suggest.
  level: document.Level;
  // The version the content was at when joined.
  version: number;
  // Ends the session, which records the edits made as a version.
  leave(): Promise<void>;
}

// The origin of what the hub sends, so it is not sent back.
const HUB = Symbol("hub");

// syncDocument joins the document id: it starts from the hub's state,
// applies every update the other editors make, and pushes each local
// change. A push the hub refuses has ended the session; failed is told,
// and the editor joins again to go on from the hub's state.
export async function syncDocument(
  link: DocumentLink,
  id: string,
  failed: (err: unknown) => void,
): Promise<SyncedDocument> {
  const doc = new Y.Doc();
  // An update sent while the join is answered may or may not be in the
  // state it answers; applying it again changes nothing.
  let session = "";
  const early: DocumentUpdated[] = [];
  const apply = (u: DocumentUpdated) => {
    if (u.document !== id || u.session === session) return;
    Y.applyUpdate(doc, fromBase64(u.update), HUB);
  };
  const stop = link.updates((u) => (session ? apply(u) : early.push(u)));
  let joined: document.Session;
  try {
    joined = await link.join(id);
  } catch (err) {
    stop();
    throw err;
  }
  if (joined.state) Y.applyUpdate(doc, fromBase64(joined.state), HUB);
  session = joined.id;
  early.forEach(apply);

  let pushing = Promise.resolve();
  doc.on("update", (update: Uint8Array, origin: unknown) => {
    if (origin === HUB) return;
    const sent = toBase64(update);
    pushing = pushing.then(() => link.push(session, sent).catch(failed));
  });
  return {
    doc,
    text: doc.getText("content"),
    level: joined.level,
    version: joined.version,
    leave: async () => {
      stop();
      await pushing;
      doc.destroy();
      await link.leave(session);
    },
  };
}

function fromBase64(s: string): Uint8Array {
  return Uint8Array.from(atob(s), (c) => c.charCodeAt(0));
}

function toBase64(bytes: Uint8Array): string {
  let s = "";
  for (const b of bytes) s += String.fromCharCode(b);
  return btoa(s);
}
