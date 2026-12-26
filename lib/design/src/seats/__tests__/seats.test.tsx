import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { AcceptSeatDialog } from "../accept-dialog";
import { ConfirmSeatDialog } from "../confirm-dialog";
import { SeatDraftDialog } from "../draft-dialog";
import { EndSeatDialog } from "../end-dialog";
import { type SeatsEnv, SeatsProvider } from "../env";
import { SeatRequest } from "../request";

// The words are their names, with what they are given after.
const env: SeatsEnv = {
  t: (word, values) =>
    values ? `${word} ${Object.values(values).join(" ")}` : word,
  why: (error) => (error as Error).message,
};

const show = (node: React.ReactNode) =>
  render(<SeatsProvider env={env}>{node}</SeatsProvider>);

const TERMS = { name: "Support", job: "Answers", instructions: "Be kind." };

describe("a seat's request", () => {
  it("shows the instructions whole and says where to accept", () => {
    show(<SeatRequest organization="Acme" when="Acme" terms={TERMS} />);

    expect(screen.getByText("Be kind.")).toBeInTheDocument();
    expect(screen.getByText("seat.request.onDesktop")).toBeInTheDocument();
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
    expect(screen.queryByText("seat.accept.codex")).not.toBeInTheDocument();
    expect(
      screen.getByText("seat.request.subject Acme Support"),
    ).toBeInTheDocument();
  });

  it("leaves out instructions that were not given", () => {
    show(
      <SeatRequest
        organization="Acme"
        when="Acme"
        terms={{ name: "Support", job: "Answers" }}
      />,
    );

    expect(screen.queryByText("seat.instructions")).not.toBeInTheDocument();
  });

  it("shows a change in one box, its lines marked, and a refusal's reason", async () => {
    show(
      <SeatRequest
        organization="Acme"
        when="Acme"
        before={{ ...TERMS, instructions: "Be kind.\nSign off." }}
        terms={{ ...TERMS, instructions: "Be brief.\nSign off." }}
        accept={() => {}}
        decline={() => Promise.reject(new Error("changed"))}
      />,
    );
    expect(screen.getAllByText("Sign off.")).toHaveLength(1);
    expect(
      screen.getByText("Be kind.").closest("[data-mark]"),
    ).toHaveTextContent("seat.change.removed");
    expect(
      screen.getByText("Be brief.").closest("[data-mark]"),
    ).toHaveTextContent("seat.change.added");

    await userEvent
      .setup()
      .click(screen.getByRole("button", { name: "seat.decline" }));

    expect(await screen.findByRole("alert")).toHaveTextContent("changed");
  });

  it("leads a browser to the app, and only then to where it is had", async () => {
    const decline = vi.fn(() => Promise.resolve());
    show(
      <SeatRequest
        organization="Acme"
        when="Acme"
        terms={TERMS}
        decline={decline}
        app={{ open: "garam://inbox/seat/acme/r1", download: "/download" }}
      />,
    );
    const open = screen.getByRole("link", { name: "seat.request.onApp" });
    expect(open).toHaveAttribute("href", "garam://inbox/seat/acme/r1");
    expect(
      screen.queryByRole("link", { name: "seat.request.download" }),
    ).not.toBeInTheDocument();
    const user = userEvent.setup();

    await user.click(open);
    expect(
      screen.getByRole("link", { name: "seat.request.download" }),
    ).toHaveAttribute("href", "/download");
    await user.click(screen.getByRole("button", { name: "seat.decline" }));

    expect(decline).toHaveBeenCalled();
  });
});

