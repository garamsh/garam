// The functions the desktop core calls on a document's Yjs state
// (ADR-0228). Every state and update is a Uint8Array in Yjs's update
// encoding; the Go adapter converts at the boundary. A document's
// content is the Y.Text named "content", and an index into it counts
// UTF-16 code units, as a JavaScript string does.
import * as Y from "yjs";

const FIELD = "content";

// Documents the core edits, and tests drive as editors would. Each is
// held in this engine until closed.
const docs = new Map();
let nextHandle = 1;

function doc(handle) {
  const d = docs.get(handle);
  if (!d) throw new Error("no document " + handle);
  return d;
}

globalThis.engine = {
  open(state) {
    const d = new Y.Doc();
    if (state && state.length > 0) Y.applyUpdate(d, state);
    const handle = nextHandle++;
    docs.set(handle, d);
    return handle;
  },
  close(handle) {
    const d = docs.get(handle);
    if (d) d.destroy();
    docs.delete(handle);
  },
  // apply merges an update, throwing on bytes Yjs cannot decode.
  apply(handle, update) {
    Y.applyUpdate(doc(handle), update);
  },
  state: (handle) => Y.encodeStateAsUpdate(doc(handle)),
  stateVector: (handle) => Y.encodeStateVector(doc(handle)),
  // snapshot answers the encoded snapshot of the state: its state vector
  // and the delete set, which tell what a text held at this moment.
  snapshot: (handle) => Y.encodeSnapshot(Y.snapshot(doc(handle))),
  text: (handle) => doc(handle).getText(FIELD).toString(),
  // edit applies a delta of retain, delete and insert operations, as a
  // JSON array, in one transaction, and answers the update it made.
  edit(handle, deltaJSON) {
    const d = doc(handle);
    const before = Y.encodeStateVector(d);
    const text = d.getText(FIELD);
    const delta = JSON.parse(deltaJSON);
    let length = 0;
    for (const op of delta) length += (op.retain || 0) + (op.delete || 0);
    if (length > text.length) throw new Error("the delta reaches past the content");
    d.transact(() => text.applyDelta(delta));
    return Y.encodeStateAsUpdate(d, before);
  },
};
