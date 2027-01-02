/// The words of a Cowork page, read line by line as the desktop's editor
/// reads them (`lib/design/src/cowork/editor/`). Nothing is taken for
/// HTML, and nothing is fetched.
library;

sealed class BodyBlock {
  const BodyBlock();
}

/// A heading of level 1, 2 or 3.
class Heading extends BodyBlock {
  const Heading(this.level, this.text);

  final int level;
  final String text;
}

class Paragraph extends BodyBlock {
  const Paragraph(this.text);

  final String text;
}

/// A line of a list: [mark] is its number, and null for a bullet.
class ListLine extends BodyBlock {
  const ListLine(this.text, {this.mark});

  final String text;
  final int? mark;
}

class TodoLine extends BodyBlock {
  const TodoLine(this.text, {required this.done});

  final String text;
  final bool done;
}

class Quote extends BodyBlock {
  const Quote(this.text);

  final String text;
}

class Note extends BodyBlock {
  const Note(this.text);

  final String text;
}

class Code extends BodyBlock {
  const Code(this.text);

  final String text;
}

class Rule extends BodyBlock {
  const Rule();
}

enum CellAlign { start, center, end }

/// A table: [rows] begins with the header, and each row has as many
/// cells as there are [align].
class BodyTable extends BodyBlock {
  const BodyTable(this.rows, this.align);

  final List<List<String>> rows;
  final List<CellAlign> align;
}

/// A line that is a link to a page under this one.
class PageLine extends BodyBlock {
  const PageLine(this.title, this.id);

  final String title, id;
}

/// A line that stands for a file the page holds.
class FileLine extends BodyBlock {
  const FileLine(this.name);

  final String name;
}

final _page = RegExp(r'^\[([^[\]\n]*)\]\(node:([^()\s]+)\)$');
final _file = RegExp(r'^\[([^[\]\n]*)\]\(file:(?:pc:)?[^()\s]+\)$');
final _question = RegExp(r'^\[\]\(question:[^()\s]+\)$');
final _comment = RegExp(r'^<!--.*-->$');
final _heading = RegExp(r'^(#{1,3})\s(.*)$');
final _todo = RegExp(r'^\s*[-*]\s\[( |x|X)\]\s(.*)$');
final _bullet = RegExp(r'^\s*[-*]\s(.*)$');
final _number = RegExp(r'^\s*(\d{1,9})[.)]\s(.*)$');
final _note = RegExp(r'^>\s\[!note\](?:\s|$)(.*)$');
final _quote = RegExp(r'^>\s?(.*)$');
final _rule = RegExp(r'^---+$');
final _dashes = RegExp(r'^(:?)-+(:?)$');
final _pipe = RegExp(r'(?<!\\)\|');
final _breaks = RegExp(r'\S.* {2}$');

/// The cells of one row of a table, or null for a line that is none.
List<String>? _cells(String line) {
  final row = line.trim();
  if (!row.startsWith('|')) return null;
  final cells = row.substring(1).split(_pipe);
  if (cells.length > 1 && cells.last.isEmpty) cells.removeLast();
  return [for (final c in cells) c.trim().replaceAll(r'\|', '|')];
}

List<CellAlign>? _alignment(String line) {
  final cells = _cells(line);
  if (cells == null) return null;
  final out = <CellAlign>[];
  for (final cell in cells) {
    final mark = _dashes.firstMatch(cell);
    if (mark == null) return null;
    out.add(
      mark[2]!.isEmpty
          ? CellAlign.start
          : mark[1]!.isEmpty
          ? CellAlign.end
          : CellAlign.center,
    );
  }
  return out;
}

/// The table that begins at [at], and the line after it. A row with more
/// cells than the header ends it, so no cell is dropped.
(BodyTable, int)? _table(List<String> lines, int at) {
  final head = _cells(lines[at]);
  if (head == null || at + 1 >= lines.length) return null;
  final align = _alignment(lines[at + 1]);
  if (align == null || align.length != head.length) return null;
  final rows = [head];
  var next = at + 2;
  for (; next < lines.length; next++) {
    final cells = _cells(lines[next]);
    if (cells == null || cells.length > head.length) break;
    rows.add([
      for (var i = 0; i < head.length; i++) i < cells.length ? cells[i] : '',
    ]);
  }
  return (BodyTable(rows, align), next);
}

/// The line after the table that begins at [at], or null where none does.
int? tableEnd(List<String> lines, int at) => _table(lines, at)?.$2;

/// What one line says, or null where it draws nothing.
BodyBlock? _line(String line) {
  if (line.trim().isEmpty ||
      _question.hasMatch(line) ||
      _comment.hasMatch(line.trimRight())) {
    return null;
  }
  if (_rule.hasMatch(line.trim())) return const Rule();
  if (_page.firstMatch(line) case final m?) return PageLine(m[1]!, m[2]!);
  if (_file.firstMatch(line) case final m?) return FileLine(m[1]!);
  if (_heading.firstMatch(line) case final m?) {
    return Heading(m[1]!.length, m[2]!);
  }
  if (_todo.firstMatch(line) case final m?) {
    return TodoLine(m[2]!, done: m[1] != ' ');
  }
  if (_bullet.firstMatch(line) case final m?) return ListLine(m[1]!);
  if (_number.firstMatch(line) case final m?) {
    return ListLine(m[2]!, mark: int.parse(m[1]!));
  }
  if (_note.firstMatch(line) case final m?) return Note(m[1]!);
  if (_quote.firstMatch(line) case final m?) return Quote(m[1]!);
  return Paragraph(line);
}

