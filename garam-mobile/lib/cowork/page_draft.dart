/// A page's body as the blocks that can be changed, and what is kept
/// between them. What is not changed is written back byte for byte, as
/// the desktop's editor does (`lib/design/src/cowork/editor/markdown.ts`,
/// whose lines and line breaks this follows).
library;

import 'page_body.dart';

/// What a block is. [kept] is everything the phone does not change: a
/// table, a picture, code, columns, a quote, a mark it does not know.
enum DraftKind {
  paragraph,
  heading1,
  heading2,
  heading3,
  bullet,
  number,
  todo,
  kept;

  bool get isList => this == bullet || this == number || this == todo;
  bool get isHeading =>
      this == heading1 || this == heading2 || this == heading3;
}

/// One block of a body. An empty line is an empty paragraph.
final class DraftBlock {
  const DraftBlock._(
    this.kind,
    this.text,
    this.checked, {
    required this._lead,
    required this._end,
    required this._inner,
    required this._read,
  });

  final DraftKind kind;

  /// The words with their Markdown marks, without the mark that makes
  /// the block's kind. A line break in it is `\n`. Empty for a kept one.
  final String text;

  /// Whether a [DraftKind.todo] is done.
  final bool checked;

  /// What stands before the words, as `  - [ ] `.
  final String _lead;

  /// The line break after the block, and the one between its lines.
  final String _end, _inner;

  /// What was read, and null for a block made here.
  final _Read? _read;

  bool get editable => kind != DraftKind.kept;

  /// The block as it stands in the body, with the line break after it.
  String get source {
    final read = _read;
    if (read != null && read.kind == kind && read.text == text) {
      // A check alone is one character of the line as it was read.
      final was = read.checked == checked
          ? read.source
          : read.source.replaceFirst(_box, checked ? '[x]' : '[ ]');
      return '$was$_end';
    }
    return '$_lead${_words()}$_end';
  }

  String _words() {
    final typed = text.replaceAll('\r', '');
    if (kind.isHeading) return typed.replaceAll('\n', ' ');
    return typed
        // Markdown's break, so that the next line stays this block's.
        .replaceAllMapped(_between, (m) => '${m[1]}  \n')
        // Two spaces at the end would take the next block in.
        .replaceFirst(_trailing, ' ')
        .replaceAll('\n', _inner);
  }

  DraftBlock _with({
    DraftKind? kind,
    String? text,
    bool? checked,
    String? lead,
    String? end,
  }) => DraftBlock._(
    kind ?? this.kind,
    text ?? this.text,
    checked ?? this.checked,
    lead: lead ?? _lead,
    end: end ?? _end,
    inner: _inner,
    read: _read,
  );
}

typedef _Read = ({DraftKind kind, String text, bool checked, String source});

/// A body being changed. Each change gives another, so an earlier one
/// can be gone back to.
final class PageDraft {
  const PageDraft._(this.blocks, this._break);

  factory PageDraft.read(String body) {
    final lines = <String>[];
    final ends = <String>[];
    for (final match in _lines.allMatches(body)) {
      final line = match[0]!;
      final end = line.endsWith('\r\n')
          ? '\r\n'
          : line.endsWith('\n')
          ? '\n'
          : '';
      lines.add(line.substring(0, line.length - end.length));
      ends.add(end);
    }
    final eol = ends.firstWhere((end) => end.isNotEmpty, orElse: () => '\n');
    final blocks = <DraftBlock>[];
    for (var at = 0; at < lines.length;) {
      var next = at + 1;
      var kept = false;
      final table = tableEnd(lines, at);
      if (lines[at].startsWith('```')) {
        // To the fence that closes it, or to the end.
        while (next < lines.length && !lines[next].startsWith('```')) {
          next++;
        }
        if (next < lines.length) next++;
        kept = true;
      } else if (table != null) {
        next = table;
        kept = true;
      } else if (_goesOnAfter(lines[at])) {
        while (next < lines.length &&
            _breaksOff.hasMatch(lines[next - 1]) &&
            _goesOn(lines, next)) {
          next++;
        }
      }
      final source = StringBuffer();
      for (var i = at; i < next; i++) {
        source.write(lines[i]);
        if (i < next - 1) source.write(ends[i]);
      }
      final of = lines.sublist(at, next);
      kept = kept || of.any(_isKept);
      final (kind, lead, first) = kept
          ? (DraftKind.kept, '', '')
          : _readLine(of.first);
      final text = kept
          ? ''
          : [
              for (var i = 0; i < of.length; i++)
                switch (i == 0 ? first : of[i]) {
                  final words when i < of.length - 1 => words.trimRight(),
                  final words => words,
                },
            ].join('\n');
      final checked = kind == DraftKind.todo && _checked.hasMatch(lead);
      blocks.add(
        DraftBlock._(
          kind,
          text,
          checked,
          lead: lead,
          end: ends[next - 1],
          inner: of.length > 1 ? ends[at] : eol,
          read: (
            kind: kind,
            text: text,
            checked: checked,
            source: source.toString(),
          ),
        ),
      );
      at = next;
    }
    return PageDraft._(List.unmodifiable(blocks), eol);
  }

  final List<DraftBlock> blocks;

  /// The line break the body uses, for a line made here.
  final String _break;

  /// The body to save.
  String write() => [for (final block in blocks) block.source].join();

