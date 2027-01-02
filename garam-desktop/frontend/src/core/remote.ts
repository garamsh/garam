// What the page asks of the core about the devices of remote use
// (ADR-0447). Whether remote use is shown at all is garam's answer.
import type {
  RemoteApproval,
  RemoteKind,
  RemotePort,
  RemoteStatus,
} from "@garam/design/settings/remote-port";

import { Events } from "@wailsio/runtime";

import { RemoteScreenService } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as app from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";

const approval = (a: app.RemoteApproval): RemoteApproval => ({
  id: a.ID,
  side: a.Side as RemoteApproval["side"],
  way: a.Way as RemoteApproval["way"],
  step: a.Step as RemoteApproval["step"],
  qr: a.QR ?? [],
  number: a.Number,
  other: a.Other
    ? {
        name: a.Other.Name,
        kind: a.Other.Kind as RemoteKind,
        role: a.Other.Role as NonNullable<RemoteApproval["other"]>["role"],
      }
    : undefined,
  reason: a.Reason,
  ends: a.Ends,
});

const status = (s: app.RemoteStatus): RemoteStatus => ({
  on: s.On,
  stopped: s.Stopped,
  listed: s.Listed,
  name: s.Name,
  devices: (s.Devices ?? []).map((d) => ({
    id: d.ID,
    name: d.Name,
    kind: d.Kind as RemoteKind,
    self: d.Self,
    added: d.Added,
    by: d.By,
    fresh: d.New,
  })),
  problem: s.Problem,
  clockWrong: s.ClockWrong,
});

export const remoteCore: RemotePort & {
  offered(): Promise<boolean>;
  onAccount(changed: () => void): () => void;
} = {
  requests: {
    request: async () => {
      const found = await RemoteScreenService.Request();
      return found
        ? { id: found.ID, name: found.Name, on: found.On }
        : undefined;
    },
    onRequest: (changed) => Events.On("remote-far-changed", () => changed()),
    accept: async (id) => approval(await RemoteScreenService.AcceptRequest(id)),
    close: async (id, never) => {
      await RemoteScreenService.CloseRequest(id, never);
    },
    takes: async () => await RemoteScreenService.TakesRequests(),
    take: async (take) => {
      await RemoteScreenService.TakeRequests(take);
    },
  },
  offered: async () => await RemoteScreenService.Offered(),
  onAccount: (changed) => Events.On("remote-account-changed", () => changed()),
  status: async () => status(await RemoteScreenService.Status()),
  elsewhere: async () => await RemoteScreenService.Elsewhere(),
  approvable: async () => await RemoteScreenService.Approvable(),
  turnOn: async () => {
    await RemoteScreenService.TurnOn();
  },
  startAnew: async () => {
    await RemoteScreenService.StartAnew();
  },
  turnOff: async () => {
    await RemoteScreenService.TurnOff();
  },
  goOn: async () => {
    await RemoteScreenService.GoOn();
  },
  add: async (kind) => approval(await RemoteScreenService.Add(kind)),
  join: async () => approval(await RemoteScreenService.Join()),
  approval: async () => {
    const found = await RemoteScreenService.Approval();
    return found ? approval(found) : undefined;
  },
  typeNumber: async (id, number) =>
    approval(await RemoteScreenService.TypeNumber(id, number)),
  confirm: async (id) => approval(await RemoteScreenService.Confirm(id)),
  cancel: async () => {
    await RemoteScreenService.Cancel();
  },
  remove: async (id) => {
    await RemoteScreenService.Remove(id);
  },
  seen: async (id) => {
    await RemoteScreenService.Seen(id);
  },
};

export type RemoteCalls = typeof remoteCore;

// The bots of the owner's other PCs, and the chats with them. A field
// that lists nothing answers an empty list, never null.
export const remoteFarCore = {
  // Says that the other PCs' lists are on the screen, which keeps them
  // saying what they have for a minute. Not to be called on a change.
  show: async () => {
    await RemoteScreenService.ShowFars();
  },
  fars: async () => (await RemoteScreenService.Fars()) ?? [],
  lost: async () => (await RemoteScreenService.LostFar()) ?? [],
  forgetLost: async (word: string) => {
    await RemoteScreenService.ForgetLostFar(word);
  },
  open: async (pc: string, chat: string, bot: string) =>
    await RemoteScreenService.OpenFar(pc, chat, bot),
  held: async (pc: string, chat: string, bot: string) =>
    await RemoteScreenService.HeldFar(pc, chat, bot),
  older: async (pc: string, chat: string) => {
    await RemoteScreenService.OlderFar(pc, chat);
  },
  rest: async (pc: string, chat: string, id: string) => {
    await RemoteScreenService.RestFar(pc, chat, id);
  },
  read: async (pc: string, chat: string, place: number) => {
    await RemoteScreenService.ReadFar(pc, chat, place);
  },
  write: async (pc: string, chat: string, bot: string, text: string) => {
    await RemoteScreenService.WriteFar(pc, chat, bot, text);
  },
  answer: async (pc: string, card: string, digest: string, pick: string) => {
    await RemoteScreenService.AnswerFar(pc, card, digest, pick);
  },
  takeBack: async (pc: string, word: string) => {
    await RemoteScreenService.TakeBackFar(pc, word);
  },
  // Calls changed as what a PC said, or what was said to it, changes.
  onChange: (changed: () => void) =>
    Events.On("remote-far-changed", () => changed()),
};

export type RemoteFarCalls = typeof remoteFarCore;

// The core's part of remote use; absent, Settings offers no screen and no
// other PC's bot is shown.
// The app binds nothing of it on a Mac or on Windows (ADR-0488), so the
// page has no part to call there.
export const remotePartOn = (
  platform: string,
): { remote?: RemoteCalls; remoteFar?: RemoteFarCalls } =>
  /^(Mac|Win)/.test(platform)
    ? {}
    : { remote: remoteCore, remoteFar: remoteFarCore };

export const remotePart = remotePartOn(navigator.platform);
