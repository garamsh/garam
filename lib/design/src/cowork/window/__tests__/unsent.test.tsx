import { act, cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { env, mount } from "../../../testing/cowork";
import { CoworkProvider, type CoworkEnv } from "../../env/env";
import type { ReplyStore } from "../../port/port";
import { Composer } from "../composer";
import { forgetUnsent, useUnsent } from "../unsent";

const store = () =>
  ({
    readReply: vi.fn(async () => ""),
    keepReply: vi.fn(async () => {}),
    dropReply: vi.fn(async () => {}),
  }) satisfies ReplyStore;
const send = vi.fn(async () => true);

function Box({ kept }: { kept?: ReplyStore }) {
  const { text, setText, unkept } = useUnsent("reply/t", kept);
  return (
    <>
      <Composer
        text={text}
        setText={setText}
        label="write"
        sendLabel="send"
        send={send}
      />
      {unkept && <p role="alert">not kept</p>}
    </>
  );
}
const box = (kept?: ReplyStore) => <Box kept={kept} />;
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
    // What the store held before is not dropped for it, nor it for that.
    await waitFor(() => expect(field()).toHaveValue("someone's\nearly"));
    expect(kept.keepReply).toHaveBeenLastCalledWith(
      "anna team reply/t",
      "someone's\nearly",
    );
    cleanup();
    open(undefined, kept);
    expect(field()).toHaveValue("");
  });

  it("adds what was written before it was known by whom to what they had", async () => {
    open(anna);
    await userEvent.type(field(), "before");
    cleanup();
    const { rerender } = open(undefined);
    await userEvent.type(field(), "after");
    rerender(
      <CoworkProvider env={{ ...env, signedIn: anna }}>{box()}</CoworkProvider>,
    );
    await waitFor(() => expect(field()).toHaveValue("before\nafter"));
  });

  it("says it was not kept, and tries again with the next letter", async () => {
    const kept = store();
    kept.keepReply.mockRejectedValueOnce(new Error("full"));
    open(anna, kept);
    await userEvent.type(field(), "a");
    expect(await screen.findByRole("alert")).toBeVisible();
    await userEvent.type(field(), "b");
    await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
    expect(field()).toHaveValue("ab");
  });

  it("is asked for again after a read that failed", async () => {
    const kept = store();
    kept.readReply.mockRejectedValueOnce(new Error("busy"));
    open(anna, kept);
    await act(async () => {});
    cleanup();
    kept.readReply.mockResolvedValueOnce("from before");
    open(anna, kept);
    await waitFor(() => expect(field()).toHaveValue("from before"));
  });

  it("is not written over what could not be read", async () => {
    const kept = store();
    kept.readReply.mockRejectedValue(new Error("busy"));
    open(anna, kept);
    await act(async () => {});
    await userEvent.type(field(), "a");
    expect(await screen.findByRole("alert")).toBeVisible();
    expect(kept.keepReply).not.toHaveBeenCalled();
    kept.readReply.mockResolvedValue("from before");
    await userEvent.type(field(), "b");
    await waitFor(() => expect(field()).toHaveValue("from before\nab"));
    expect(kept.keepReply).toHaveBeenLastCalledWith(
      expect.any(String),
      "from before\nab",
    );
    expect(screen.queryByRole("alert")).toBeNull();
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
    let answer: (text: string) => void = () => {};
    kept.readReply.mockImplementation(
      () => new Promise<string>((done) => (answer = done)),
    );
    open(anna, kept);
    forgetUnsent();
    await act(async () => answer("old words"));
    expect(field()).toHaveValue("");
  });
});
