import { defaultKeymap } from "@codemirror/commands";
import { html } from "@codemirror/lang-html";
import { markdown } from "@codemirror/lang-markdown";
import {
  ChangeSet,
  type Extension,
  MapMode,
  RangeSetBuilder,
  StateEffect,
  StateField,
  type Text,
} from "@codemirror/state";
import {
  Decoration,
  type DecorationSet,
  EditorView,
  WidgetType,
  keymap,
} from "@codemirror/view";
import { useEffect, useRef, useState } from "react";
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

// Where a suggestion stands in the text now. The hub's place is in the
// text the session joined at, so it is carried through every change
// made since by anyone. Absent where the suggestion cannot be placed
// with confidence: what it replaces is gone or changed, or it is an
// insertion whose point was deleted around.
function placeOf(
  doc: Text,
  since: ChangeSet,
  s: Suggestion,
): { start: number; end: number } | undefined {
  const at = s.place;
  if (!at || at.start > at.end) return undefined;
  // A span with nothing named to check it by cannot be trusted.
  if (at.end > at.start && !s.old) return undefined;
  const start = since.mapPos(at.start, 1, MapMode.TrackDel);
  const end = since.mapPos(at.end, -1, MapMode.TrackDel);
  if (start === null || end === null || end < start) return undefined;
  if (end > doc.length) return undefined;
  if (doc.sliceString(start, end) !== s.old) return undefined;
  return { start, end };
}

interface Marked {
  decorations: DecorationSet;
  // Open suggestions that cannot be drawn in the text.
  hidden: string[];
}

function mark(
  doc: Text,
  since: ChangeSet,
  all: InlineSuggestion[],
  actions: SuggestionActions,
): Marked {
  const placed: { one: InlineSuggestion; start: number; end: number }[] = [];
  const hidden: string[] = [];
  for (const one of all) {
    const at = placeOf(doc, since, one.suggestion);
    if (at) placed.push({ one, ...at });
    else hidden.push(one.suggestion.id);
  }
  placed.sort((a, b) => a.start - b.start || a.end - b.end);
  const builder = new RangeSetBuilder<Decoration>();
  let last = 0;
  for (const { one, start, end } of placed) {
    // Marks that overlap cannot both be drawn.
    if (start < last) {
      hidden.push(one.suggestion.id);
      continue;
    }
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
  return { decorations: builder.finish(), hidden };
}

interface Field {
  // The text as the session joined it, as changes made since carry
  // positions in it to positions now.
  since: ChangeSet;
  suggestions: InlineSuggestion[];
  marked: Marked;
}

// The suggestions drawn inside the text. Every change, from here or
// from another editor, moves them with the text it was made to.
function suggestionField(actions: SuggestionActions) {
  return StateField.define<Field>({
    create: (state) => ({
      since: ChangeSet.empty(state.doc.length),
      suggestions: [],
      marked: { decorations: Decoration.none, hidden: [] },
    }),
    update(field, tr) {
      let { since, suggestions } = field;
      let changed = false;
      if (tr.docChanged) {
        since = since.compose(tr.changes);
        changed = true;
      }
      for (const effect of tr.effects)
        if (effect.is(setSuggestions)) {
          suggestions = effect.value;
          changed = true;
        }
      if (!changed) return field;
      return {
        since,
        suggestions,
        marked: mark(tr.state.doc, since, suggestions, actions),
      };
    },
    provide: (field) =>
      EditorView.decorations.from(field, (f) => f.marked.decorations),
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
  const [hidden, setHidden] = useState(0);
  const [refused, setRefused] = useState(false);

  useEffect(() => {
    if (!host.current) return;
    let made: EditorView | undefined;
    const field = suggestionField({
      decide: (s, accept) => {
        // Accepting is checked against the text as it is now, which
        // others may have changed since the suggestion was drawn.
        const f = made?.state.field(field);
        if (accept && f && !placeOf(made!.state.doc, f.since, s)) {
          setRefused(true);
          return;
        }
        setRefused(false);
        latest.current(s, accept);
      },
    });
    made = new EditorView({
      doc: text.toString(),
      parent: host.current,
      extensions: [
        keymap.of(defaultKeymap),
        EditorView.lineWrapping,
        EditorView.contentAttributes.of({ "aria-label": "Content" }),
        ...languageOf(format),
        yCollab(text, null),
        field,
        EditorView.updateListener.of((update) =>
          setHidden(update.state.field(field).marked.hidden.length),
        ),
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
  // identity of the list that carries them. The places are the hub's,
  // in the text as joined, and the editor carries them to now.
  const shown = suggestions
    .map(
      (s) =>
        `${s.suggestion.id}|${s.suggestion.state}|${s.suggestion.place?.start}|${s.suggestion.place?.end}|${s.suggestion.old}|${s.suggestion.new}|${s.author}`,
    )
    .join("\n");
  useEffect(() => {
    view.current?.dispatch({ effects: setSuggestions.of(first.current) });
  }, [shown]);

  return (
    <div className="flex flex-col gap-2">
      <div ref={host} className="rounded-md border bg-background" />
      {refused && (
        <p role="alert" className="text-xs text-danger">
          The text it replaces changed, so it was not accepted.
        </p>
      )}
      {hidden > 0 && (
        <p className="text-xs text-muted-foreground">
          {hidden === 1
            ? "1 suggestion is not shown here."
            : `${hidden} suggestions are not shown here.`}{" "}
          See Suggestions.
        </p>
      )}
    </div>
  );
}
