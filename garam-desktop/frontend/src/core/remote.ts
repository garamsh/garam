// What the page asks of the core about the devices of remote use
// (ADR-0447). Only a build that has remote use answers.
import type {
  RemoteApproval,
  RemoteKind,
  RemotePort,
  RemoteStatus,
} from "@garam/design/settings/remote-port";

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
  web: s.Web,
  name: s.Name,
  devices: (s.Devices ?? []).map((d) => ({
    id: d.ID,
    name: d.Name,
    kind: d.Kind as RemoteKind,
    self: d.Self,
    added: d.Added,
    by: d.By,
    fresh: d.New,
    left: d.Left,
    released: d.Released,
  })),
  problem: s.Problem,
  clockWrong: s.ClockWrong,
});

export const remoteCore: RemotePort & { built(): Promise<boolean> } = {
  built: async () => await RemoteScreenService.Built(),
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
  serveWeb: async (on) => {
    await RemoteScreenService.ServeWeb(on);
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

// The core's part of remote use; absent, Settings offers no screen.
export const remotePart: { remote?: RemoteCalls } = { remote: remoteCore };
