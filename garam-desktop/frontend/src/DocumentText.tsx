import { defaultKeymap } from "@codemirror/commands";
import { html } from "@codemirror/lang-html";
import { markdown } from "@codemirror/lang-markdown";
import {
  type Extension,
  RangeSetBuilder,
  StateEffect,
  StateField,
} from "@codemirror/state";
import {
  Decoration,
  type DecorationSet,
  EditorView,
  WidgetType,
  keymap,
} from "@codemirror/view";
import { useEffect, useRef } from "react";
import { yCollab } from "y-codemirror.next";
import type * as Y from "yjs";

import { DocumentFormat, type Suggestion } from "./hub";

// A suggestion as the editor draws it: where it stands in the text, and
// who made it.
export interface InlineSuggestion {
  suggestion: Suggestion;
  author: string;
}

export interface SuggestionActions {
  decide: (suggestion: Suggestion, accept: boolean) => void;
}

const setSuggestions = StateEffect.define<InlineSuggestion[]>();

// The suggestion's change after the text it replaces, with the buttons
// that accept or refuse it.
class SuggestionWidget extends WidgetType {
  constructor(
    readonly one: InlineSuggestion,
    readonly actions: SuggestionActions,
  ) {
    super();
  }

  eq(other: SuggestionWidget) {
    return (
      other.one.suggestion.id === this.one.suggestion.id &&
      other.one.suggestion.new === this.one.suggestion.new &&
      other.one.author === this.one.author
    );
  }

  toDOM() {
    const { suggestion, author } = this.one;
    const root = document.createElement("span");
    root.className = "ml-0.5 inline-flex items-baseline gap-1";
    if (suggestion.new) {
      const put = document.createElement("ins");
      put.className = "rounded-sm bg-ok/15 text-foreground underline";
      put.textContent = suggestion.new;
      root.append(put);
    }
    const by = document.createElement("span");
    by.className = "text-xs text-muted-foreground select-none";
    by.textContent = author;
    root.append(by);
    for (const [label, accept] of [
      ["Refuse", false],
      ["Accept", true],
    ] as const) {
      const button = document.createElement("button");
      button.type = "button";
      button.className =
        "rounded-md border bg-background px-1.5 text-xs font-sans select-none hover:bg-muted";
      button.textContent = label;
      button.setAttribute(
        "aria-label",
        `${label} the suggestion from ${author}`,
      );
      button.addEventListener("mousedown", (e) => e.preventDefault());
      button.addEventListener("click", () =>
        this.actions.decide(suggestion, accept),
      );
      root.append(button);
    }
    return root;
  }

  ignoreEvent() {
    return true;
  }
}

// Every open suggestion that still stands where the hub says: the text
// it replaces is struck through, its change follows. One whose place no
// longer holds what it replaces is left to the list of suggestions.
function marks(
  doc: { length: number; sliceString(from: number, to: number): string },
  all: InlineSuggestion[],
  actions: SuggestionActions,
): DecorationSet {
  const ranges = all
    .filter(({ suggestion: s }) => {
      const at = s.place;
      if (!at || at.end > doc.length || at.start > at.end) return false;
      return doc.sliceString(at.start, at.end) === s.old;
    })
    .sort((a, b) => a.suggestion.place!.start - b.suggestion.place!.start);
  const builder = new RangeSetBuilder<Decoration>();
  let last = 0;
  for (const one of ranges) {
    const { start, end } = one.suggestion.place!;
    if (start < last) continue;
    if (end > start)
      builder.add(
        start,
        end,
        Decoration.mark({ class: "rounded-sm bg-danger/10 line-through" }),
      );
    builder.add(
      end,
      end,
      Decoration.widget({
        widget: new SuggestionWidget(one, actions),
        side: 1,
      }),
    );
    last = end;
  }
  return builder.finish();
}

// The suggestions drawn inside the text. Edits made around them move
// them with the text.
function suggestionField(actions: SuggestionActions) {
  return StateField.define<DecorationSet>({
    create: () => Decoration.none,
    update(set, tr) {
      for (const effect of tr.effects)
        if (effect.is(setSuggestions))
          return marks(tr.state.doc, effect.value, actions);
      return tr.docChanged ? set.map(tr.changes) : set;
    },
    provide: (field) => EditorView.decorations.from(field),
  });
}

const look = EditorView.theme({
  "&": { fontSize: "0.875rem", minHeight: "24rem" },
  "&.cm-focused": { outline: "2px solid var(--color-ring)" },
  ".cm-scroller": {
    fontFamily: "var(--font-mono, monospace)",
    minHeight: "24rem",
  },
  ".cm-content": { padding: "0.75rem" },
});

const languageOf = (format: DocumentFormat): Extension[] =>
  format === DocumentFormat.FormatMarkdown
    ? [markdown()]
    : format === DocumentFormat.FormatHTML
      ? [html()]
      : [];

// A document's Yjs text edited in place: the editor is bound to the
// text, so what others type shows where they typed it and a selection
// stays with its words. The open suggestions are drawn inside it.
export function DocumentText({
  text,
  format,
  suggestions,
  decide,
}: {
  text: Y.Text;
  format: DocumentFormat;
  suggestions: InlineSuggestion[];
  decide: SuggestionActions["decide"];
}) {
  const host = useRef<HTMLDivElement>(null);
  const view = useRef<EditorView>(undefined);
  // The editor is made once for the text, and calls the latest decide.
  const latest = useRef(decide);
  latest.current = decide;
  const first = useRef(suggestions);
  first.current = suggestions;

  useEffect(() => {
    if (!host.current) return;
    const actions: SuggestionActions = {
      decide: (s, accept) => latest.current(s, accept),
    };
    const made = new EditorView({
      doc: text.toString(),
      parent: host.current,
      extensions: [
        keymap.of(defaultKeymap),
        EditorView.lineWrapping,
        EditorView.contentAttributes.of({ "aria-label": "Content" }),
        ...languageOf(format),
        yCollab(text, null),
        suggestionField(actions),
        look,
      ],
    });
    made.dispatch({ effects: setSuggestions.of(first.current) });
    view.current = made;
    return () => {
      made.destroy();
      view.current = undefined;
    };
  }, [text, format]);

  // What is drawn changes with the suggestions' content, not with the
  // identity of the list that carries them.
  const shown = suggestions
    .map(
      (s) =>
        `${s.suggestion.id}|${s.suggestion.state}|${s.suggestion.place?.start}|${s.suggestion.place?.end}|${s.suggestion.new}|${s.author}`,
    )
    .join("\n");
  useEffect(() => {
    view.current?.dispatch({ effects: setSuggestions.of(first.current) });
  }, [shown]);

  return <div ref={host} className="rounded-md border bg-background" />;
}
