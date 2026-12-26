# ADR 0437: A Cowork page's columns, notes and collection place are lines of its Markdown, and a broken mark loses no words

> Status: accepted, built in part
> Date: 2026-12-26

## Context

- **A page's body is one Markdown text**, and a line of it is a block
  (garam-server ADR 0356 decision 8, ADR-0363 decision 10). People,
  bots and apps of different ages write that one text, at the same time.
- **The editor writes a line nobody changed as it read it**, whatever
  it holds, so a line an app does not know survives that app's writes.
- **sauce's design of the page** has columns, a note with a lightbulb,
  files shown as previews, and the pages inside a page placed among its
  words.

## Decision

1. **The body stays one Markdown text.** No store, field or document
   shape is added. A mark is a whole line, written as this decision
   gives it; a reader passes over spaces and a return at its end.
2. **Columns are three marks.**

   ```markdown
   <!-- columns -->
   ## To do
   - [ ] Order the signs
   <!-- column -->
   ## Contract
   [terms.pdf](node:1a2b)
   <!-- /columns -->
   ```

   A group is `<!-- columns -->`, lines with one or two
   `<!-- column -->` among them, and `<!-- /columns -->`: two or three
   columns. A group holds any line but another of these three, so none
   stands in another. A column with no line is not drawn. A narrow
   screen draws the columns one under another, in their order.
3. **A mark that is part of no group is an ordinary line**, drawn with
   its own text. That is an opening with another opening or the end of
   the body before its close, a close or a separator with no opening,
   and every mark of a group with no separator or with more than two.
   The next change a person makes to the body writes it without those
   lines, except the one being typed in. Reading a page and receiving a
   change remove nothing.
4. **A mark is never part of the line above it.** Two spaces before a
   line's end join the next line to it, but not where the next line is
   a mark. An editor that writes a mark after a line takes that line's
   two spaces off.
5. **A change of layout moves the line taken and no other.** Mark lines
   are added or removed around the rest, which keep their IDs and text.
   - A line dragged to the left or right edge of a line outside columns
     makes a group around that line, the dragged one on that side.
   - At the edge of a column in a group of two it makes the third. A
     group of three offers no fourth.
   - A column whose last line leaves goes with its mark, and a group
     left with one column loses all its marks.
   - A group's marks are drawn as no line. The caret passes over them,
     and Backspace or Delete at a column's edge removes none.
   - By keyboard, the `/` menu's two columns makes a group, and a
     line's handle menu moves it up, down and between columns.
6. **A note is the line `> [!note] words`**, drawn with a lightbulb and
   without the marker, and otherwise a quote line. A quote beginning
   with any other marker stays a quote.
7. **`<!-- collection -->` places the pages inside the page**, at the
   first such line outside columns. Without one they stay below the
   body. A second one, or one in a column, is an ordinary line as in
   decision 3. The line names no page, so a copy or a template places
   its own.
8. **A file's line is unchanged**, the page link
   `[name](node:<id>)` of ADR-0387. A picture or a PDF is drawn as a
   preview by default, with its name and its size or page count, by
   that ADR's renderers alone. A person may fold one to a line; the
   fold is theirs, on their device, and is not written in the body.
9. **A bot reads and writes marks as lines.** `listCoworkPageBlocks`
   answers them as they are and `editCoworkPage` changes them as any
   line. The server refuses no edit for what it does to a group:
   decision 3 is what a reader then sees. The edit tool's description
   names the marks.
10. **An export keeps the lines.** The Markdown export is the body as
    it is. The HTML export and a published page show no mark and draw
    the columns one under another; a note is a quote without its
    marker. That rendering is garam-server's.

## Consequences

- An app built before this shows each mark as a line of text and a note
  as a quote that begins `[!note]`. The words read in order, and the
  marks stay through that app's writes unless a person there deletes
  them. Such an app also joins a mark to a line ending in two spaces
  above it, and writes it back after the same break.
- Two writers who make columns around one line at once, or a bot that
  removes one mark, leave marks that are part of no group. The layout
  is lost and no words are.
- Each change of layout is tested to leave every line that is no mark
  as it was, the moved one included, and the edit tool and the Markdown
  export are tested to keep the marks.
- A published page has no columns.

## Rejected alternatives

- **A tree of blocks as the document.** Every reader of a body, bots
  and older apps among them, would have to learn it at once.
- **A Markdown table for columns.** A cell holds one line.
- **HTML elements around a column.** Markdown takes the lines after an
  opening tag as HTML until a blank line, so an export would lose them.
- **`[title](view:<page>/<view>)` for the collection place.** It names
  the page, so a copy would show the old page's pages, and it counts as
  a link from the page to itself. It stays the form for another page's
  view (garam-server ADR 0356 decision 4).
- **Hiding a mark that is part of no group.** A person could neither
  see nor delete a line that is in the body.
- **The fold of a preview in the body.** One reader's fold would change
  what every reader sees.
