import { lookOfAnswer, parseBotLook } from "@garam/design/lib/bot-look";
import { expect, test, vi } from "vitest";

import {
  ParticipantService,
  WorkTaskService,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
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
  vi.spyOn(WorkTaskService, "OwnName").mockResolvedValue("");

  const [mina, bare] = await coworkCore.coworkSpace("").people();

  expect(lookOfAnswer(mina!.look!, "mina")).toEqual(parseBotLook(look, "mina"));
  // One with none saved is left to the look its ID picks, as in chat.
  expect(bare!.look).toBeUndefined();
});

// Who last edited a page, and whom a task of the person's own is given
// to, are both named from this list.
test.each([
  ["as they are signed in", async () => "Jimin", "Jimin"],
  ["as this PC does where nobody is signed in", async () => "", "tester"],
  [
    "as this PC does where the name is not read",
    async () => {
      throw new Error("no core");
    },
    "tester",
  ],
])("names the person %s, and no one else", async (_, ownName, name) => {
  vi.spyOn(ParticipantService, "Participants").mockResolvedValue([
    { id: "owner", name: "tester", kind: Kind.KindPerson, role: "", look: "" },
    { id: "mina", name: "Mina", kind: Kind.KindBot, role: "", look: "" },
    { id: "org", name: "Acme", kind: Kind.KindPerson, role: "", look: "" },
  ] as never);
  vi.spyOn(WorkTaskService, "OwnName").mockImplementation(ownName as never);

  const people = await coworkCore.coworkSpace("").people();

  expect(people.map((one) => one.name)).toEqual([name, "Mina", "Acme"]);
});