/// A line that goes on into the next one after Markdown's break.
bool _goesOn(String line) => switch (_line(line)) {
  Paragraph() || PageLine() => true,
  _ => false,
};

List<BodyBlock> readBody(String markdown) {
  final lines = markdown.replaceAll('\r', '').split('\n');
  final blocks = <BodyBlock>[];
  for (var i = 0; i < lines.length; i++) {
    if (lines[i].startsWith('```')) {
      final code = <String>[];
      for (i++; i < lines.length && !lines[i].startsWith('```'); i++) {
        code.add(lines[i]);
      }
      blocks.add(Code(code.join('\n')));
      continue;
    }
    if (_table(lines, i) case (final table, final next)) {
      blocks.add(table);
      i = next - 1;
      continue;
    }
    var source = lines[i];
    final kind = _line(source);
    if (kind is Paragraph ||
        kind is ListLine ||
        kind is TodoLine ||
        kind is Quote ||
        kind is Note) {
      while (_breaks.hasMatch(lines[i]) &&
          i + 1 < lines.length &&
          _goesOn(lines[i + 1])) {
        source = '${source.trimRight()}\n${lines[++i]}';
      }
    }
    final block = source.contains('\n') ? _joined(source) : kind;
    if (block != null) blocks.add(block);
  }
  return blocks;
}

/// [source], a line with breaks in it, as its first line says.
BodyBlock? _joined(String source) {
  final at = source.indexOf('\n');
  final rest = source.substring(at);
  return switch (_line(source.substring(0, at))) {
    Paragraph(:final text) => Paragraph('$text$rest'),
    ListLine(:final text, :final mark) => ListLine('$text$rest', mark: mark),
    TodoLine(:final text, :final done) => TodoLine('$text$rest', done: done),
    Quote(:final text) => Quote('$text$rest'),
    Note(:final text) => Note('$text$rest'),
    final other => other,
  };
}

/// A run of words drawn one way. [link] is the address it names.
class Span {
  const Span(
    this.text, {
    this.bold = false,
    this.italic = false,
    this.struck = false,
    this.code = false,
    this.link,
    this.mention = false,
  });

  final String text;
  final bool bold, italic, struck, code;

  /// A person named, drawn as their name alone.
  final bool mention;
  final String? link;
}

/// Code first, since nothing in it is a mark; then a picture or a link,
/// whose text and address may each hold one pair of brackets; then the
/// marks; then an address written bare.
final _span = RegExp(
  r'`([^`]+)`'
  r'|(!?)\[((?:[^[\]]|\[[^[\]]*\])*)\]\(((?:[^()\s]|\([^()\s]*\))+)\)'
  r'|\*\*([\s\S]+?)\*\*'
  r'|~~([\s\S]+?)~~'
  r'|(?<![\w])_([\s\S]+?)_(?![\w])'
  r'|(https?://[^\s<>()]+[^\s<>().,;:!?])',
);

/// The words of a line. A picture is its description and a link to it:
/// nothing is loaded from the address. [picture] names one with none.
List<Span> readSpans(String text, {required String picture}) {
  final out = <Span>[];
  void walk(
    String rest, {
    bool bold = false,
    bool italic = false,
    bool struck = false,
    String? link,
  }) {
    void add(
      String words, {
      bool code = false,
      String? to,
      bool mention = false,
    }) {
      if (words.isEmpty) return;
      out.add(
        Span(
          words,
          bold: bold,
          italic: italic,
          struck: struck,
          code: code,
          link: to ?? link,
          mention: mention,
        ),
      );
    }

    var from = 0;
    for (final m in _span.allMatches(rest)) {
      add(rest.substring(from, m.start));
      from = m.end;
      if (m[1] case final code?) {
        add(code, code: true);
      } else if (m[4] case final to?) {
        final label = m[3]!;
        final isPicture = m[2] == '!';
        // A mention of a person is their name, with nothing to open.
        if (to.startsWith('person:')) {
          add(label, mention: true);
        } else {
          walk(
            label.isNotEmpty
                ? label
                : isPicture
                ? picture
                : to,
            bold: bold,
            italic: italic,
            struck: struck,
            link: link ?? to,
          );
        }
      } else if (m[5] case final inner?) {
        walk(inner, bold: true, italic: italic, struck: struck, link: link);
      } else if (m[6] case final inner?) {
        walk(inner, bold: bold, italic: italic, struck: true, link: link);
      } else if (m[7] case final inner?) {
        walk(inner, bold: bold, italic: true, struck: struck, link: link);
      } else if (m[8] case final address?) {
        add(address, to: link ?? address);
      }
    }
    add(rest.substring(from));
  }

  walk(text);
  return out;
}

/// Where a link goes: to a page of the Cowork read, to an address the
/// phone's browser opens, or nowhere.
sealed class LinkTarget {
  const LinkTarget();
}

class PageTarget extends LinkTarget {
  const PageTarget(this.id);

  final String id;
}

class WebTarget extends LinkTarget {
  const WebTarget(this.url);

  final Uri url;
}

/// Only http, https and a page named inside garam are opened.
LinkTarget? readLink(String address) {
  final inside = RegExp(r'^(?:node:|#/p/)([^/?#]+)$').firstMatch(address);
  if (inside != null) {
    try {
      final id = Uri.decodeComponent(inside[1]!);
      // A dot segment would name another address than a page's.
      return id == '.' || id == '..' ? null : PageTarget(id);
    } on ArgumentError {
      return null;
    }
  }
  final url = Uri.tryParse(address);
  if (url == null ||
      (url.scheme != 'http' && url.scheme != 'https') ||
      url.host.isEmpty) {
    return null;
  }
  return WebTarget(url);
}
