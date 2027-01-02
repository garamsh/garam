import { LinuxService } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";

// How far the separate space bots work in on a Mac is (ADR-0477).
export interface Status {
  // "notReady", "downloading", "starting", "ready", "failed", "full" or
  // "removing".
  state: string;
  got: number;
  total: number;
  reason: string;
  download: number;
  need: number;
  more: number;
  // While starting or up: garam's programs in that space are from before
  // this app.
  older: boolean;
  // While the space is up: "low" where the disk has less free than is
  // kept, so that no bot starts new work, "held" where the bots are
  // stopped for want of room, and "" otherwise.
  short: string;
  stuck: boolean;
  left: string[] | null;
}

export interface Holds {
  work: number;
  logins: number;
  system: number;
  organizations: number;
}

export interface OldLogins {
  name: string;
  at: string;
  bytes: number;
}

// The largest size of the disk the bots work on, in bytes. size is 0
// where there is none.
export interface Disk {
  size: number;
  choices: number[] | null;
  growing: boolean;
}

// The page's hold on that space.
export interface LinuxPort {
  status: () => Promise<Status>;
  setUp: () => Promise<void>;
  cancel: () => Promise<void>;
  // "on", "off", "blocked" or "notSetUp".
  login: () => Promise<string>;
  setLogin: (on: boolean) => Promise<void>;
  openLoginSettings: () => Promise<void>;
  holds: () => Promise<Holds>;
  removeAll: () => Promise<void>;
  disk: () => Promise<Disk>;
  grow: (size: number) => Promise<void>;
  signInAnew: () => Promise<void>;
  oldLogins: () => Promise<OldLogins[]>;
  removeOldLogins: (name: string) => Promise<void>;
}

export const linux: LinuxPort = {
  status: async () => await LinuxService.Status(),
  setUp: async () => await LinuxService.SetUp(),
  cancel: async () => await LinuxService.Cancel(),
  login: async () => await LinuxService.Login(),
  setLogin: async (on) => await LinuxService.SetLogin(on),
  openLoginSettings: async () => await LinuxService.OpenLoginSettings(),
  holds: async () => await LinuxService.Holds(),
  removeAll: async () => await LinuxService.RemoveAll(),
  disk: async () => await LinuxService.Disk(),
  grow: async (size) => await LinuxService.Grow(size),
  signInAnew: async () => await LinuxService.SignInAnew(),
  oldLogins: async () =>
    ((await LinuxService.OldLogins()) ?? []).map((old) => ({
      ...old,
      at: String(old.at),
    })),
  removeOldLogins: async (name) => await LinuxService.RemoveOldLogins(name),
};
