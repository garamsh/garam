import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/home/hidden_marks.dart';

String _drawn(String text, {bool lines = true}) =>
    marked(text, lines: lines).map((piece) => piece.text).join();

void main() {
  test('each hidden character is named where it stands', () {
    for (final (text, drawn) in [
      ('a\u200Bb', 'a[U+200B]b'),
      ('a\u202Eb', 'a[U+202E]b'),
      ('a\u2066b', 'a[U+2066]b'),
      ('a\u00ADb', 'a[U+00AD]b'),
      ('a\u{E0041}b', 'a[U+E0041]b'),
      ('a\u200Db', 'a[U+200D]b'),
      ('a\uFE0Fb', 'a[U+FE0F]b'),
      ('👍\u200Dx', '👍[U+200D]x'),
      ('a\u2028b', 'a[U+2028]b'),
      ('a\rb', 'a[U+000D]b'),
      ('a\u0007', 'a[U+0007]'),
    ]) {
      expect(_drawn(text), drawn);
    }
  });

  test('what draws an emoji stays', () {
    for (final text in ['❤️', '👨‍👩‍👧', '🏳️‍🌈', '👩🏽‍💻', '1️⃣', '☝︎']) {
      expect(_drawn(text), text);
    }
  });

  test('a line break is hidden only where there are no lines', () {
    expect(_drawn('a\r\nb\tc'), 'a\r\nb\tc');
    expect(_drawn('a\nb', lines: false), 'a[U+000A]b');
  });

  test('a name of hidden characters is no name', () {
    expect(seen(' \u200B\u2060 '), '');
    expect(seen('\u200B이지민'), '이지민');
  });
}
