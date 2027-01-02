/// What the person wrote and what others wrote over the same words, put
/// together block by block. A place only one of them changed takes that
/// change. A place both changed is shown to the person, and their choice
/// is for those places alone: everything else of both stays.
library;

import 'dart:math';
import 'dart:typed_data';

import 'page_draft.dart';

/// One place both changed, as each has it. Empty where that one took
/// the words away.
typedef MergePlace = ({String theirs, String mine});

/// The most blocks of one side times blocks of the other that are
/// compared one by one. A longer pair is one changed place, which asks
/// the person and loses nothing.
const mergeBound = 4000000;

final class BodyMerge {
  BodyMerge._(this._parts, this._ending);

  /// [base] is what both were written over.
  factory BodyMerge(String base, String mine, String theirs) {
    final was = _units(base);
    final ours = _units(mine);
    final others = _units(theirs);
    final inMine = _matches(was.words, ours.words);
    final inTheirs = _matches(was.words, others.words);
    final parts = <_Part>[];
    var b = 0, m = 0, t = 0;
    void between(int toB, int toM, int toT) {
      final changed = !_same(was.words.sublist(b, toB), ours, m, toM);
      final theirsChanged = !_same(was.words.sublist(b, toB), others, t, toT);
      final mineRun = ours.all.sublist(m, toM);
      final theirRun = others.all.sublist(t, toT);
      if (!changed) {
        parts.add(_Part.both(theirRun));
      } else if (!theirsChanged ||
          _same(ours.words.sublist(m, toM), others, t, toT)) {
        parts.add(_Part.both(mineRun));
      } else {
        parts.add(_Part(mineRun, theirRun));
      }
    }

    for (var at = 0; at < was.words.length; at++) {
      final inM = inMine[at], inT = inTheirs[at];
      if (inM == null || inT == null) continue;
      between(at, inM, inT);
      // Kept by both. A line break alone may differ; theirs stands
      // unless only mine changed it.
      final kept = others.all[inT].end == was.all[at].end
          ? ours.all[inM]
          : others.all[inT];
      parts.add(_Part.both([kept]));
      b = at + 1;
      m = inM + 1;
      t = inT + 1;
    }
    between(was.words.length, ours.words.length, others.words.length);

    final endsWith = _ends(mine) == _ends(base) ? theirs : mine;
    final eol = base.contains('\r\n') || theirs.contains('\r\n')
        ? '\r\n'
        : '\n';
    return BodyMerge._(parts, (eol: eol, broken: _ends(endsWith)));
  }

  final List<_Part> _parts;

  /// The line break of the bodies, and whether the whole ends in one.
  final ({String eol, bool broken}) _ending;

  List<MergePlace> get places => [
    for (final part in _parts)
      if (part.clashes) (theirs: _shown(part.theirs), mine: _shown(part.mine)),
  ];

  bool get clashes => _parts.any((part) => part.clashes);

  /// The whole body, with my words or theirs at the places both changed.
  String take({required bool mine}) {
    final units = [
      for (final part in _parts) ...mine ? part.mine : part.theirs,
    ];
    final body = StringBuffer();
    for (final (at, unit) in units.indexed) {
      body.write(unit.words);
      if (at < units.length - 1) {
        body.write(unit.end.isEmpty ? _ending.eol : unit.end);
      } else if (_ending.broken) {
        body.write(unit.end.isEmpty ? _ending.eol : unit.end);
      }
    }
    return body.toString();
  }

  static String _shown(List<_Unit> units) =>
      [for (final unit in units) unit.words].join('\n');
}

typedef _Unit = ({String words, String end});

class _Part {
  _Part(this.mine, this.theirs);

  _Part.both(List<_Unit> units) : mine = units, theirs = units;

  final List<_Unit> mine, theirs;

  bool get clashes => !identical(mine, theirs);
}

bool _ends(String body) => body.endsWith('\n');

({List<_Unit> all, List<String> words}) _units(String body) {
  final all = <_Unit>[];
  for (final block in PageDraft.read(body).blocks) {
    final source = block.source;
    final end = source.endsWith('\r\n')
        ? '\r\n'
        : source.endsWith('\n')
        ? '\n'
        : '';
    all.add((words: source.substring(0, source.length - end.length), end: end));
  }
  return (all: all, words: [for (final unit in all) unit.words]);
}

/// Whether [side] from [from] to [to] has the words [words].
bool _same(
  List<String> words,
  ({List<_Unit> all, List<String> words}) side,
  int from,
  int to,
) {
  if (words.length != to - from) return false;
  for (var i = 0; i < words.length; i++) {
    if (words[i] != side.words[from + i]) return false;
  }
  return true;
}

/// For each line of [base] that [other] kept, where it stands there: a
/// longest run of lines the two have in the same order.
List<int?> _matches(List<String> base, List<String> other) {
  final found = List<int?>.filled(base.length, null);
  final short = min(base.length, other.length);
  var head = 0;
  while (head < short && base[head] == other[head]) {
    found[head] = head;
    head++;
  }
  var tail = 0;
  while (tail < short - head &&
      base[base.length - 1 - tail] == other[other.length - 1 - tail]) {
    found[base.length - 1 - tail] = other.length - 1 - tail;
    tail++;
  }
  final rows = base.length - head - tail;
  final columns = other.length - head - tail;
  if (rows == 0 || columns == 0 || rows * columns > mergeBound) return found;

  // How long the longest such run is from each pair of lines onwards.
  final width = columns + 1;
  final length = Int32List((rows + 1) * width);
  for (var i = rows - 1; i >= 0; i--) {
    for (var j = columns - 1; j >= 0; j--) {
      length[i * width + j] = base[head + i] == other[head + j]
          ? length[(i + 1) * width + j + 1] + 1
          : max(length[(i + 1) * width + j], length[i * width + j + 1]);
    }
  }
  for (var i = 0, j = 0; i < rows && j < columns;) {
    if (base[head + i] == other[head + j]) {
      found[head + i] = head + j;
      i++;
      j++;
    } else if (length[(i + 1) * width + j] >= length[i * width + j + 1]) {
      i++;
    } else {
      j++;
    }
  }
  return found;
}
