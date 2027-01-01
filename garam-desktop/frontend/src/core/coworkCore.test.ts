import { lookOfAnswer, parseBotLook } from "@garam/design/lib/bot-look";
import { expect, test, vi } from "vitest";

import { ParticipantService } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import { Kind } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";
import { coworkCore } from "./coworkCore";

// The task screens draw a bot from this list, and the chat from the
// hub's own: both must come to one face.
test("a bot of this PC carries the look the chat draws it with", async () => {
  const look = JSON.stringify({
    color: "teal",
    head: "antenna",
    face: null,
    tool: "magnifier",
  });
  vi.spyOn(ParticipantService, "Participants").mockResolvedValue([
    { id: "mina", name: "Mina", kind: Kind.KindBot, role: "", look },
    { id: "bare", name: "Bare", kind: Kind.KindBot, role: "", look: "" },
  ] as never);

  const [mina, bare] = await coworkCore.coworkSpace("").people();

  expect(lookOfAnswer(mina!.look!, "mina")).toEqual(parseBotLook(look, "mina"));
  // One with none saved is left to the look its ID picks, as in chat.
  expect(bare!.look).toBeUndefined();
});
