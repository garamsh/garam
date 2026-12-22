import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { expectTouchSized, mount } from "../../../testing/cowork";
import {
  loa,
  makeQuestion,
  makeTask,
  me,
  taskEnv,
} from "../../../testing/cowork-tasks";
import type { Question } from "../../port/model";
import { QuestionSettled } from "../../port/port";
import { QuestionCard } from "../question";

const card = (question: Question, tasks = taskEnv()) => ({
  ...mount(<QuestionCard page="pg" question={question} />, { tasks }),
  port: tasks.port,
});
const press = (name: string | RegExp) =>
  userEvent.click(screen.getByRole("button", { name }));
const grid = () => screen.getByRole("button", { name: /Ship/ }).parentElement;

describe("a question", () => {
  it("sends the place of the button pressed and shows the answer kept", async () => {
    const q = makeQuestion("q-press");
    const { port } = card(q);
    port.answerQuestion.mockResolvedValue(
      makeTask("pg", {
        answered: {
          ...q,
          yours: false,
          answer: { by: me, at: Date.now(), button: 1, label: "Later" },
        },
      }),
    );
    await press("Later");
    expect(port.answerQuestion).toHaveBeenCalledWith("pg", "q-press", {
      button: 1,
    });
    const said = await screen.findByRole("status");
    expect(said).toHaveTextContent("Later");
    expect(said).toHaveTextContent("question.answered task.me Me justNow");
    expect(screen.queryByRole("button")).toBeNull();
    expect(said).toHaveFocus();
  });

  it("is always answered in other words too, and keeps them where they were refused", async () => {
    const { port } = card(makeQuestion("q-words", { buttons: [] }));
    port.answerQuestion.mockRejectedValueOnce(
      Object.assign(new Error("no"), { status: 403 }),
    );
    const box = screen.getByRole("textbox", { name: "question.otherwise" });
    await userEvent.type(box, "after lunch{Enter}");
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "task.failed.denied",
    );
    expect(box).toHaveValue("after lunch");
    await userEvent.type(box, "{Enter}");
    expect(port.answerQuestion).toHaveBeenLastCalledWith("pg", "q-words", {
      words: "after lunch",
    });
    await waitFor(() => expect(box).toHaveValue(""));
  });

  it("does not send words past what an answer holds, and says why", async () => {
    const { port } = card(
      makeQuestion("q-long"),
      taskEnv({ replies: { "me team answer/q-long": "가".repeat(2001) } }),
    );
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "question.tooLong",
    );
    await userEvent.type(screen.getByRole("textbox"), "{Enter}");
    expect(port.answerQuestion).not.toHaveBeenCalled();
  });

  it("shows the answer that stands where another came first, and no buttons", async () => {
    const q = makeQuestion("q-late");
    const { port } = card(q);
    port.answerQuestion.mockRejectedValue(
      new QuestionSettled({
        ...q,
        yours: false,
        answer: { by: loa, at: Date.now(), words: "Wait a day" },
      }),
    );
    await press("Ship");
    expect(await screen.findByRole("status")).toHaveTextContent("Wait a day");
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.queryByRole("textbox")).toBeNull();
  });

  it("says what was written in it before could not be read", async () => {
    const tasks = taskEnv();
    tasks.port.readReply.mockRejectedValue(new Error("busy"));
    card(makeQuestion("q-unread"), tasks);
    expect(await screen.findByText("question.unsentUnread")).toBeVisible();
  });

  it.each(["answered", "withdrawn"])(
    "keeps what was being written where it was %s meanwhile, to copy or throw away",
    async (how) => {
      const user = userEvent.setup();
      const q = makeQuestion(`q-lost-${how}`);
      const { port } = card(q);
      port.answerQuestion.mockRejectedValue(
        new QuestionSettled({
          ...q,
          yours: false,
          ...(how === "answered"
            ? { answer: { by: loa, at: Date.now(), words: "No" } }
            : { withdrawnAt: Date.now() }),
        }),
      );
      await user.type(screen.getByRole("textbox"), "My own reasons{Enter}");
      const mine = await screen.findByRole("textbox", {
        name: "question.unsent",
      });
      expect(mine).toHaveValue("My own reasons");
      expect(mine).toHaveAttribute("readonly");
      await user.click(screen.getByRole("button", { name: "question.copy" }));
      expect(await navigator.clipboard.readText()).toBe("My own reasons");
      await user.click(screen.getByRole("button", { name: "task.discard" }));
      expect(screen.queryByRole("textbox")).toBeNull();
    },
  );

  it("puts two short buttons side by side and others one under another", () => {
    const { unmount } = card(makeQuestion("q-1"));
    expect(grid()).toHaveClass("grid-cols-2");
    unmount();
    const long = { label: "Ship after the check is done", kind: "default" };
    const { unmount: next } = card(
      makeQuestion("q-2", {
        buttons: [
          { ...long, kind: "default" },
          { label: "No", kind: "danger" },
        ],
      }),
    );
    expect(grid()).not.toHaveClass("grid-cols-2");
    next();
    card(
      makeQuestion("q-3", {
        buttons: ["Ship", "Two", "Three"].map((label) => ({
          label,
          kind: "default",
        })),
      }),
    );
    expect(grid()).not.toHaveClass("grid-cols-2");
  });

  it("draws its text, labels and notes as text", () => {
    const { container } = card(
      makeQuestion("q-html", {
        text: "<b>bold</b> [a](https://x.test)",
        buttons: [
          { label: "<i>go</i>", kind: "default", note: "[b](https://y.test)" },
        ],
      }),
    );
    expect(container).toHaveTextContent("<b>bold</b> [a](https://x.test)");
    expect(
      screen.getByRole("button", { name: /<i>go<\/i>.*\[b\]/ }),
    ).toBeVisible();
    expect(container.querySelector("a, b, i")).toBeNull();
  });

  it("cannot be answered by someone it does not wait on", () => {
    card(makeQuestion("q-other", { yours: false }));
    expect(screen.getByRole("button", { name: "Ship" })).toBeDisabled();
    expect(screen.queryByRole("textbox")).toBeNull();
    expect(
      screen.queryByRole("button", { name: "question.withdraw" }),
    ).toBeNull();
  });

  it("is taken back by whoever asked it, and says so", async () => {
    const { port } = card(makeQuestion("q-mine", { by: me, yours: false }));
    await press("question.withdraw");
    expect(port.withdrawQuestion).toHaveBeenCalledWith("pg", "q-mine");
    expect(await screen.findByRole("status")).toHaveTextContent(
      "question.withdrawn",
    );
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("is pressed with a finger", () => {
    const { container } = card(makeQuestion("q-touch", { by: me }));
    expectTouchSized(container);
  });
});

