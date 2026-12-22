import { act, cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { env, mount } from "../../../testing/cowork";
import { CoworkProvider, type CoworkEnv } from "../../env/env";
import type { ReplyStore } from "../../port/port";
import { Composer } from "../composer";
import { forgetUnsent } from "../unsent";

const store = () =>
  ({
    readReply: vi.fn(async () => ""),
    keepReply: vi.fn(async () => {}),
    dropReply: vi.fn(async () => {}),
  }) satisfies ReplyStore;
const send = vi.fn(async () => true);

const box = (kept?: ReplyStore) => (
  <Composer
    about="reply/t"
    store={kept}
    label="write"
    sendLabel="send"
    send={send}
  />
);
const open = (signedIn: CoworkEnv["signedIn"], kept?: ReplyStore) =>
  mount(box(kept), { signedIn });
const field = () => screen.getByRole("textbox", { name: "write" });

const anna = { person: "anna", org: "team" };
const bora = { person: "bora", org: "team" };

describe("what is written and not sent", () => {
  beforeEach(() => {
    forgetUnsent();
    send.mockClear();
  });

  it("is there again for whoever wrote it, and for nobody else", async () => {
    open(anna);
    await userEvent.type(field(), "for the team");
    cleanup();
    open(bora);
    expect(field()).toHaveValue("");
    await userEvent.type(field(), "{Enter}");
    expect(send).not.toHaveBeenCalled();
    cleanup();
    open({ ...anna, org: "other" });
    expect(field()).toHaveValue("");
    cleanup();
    open(anna);
    expect(field()).toHaveValue("for the team");
  });

  it("changes with the account under an open box", async () => {
    const { rerender } = open(anna);
    await userEvent.type(field(), "for the team");
    rerender(
      <CoworkProvider env={{ ...env, signedIn: undefined }}>
        {box()}
      </CoworkProvider>,
    );
    expect(field()).toHaveValue("");
    rerender(
      <CoworkProvider env={{ ...env, signedIn: bora }}>{box()}</CoworkProvider>,
    );
    await act(async () => {});
    expect(field()).toHaveValue("");
  });

  it("is kept in the app's store by who wrote it", async () => {
    const kept = store();
    open(anna, kept);
    await userEvent.type(field(), "a");
    expect(kept.readReply).toHaveBeenCalledWith("anna team reply/t");
    expect(kept.keepReply).toHaveBeenCalledWith("anna team reply/t", "a");
    await userEvent.type(field(), "{Enter}");
    await waitFor(() =>
      expect(kept.dropReply).toHaveBeenCalledWith("anna team reply/t"),
    );
  });

  it("is neither kept nor shown while nobody knows who writes", async () => {
    const kept = store();
    kept.readReply.mockResolvedValue("someone's");
    const { rerender } = open(undefined, kept);
    await userEvent.type(field(), "early");
    await act(async () => {});
    expect(field()).toHaveValue("early");
    expect(kept.readReply).not.toHaveBeenCalled();
    expect(kept.keepReply).not.toHaveBeenCalled();
    // What is in the box stays as it is known who writes in it.
    rerender(
      <CoworkProvider env={{ ...env, signedIn: anna }}>
        {box(kept)}
      </CoworkProvider>,
    );
    await waitFor(() => expect(field()).toHaveValue("early"));
    cleanup();
    open(undefined, kept);
    expect(field()).toHaveValue("");
  });

  it("is gone once the person has signed out", async () => {
    open(anna);
    await userEvent.type(field(), "for the team");
    cleanup();
    forgetUnsent();
    open(anna);
    expect(field()).toHaveValue("");
  });

  it("is not brought back by a read that began before signing out", async () => {
    const kept = store();
    let answer = (_: string) => {};
    kept.readReply.mockImplementation(
      () => new Promise<string>((done) => (answer = done)),
    );
    open(anna, kept);
    forgetUnsent();
    await act(async () => answer("old words"));
    expect(field()).toHaveValue("");
  });
});
