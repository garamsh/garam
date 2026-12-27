import {
  Kind,
  type Participant,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";

// The names garam has for personal bots are the ids of this PC's, so a
// bot of this PC is shown by its own name and face.
export const ownBot = (participants: readonly Participant[], name: string) =>
  participants.find(
    (p) => p.kind === Kind.KindBot && !!p.harness && p.id === name,
  );