describe("a question beside a list", () => {
  it("takes other words in the place it is given, and nowhere else", async () => {
    const place = document.body.appendChild(document.createElement("div"));
    const tasks = taskEnv();
    mount(
      <QuestionCard
        page="pg"
        question={makeQuestion("q-place")}
        hug
        answerIn={{ place, label: "reply to Loa" }}
      />,
      { tasks },
    );
    const box = screen.getByRole("textbox", { name: "reply to Loa" });
    expect(place).toContainElement(box);
    expect(screen.getAllByRole("textbox")).toHaveLength(1);
    await userEvent.type(box, "after lunch{Enter}");
    expect(tasks.port.answerQuestion).toHaveBeenCalledWith("pg", "q-place", {
      words: "after lunch",
    });
    place.remove();
  });

  it("says I answered where the app has no name for the person", () => {
    mount(
      <QuestionCard
        page="pg"
        question={makeQuestion("q-mine", {
          yours: false,
          answer: {
            by: { ...me, name: "" },
            at: Date.now(),
            words: "yes",
          },
        })}
      />,
      { tasks: taskEnv(), people: [{ id: me.id, name: "", bot: false }] },
    );
    expect(screen.getByRole("status")).toHaveTextContent(
      "question.answeredByMe justNow",
    );
  });
});
