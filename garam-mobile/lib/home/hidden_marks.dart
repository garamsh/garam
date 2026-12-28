/// The characters of a text that take no place or turn what is around
/// them, so that a screen can draw a mark where each stands.
library;

import 'package:flutter/widgets.dart';

/// A piece of a text, or the mark that stands for one character of it.
typedef Piece = ({String text, bool mark});

// The analyzer does not know these two properties, which the engine does;
// test/hidden_marks_test.dart holds both.
// ignore: valid_regexps
final _hidden = RegExp(r'[\p{Cc}\p{Cf}\p{Zl}\p{Zp}\p{DI}]', unicode: true);
// ignore: valid_regexps
final _pictograph = RegExp(r'\p{Extended_Pictographic}', unicode: true);

const _joiner = 0x200D;
const _textForm = 0xFE0E;
const _emojiForm = 0xFE0F;
const _keycap = 0x20E3;

/// Whether the character at [at] of [cluster] is a part of an emoji: the
/// joiner between two pictures, or what says how one is drawn.
bool _ofEmoji(List<int> cluster, int at) {
  bool picture(int code) => _pictograph.hasMatch(String.fromCharCode(code));
  final code = cluster[at];
  if (code == _textForm || code == _emojiForm) {
    return at > 0 &&
        (picture(cluster[at - 1]) || cluster.skip(at + 1).contains(_keycap));
  }
  return code == _joiner && at + 1 < cluster.length && picture(cluster[at + 1]);
}

/// [text] in its order, each hidden character a mark that names it. Where
/// [lines] is false a line break is hidden too.
List<Piece> marked(String text, {bool lines = true}) {
  final pieces = <Piece>[];
  final plain = StringBuffer();
  void end() {
    if (plain.isNotEmpty) pieces.add((text: plain.toString(), mark: false));
    plain.clear();
  }

  for (final character in text.characters) {
    final cluster = character.runes.toList();
    for (final (at, code) in cluster.indexed) {
      final one = String.fromCharCode(code);
      final breaks =
          code == 0x0A ||
          code == 0x09 ||
          code == 0x0D && at + 1 < cluster.length && cluster[at + 1] == 0x0A;
      if (!_hidden.hasMatch(one) || lines && breaks || _ofEmoji(cluster, at)) {
        plain.write(one);
      } else {
        end();
        final name = code.toRadixString(16).toUpperCase().padLeft(4, '0');
        pieces.add((text: '[U+$name]', mark: true));
      }
    }
  }
  end();
  return pieces;
}

/// [text] as it is seen: without what is hidden.
String seen(String text) => [
  for (final piece in marked(text, lines: false))
    if (!piece.mark) piece.text,
].join().trim();