describe("accepting a seat", () => {
  const accounts = [
    {
      id: "a1",
      name: "Codex",
      subscription: true,
      models: [{ id: "m1", name: "One" }],
    },
  ];

  it("answers the bot, account and model chosen, and says the risk", async () => {
    const accept = vi.fn(() => Promise.resolve());
    const close = vi.fn();
    show(
      <AcceptSeatDialog
        organization="Acme"
        bots={[{ id: "b1", name: "Jin" }]}
        accounts={accounts}
        addAccount={() => {}}
        accept={accept}
        close={close}
      />,
    );
    expect(screen.getByText("seat.accept.codex")).toBeInTheDocument();
    expect(screen.getByText("seat.accept.reach")).toBeInTheDocument();
    const user = userEvent.setup();
    const more = screen.getByRole("button", { name: "seat.accept.more" });
    expect(screen.getByText("seat.accept.login")).not.toBeVisible();
    await user.click(more);
    expect(more).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByText("seat.accept.login")).toBeVisible();

    await user.click(screen.getByRole("combobox", { name: "seat.accept.bot" }));
    await user.click(screen.getByRole("option", { name: "Jin" }));
    await user.click(
      screen.getByRole("combobox", { name: "seat.accept.model" }),
    );
    await user.click(screen.getByRole("option", { name: "One" }));
    await user.click(
      screen.getByRole("button", { name: "seat.accept.action" }),
    );

    expect(accept).toHaveBeenCalledWith({
      bot: "b1",
      account: "a1",
      model: "m1",
    });
    expect(close).toHaveBeenCalledWith(true);
  });

  it("accepts nothing on a PC in developer mode", () => {
    show(
      <AcceptSeatDialog
        organization="Acme"
        bots={[]}
        accounts={accounts}
        developerMode
        addAccount={() => {}}
        accept={() => Promise.resolve()}
        close={() => {}}
      />,
    );

    expect(
      screen.getByRole("button", { name: "seat.accept.action" }),
    ).toBeDisabled();
  });

  it("draws no empty choice without an account, and leads to adding one", async () => {
    const addAccount = vi.fn();
    const accept = vi.fn(() => Promise.resolve());
    const drawn = (held: typeof accounts) => (
      <SeatsProvider env={env}>
        <AcceptSeatDialog
          organization="Acme"
          bots={[]}
          accounts={held}
          addAccount={addAccount}
          accept={accept}
          close={() => {}}
        />
      </SeatsProvider>
    );
    const view = render(drawn([]));
    const take = screen.getByRole("button", { name: "seat.accept.action" });
    expect(
      screen.queryByRole("combobox", { name: "seat.accept.account" }),
    ).toBeNull();
    expect(screen.getByText("seat.accept.noAccount")).toBeInTheDocument();
    expect(take).toBeDisabled();
    const user = userEvent.setup();
    await user.click(
      screen.getByRole("button", { name: "seat.accept.addAccount" }),
    );
    expect(addAccount).toHaveBeenCalled();

    // An account that came while the window was open is taken.
    view.rerender(drawn(accounts));
    expect(screen.queryByText("seat.accept.noAccount")).toBeNull();
    await user.click(take);
    expect(accept).toHaveBeenCalledWith({
      bot: "",
      account: accounts[0].id,
      model: "",
    });
  });
});

describe("confirming a seat's rights", () => {
  const rights = [
    { id: "r1", kind: "team" as const, name: "Sales", givable: true },
    { id: "r2", kind: "project" as const, name: "Shop", givable: true },
    { id: "r3", kind: "role" as const, name: "Billing", givable: false },
    { id: "r4", kind: "policy" as const, name: "Old", givable: true },
  ];

  it("gives the list as it is or less, and never what may not be given", async () => {
    const confirm = vi.fn(() => Promise.resolve());
    const read = () => Promise.resolve(rights);
    show(
      <ConfirmSeatDialog
        title="Ask"
        action="Send"
        members={[{ id: "u1", name: "Sam" }]}
        read={read}
        confirm={confirm}
        close={() => {}}
      />,
    );
    const user = userEvent.setup();
    expect(screen.getByRole("button", { name: "Send" })).toBeDisabled();

    await user.click(await screen.findByRole("checkbox", { name: /Shop/ }));
    expect(screen.getByRole("checkbox", { name: /Billing/ })).toBeDisabled();
    expect(screen.getByRole("checkbox", { name: /Old/ })).toBeDisabled();
    await user.click(screen.getByRole("combobox"));
    await user.click(screen.getByRole("option", { name: "Sam" }));
    await user.click(screen.getByRole("button", { name: "Send" }));

    expect(confirm).toHaveBeenCalledWith({ member: "u1", rights: ["r1"] });
  });

  it("confirms nothing while the list is unread", async () => {
    const read = () => Promise.reject(new Error("no"));
    show(
      <ConfirmSeatDialog
        title="Approve"
        action="Send"
        read={read}
        confirm={() => Promise.resolve()}
        close={() => {}}
      />,
    );

    expect(await screen.findByRole("alert")).toHaveTextContent("no");
    expect(screen.getByRole("button", { name: "Send" })).toBeDisabled();
  });
});

describe("writing and ending a seat", () => {
  it("asks for a name and instructions, and for what it is for once", async () => {
    const save = vi.fn(() => Promise.resolve());
    show(
      <SeatDraftDialog
        title="New seat"
        action="Add"
        making={{ teams: [{ id: "t1", name: "Sales" }], team: "t1" }}
        save={save}
        close={() => {}}
      />,
    );
    const user = userEvent.setup();
    expect(screen.getByRole("button", { name: "Add" })).toBeDisabled();

    await user.type(
      screen.getByRole("textbox", { name: "seat.draft.name" }),
      " Support ",
    );
    await user.type(
      screen.getByRole("textbox", { name: "seat.draft.instructions" }),
      "Be kind.",
    );
    await user.click(screen.getByRole("button", { name: "Add" }));

    expect(save).toHaveBeenCalledWith({
      terms: { name: "Support", job: "", instructions: "Be kind." },
      teams: ["t1"],
    });
  });

  it("says where the open tasks go and what is not delivered", () => {
    show(
      <EndSeatDialog
        title="Delete"
        action="Delete"
        deletes
        waiting={{ tasks: 2, messages: 1 }}
        run={() => Promise.resolve()}
        close={() => {}}
      />,
    );

    expect(screen.getByText("seat.waiting.back 2")).toBeInTheDocument();
    expect(screen.getByText("seat.waiting.messages 1")).toBeInTheDocument();
  });
});
