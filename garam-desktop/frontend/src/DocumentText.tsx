import { defaultKeymap } from "@codemirror/commands";
import { html } from "@codemirror/lang-html";
import { markdown } from "@codemirror/lang-markdown";
import {
  type Extension,
  MapMode,
  RangeSetBuilder,
  StateEffect,
  StateField,
  type Text,
  type Transaction,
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
import { useT } from "./i18n";
import { placedThrough } from "./suggestionPlaces";

// A suggestion as the editor draws it: where it stands in the text, and
// who made it.
export interface InlineSuggestion {
  suggestion: Suggestion;
  author: string;
}

export interface SuggestionActions {
  decide: (suggestion: Suggestion, accept: boolean) => void;
  // The words of the buttons, in the person's language.
  t: ReturnType<typeof useT>;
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
      [this.actions.t("docs.refuse"), false],
      [this.actions.t("docs.accept"), true],
    ] as const) {
      const button = document.createElement("button");
      button.type = "button";
      button.className =
        "rounded-md border bg-background px-1.5 text-xs font-sans select-none hover:bg-muted";
      button.textContent = label;
      button.setAttribute(
        "aria-label",
        this.actions.t("docs.suggestionFrom", { action: label, author }),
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

// Where a suggestion is drawn: the span of the text it replaces, found
// where the hub says it stands and holding exactly what it replaces.
// The hub's place is in its live text at the moment it answered, which
// this page's text may differ from by edits not sent yet or not
// received yet. So it is trusted only where it matches the text here
// exactly. An insertion has no text to match, so it is drawn where the
// hub says it stands, once the place is mapped through the edits the
// hub had not seen (suggestionPlaces.ts).
interface Anchor {
  // What the hub said, to tell a place that moved from one that did not.
  key: string;
  start: number;
  end: number;
  old: string;
}

const keyOf = (s: Suggestion) => JSON.stringify([s.place, s.old, s.new]);

function anchorFor(doc: Text, s: Suggestion): Anchor | undefined {
  const at = s.place;
  if (!at || at.end - at.start !== s.old.length) return undefined;
  if (at.end > doc.length || doc.sliceString(at.start, at.end) !== s.old)
    return undefined;
  return { key: keyOf(s), start: at.start, end: at.end, old: s.old };
}

// The anchors after a change: each moves with its text, and one whose
// text was changed or deleted is dropped.
function carried(doc: Text, anchors: Map<string, Anchor>, tr: Transaction) {
  const kept = new Map<string, Anchor>();
  for (const [id, a] of anchors) {
    // An insertion stays before what is typed at its place.
    const start = tr.changes.mapPos(a.start, a.old ? 1 : -1, MapMode.TrackDel);
    const end = a.old ? tr.changes.mapPos(a.end, -1, MapMode.TrackDel) : start;
    if (start === null || end === null) continue;
    if (doc.sliceString(start, end) !== a.old) continue;
    kept.set(id, { ...a, start, end });
  }
  return kept;
}

interface Marked {
  decorations: DecorationSet;
  // Open suggestions that cannot be drawn in the text.
  hidden: string[];
}

function mark(
  all: InlineSuggestion[],
  anchors: Map<string, Anchor>,
  actions: SuggestionActions,
): Marked {
  const placed: { one: InlineSuggestion; at: Anchor }[] = [];
  const hidden: string[] = [];
  for (const one of all) {
    const at = anchors.get(one.suggestion.id);
    if (at) placed.push({ one, at });
    else hidden.push(one.suggestion.id);
  }
  placed.sort((x, y) => x.at.start - y.at.start);
  const builder = new RangeSetBuilder<Decoration>();
  let last = 0;
  for (const { one, at } of placed) {
    // Marks that overlap cannot both be drawn.
    if (at.start < last) {
      hidden.push(one.suggestion.id);
      continue;
    }
    if (at.end > at.start)
      builder.add(
        at.start,
        at.end,
        Decoration.mark({ class: "rounded-sm bg-danger/10 line-through" }),
      );
    builder.add(
      at.end,
      at.end,
      Decoration.widget({
        widget: new SuggestionWidget(one, actions),
        side: 1,
      }),
    );
    last = at.end;
  }
  return { decorations: builder.finish(), hidden };
}

interface Field {
  suggestions: InlineSuggestion[];
  anchors: Map<string, Anchor>;
  marked: Marked;
}

// The suggestions drawn inside the text. Every change, from here or
// from another editor, moves them with the text it was made to.
function suggestionField(actions: SuggestionActions) {
  return StateField.define<Field>({
    create: () => ({
      suggestions: [],
      anchors: new Map(),
      marked: { decorations: Decoration.none, hidden: [] },
    }),
    update(field, tr) {
      let { suggestions, anchors } = field;
      let changed = false;
      if (tr.docChanged) {
        anchors = carried(tr.state.doc, anchors, tr);
        changed = true;
      }
      for (const effect of tr.effects)
        if (effect.is(setSuggestions)) {
          suggestions = effect.value;
          const next = new Map<string, Anchor>();
          for (const { suggestion: s } of suggestions) {
            const held = anchors.get(s.id);
            const at =
              held?.key === keyOf(s) ? held : anchorFor(tr.state.doc, s);
            if (at) next.set(s.id, at);
          }
          anchors = next;
          changed = true;
        }
      if (!changed) return field;
      return {
        suggestions,
        anchors,
        marked: mark(suggestions, anchors, actions),
      };
    },
    provide: (field) =>
      EditorView.decorations.from(field, (f) => f.marked.decorations),
  });
}

// The suggestions with their places mapped into the text now.
function mapped(
  text: Y.Text,
  checkpoint: Uint8Array | undefined,
  all: InlineSuggestion[],
): InlineSuggestion[] {
  const places = placedThrough(
    text,
    checkpoint,
    all.map((one) => one.suggestion),
  );
  return all.map((one, i) => ({ ...one, suggestion: places[i] }));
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
  checkpoint,
  decide,
}: {
  text: Y.Text;
  format: DocumentFormat;
  suggestions: InlineSuggestion[];
  // The state vector the suggestions' places are in the text of.
  checkpoint?: Uint8Array;
  decide: SuggestionActions["decide"];
}) {
  const host = useRef<HTMLDivElement>(null);
  const view = useRef<EditorView>(undefined);
  // The editor is made once for the text, and calls the latest decide.
  const latest = useRef(decide);
  latest.current = decide;
  const first = useRef(suggestions);
  first.current = suggestions;
  const vector = useRef(checkpoint);
  vector.current = checkpoint;
  const t = useT();
  const [hidden, setHidden] = useState(0);
  const [refused, setRefused] = useState(false);

  useEffect(() => {
    if (!host.current) return;
    let made: EditorView | undefined;
    const field = suggestionField({
      t,
      decide: (s, accept) => {
        // Accepting is allowed only where the text it replaces still
        // stands, which others may have changed since it was drawn.
        const f = made?.state.field(field);
        if (accept && f && !f.anchors.has(s.id)) {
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
        EditorView.contentAttributes.of({ "aria-label": t("docs.content") }),
        ...languageOf(format),
        yCollab(text, null),
        field,
        EditorView.updateListener.of((update) =>
          setHidden(update.state.field(field).marked.hidden.length),
        ),
        look,
      ],
    });
    made.dispatch({
      effects: setSuggestions.of(mapped(text, vector.current, first.current)),
    });
    view.current = made;
    return () => {
      made.destroy();
      view.current = undefined;
    };
  }, [text, format, t]);

  // What is drawn changes with the suggestions' content, not with the
  // identity of the list that carries them.
  const shown = suggestions
    .map(
      (s) =>
        `${s.suggestion.id}|${s.suggestion.state}|${s.suggestion.place?.start}|${s.suggestion.place?.end}|${s.suggestion.old}|${s.suggestion.new}|${s.author}`,
    )
    .join("\n");
  useEffect(() => {
    view.current?.dispatch({
      effects: setSuggestions.of(mapped(text, vector.current, first.current)),
    });
  }, [shown, checkpoint]);

  return (
    <div className="flex flex-col gap-2">
      <div ref={host} className="rounded-md border bg-background" />
      {refused && (
        <p role="alert" className="text-xs text-danger">
          {t("docs.notAccepted")}
        </p>
      )}
      {hidden > 0 && (
        <p className="text-xs text-muted-foreground">
          {hidden === 1
            ? t("docs.hiddenOne")
            : t("docs.hiddenMany", { count: hidden })}{" "}
          {t("docs.seeSuggestions")}
        </p>
      )}
    </div>
  );
}