  /// The block at [at] with other words, another kind or another check.
  PageDraft change(int at, {DraftKind? kind, String? text, bool? checked}) {
    var block = _editable(at);
    if (kind == DraftKind.kept) throw ArgumentError.value(kind, 'kind');
    if (kind != null && kind != block.kind) {
      block = block._with(
        kind: kind,
        checked: false,
        lead: _leadOf(kind, at, indentOf: block),
      );
    }
    if (checked != null && block.kind == DraftKind.todo) {
      block = block._with(
        checked: checked,
        lead: checked == block.checked
            ? block._lead
            : block._lead.replaceFirst(_box, checked ? '[x]' : '[ ]'),
      );
    }
    return _of([...blocks]..[at] = block._with(text: text));
  }

  /// A new block before the one at [at], or at the end.
  PageDraft insert(int at, DraftKind kind, {String text = ''}) {
    if (kind == DraftKind.kept) throw ArgumentError.value(kind, 'kind');
    final next = [...blocks];
    // The last line may have no break yet to end it.
    final last = at == next.length && at > 0 && next.last._end.isEmpty;
    final block = DraftBlock._(
      kind,
      text,
      false,
      lead: _leadOf(kind, at, indentOf: at > 0 ? blocks[at - 1] : null),
      end: last ? '' : _break,
      inner: _break,
      read: null,
    );
    if (last) next[at - 1] = next[at - 1]._with(end: _break);
    return _of(next..insert(at, block));
  }

  /// Without the block at [at].
  PageDraft remove(int at) {
    _editable(at);
    return _of([...blocks]..removeAt(at));
  }

  DraftBlock _editable(int at) {
    final block = blocks[at];
    if (!block.editable) throw StateError('A kept block is not changed.');
    return block;
  }

  PageDraft _of(List<DraftBlock> blocks) =>
      PageDraft._(List.unmodifiable(blocks), _break);

  /// The mark of a block of [kind] standing at [at]. A list's line keeps
  /// how far [indentOf], a list's line too, stands in.
  String _leadOf(DraftKind kind, int at, {DraftBlock? indentOf}) {
    final indent = kind.isList && (indentOf?.kind.isList ?? false)
        ? _indent.stringMatch(indentOf!._lead)!
        : '';
    return switch (kind) {
      DraftKind.paragraph || DraftKind.kept => '',
      DraftKind.heading1 => '# ',
      DraftKind.heading2 => '## ',
      DraftKind.heading3 => '### ',
      DraftKind.bullet => '$indent- ',
      DraftKind.todo => '$indent- [ ] ',
      DraftKind.number => '$indent${_numberAt(at)}. ',
    };
  }

  int _numberAt(int at) {
    final before = at > 0 ? blocks[at - 1] : null;
    if (before?.kind != DraftKind.number) return 1;
    return int.parse(_digits.stringMatch(before!._lead)!) + 1;
  }
}

final _lines = RegExp(r'[^\n]*\n|[^\n]+$');
final _heading = RegExp(r'^(#{1,3}\s)(.*)$');
final _todo = RegExp(r'^(\s*[-*]\s\[[ xX]\]\s)(.*)$');
final _bullet = RegExp(r'^(\s*[-*]\s)(.*)$');
final _number = RegExp(r'^(\s*\d{1,9}[.)]\s)(.*)$');
final _box = RegExp(r'\[[ xX]\]');
final _checked = RegExp(r'\[[xX]\]');
final _indent = RegExp(r'^\s*');
final _digits = RegExp(r'\d+');
final _breaksOff = RegExp(r'\S.* {2}$');
final _between = RegExp(r'(\S)[^\S\n]*\n(?=[^\S\n]*\S)');
final _trailing = RegExp(r' {2,}$');
final _linkAlone = RegExp(
  r'^\[[^[\]\n]*\]\((?:node|file|question|task):[^()\s]+\)$',
);

/// Marks at the start of a line that the phone keeps as they are: a
/// quote or a note, a comment or HTML, a table's pipe, a directive, a
/// link with no words, a deeper heading, a rule.
final _keptMark = RegExp(
  r'^\s*(?:>|<|\||:::|\[\]\(|#{4,}\s|(?:-{3,}|\*{3,}|_{3,})\s*$)',
);

bool _isKept(String line) =>
    _keptMark.hasMatch(line) ||
    _linkAlone.hasMatch(line) ||
    line.contains('![');

(DraftKind, String, String) _readLine(String line) {
  if (_heading.firstMatch(line) case final m?) {
    final level = m[1]!.indexOf(RegExp(r'\s'));
    return (DraftKind.values[level], m[1]!, m[2]!);
  }
  if (_todo.firstMatch(line) case final m?) {
    return (DraftKind.todo, m[1]!, m[2]!);
  }
  if (_bullet.firstMatch(line) case final m?) {
    return (DraftKind.bullet, m[1]!, m[2]!);
  }
  if (_number.firstMatch(line) case final m?) {
    return (DraftKind.number, m[1]!, m[2]!);
  }
  return (DraftKind.paragraph, '', line);
}

/// Whether a break may carry [line] on into the next: a paragraph, a
/// list's line, a quote.
bool _goesOnAfter(String line) {
  if (line.trimLeft().startsWith('>')) return true;
  return !_isKept(line) && !_heading.hasMatch(line);
}

/// Whether the line at [at] can be the rest of the one before.
bool _goesOn(List<String> lines, int at) {
  final line = lines[at];
  if (line.trim().isEmpty || tableEnd(lines, at) != null) return false;
  if (line.startsWith('```')) return false;
  if (_linkAlone.hasMatch(line) && line.contains('](node:')) return true;
  return !_isKept(line) && _readLine(line).$1 == DraftKind.paragraph;
}
