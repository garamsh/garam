/// The one form of a document (Section 3 of the specification): RFC 8785
/// with integers alone, and bytes as base64url without padding.
library;

import 'dart:convert';
import 'dart:typed_data';

import 'boringssl.dart' show randomBytes;
import 'refusal.dart';

typedef Json = Map<String, Object?>;

/// The version of the format, the member v of a document.
const version = 1;

/// The most bytes of a document.
const maxDocument = 16384;

/// The highest integer every reader of JSON keeps exactly.
const maxInteger = 0x1fffffffffffff;

String toBase64(Uint8List bytes) => base64Url.encode(bytes).replaceAll('=', '');

final _base64 = RegExp(r'^[A-Za-z0-9_-]*$');

/// The bytes of a text of base64url. Every other writing of the same
/// bytes is refused.
Uint8List fromBase64(Object? text) {
  if (text is! String || !_base64.hasMatch(text) || text.length % 4 == 1) {
    throw Refusal.form;
  }
  final Uint8List bytes;
  try {
    bytes = base64Url.decode(base64Url.normalize(text));
  } on FormatException {
    throw Refusal.form;
  }
  // Bits of the last character that no byte holds.
  if (toBase64(bytes) != text) throw Refusal.form;
  return bytes.asUnmodifiableView();
}

/// 32 bytes, as a document writes them: a hash, a device's ID or a random
/// value.
extension type const Hash._(String text) {
  Hash.of(Uint8List bytes) : this._(_sized(bytes, 32));

  /// Reads one out of JSON.
  Hash.read(Object? text) : this.of(fromBase64(text));

  factory Hash.random() => Hash.of(randomBytes(32));

  Uint8List get bytes => fromBase64(text);
}

/// 16 bytes that name an approval or a word. The device that begins it
/// draws them.
extension type const RandomId._(String text) {
  RandomId.of(Uint8List bytes) : this._(_sized(bytes, 16));

  /// Reads one out of JSON.
  RandomId.read(Object? text) : this.of(fromBase64(text));

  factory RandomId.random() => RandomId.of(randomBytes(16));

  Uint8List get bytes => fromBase64(text);
}

String _sized(Uint8List bytes, int length) =>
    bytes.length == length ? toBase64(bytes) : throw Refusal.form;

bool sameBytes(Uint8List a, Uint8List b) {
  if (a.length != b.length) return false;
  for (var i = 0; i < a.length; i++) {
    if (a[i] != b[i]) return false;
  }
  return true;
}

/// Deeper than any document nests. What is deeper has a member that is not
/// known, and would take [_write] past the end of the stack.
const _deepestDocument = 16;

/// Writes a document, or a part of one, in its one form.
Uint8List encode(Object? value) {
  final out = StringBuffer();
  _write(out, value, _deepestDocument);
  return utf8.encode(out.toString());
}

/// [levels] is how many objects and lists may still be opened.
void _write(StringBuffer out, Object? value, int levels) {
  if (levels == 0 && (value is List || value is Map)) throw Refusal.form;
  switch (value) {
    case bool():
      out.write(value);
    case int() when value >= 0 && value <= maxInteger:
      out.write(value);
    case String():
      _writeText(out, value);
    case List<Object?>():
      out.write('[');
      for (final (at, one) in value.indexed) {
        if (at > 0) out.write(',');
        _write(out, one, levels - 1);
      }
      out.write(']');
    case Json():
      out.write('{');
      for (final (at, name) in (value.keys.toList()..sort()).indexed) {
        if (at > 0) out.write(',');
        _writeText(out, name);
        out.write(':');
        _write(out, value[name], levels - 1);
      }
      out.write('}');
    default:
      throw Refusal.form;
  }
}

const _escapes = {
  0x22: r'\"',
  0x5c: r'\\',
  0x08: r'\b',
  0x09: r'\t',
  0x0a: r'\n',
  0x0c: r'\f',
  0x0d: r'\r',
};

void _writeText(StringBuffer out, String text) {
  if (hasHalf(text)) throw Refusal.form;
  out.write('"');
  for (final rune in text.runes) {
    if (_escapes[rune] case final escaped?) {
      out.write(escaped);
    } else if (rune < 0x20) {
      out.write('\\u${rune.toRadixString(16).padLeft(4, '0')}');
    } else {
      out.writeCharCode(rune);
    }
  }
  out.write('"');
}

/// Whether [text] has half of a character that takes two units.
bool hasHalf(String text) =>
    text.runes.any((rune) => rune >= 0xd800 && rune <= 0xdfff);

/// Reads a document. Writing it again has to give the same bytes, which
/// refuses white space, another order, a repeated member and every other
/// writing; [read] refuses a member that is missing or not known.
T decode<T>(Uint8List document, T Function(Members members) read) {
  if (document.length > maxDocument) throw Refusal.size;
  final Object? value;
  try {
    value = jsonDecode(_textOf(document));
  } on FormatException {
    throw Refusal.form;
  }
  if (value case {'v': final int v} when v >= 0 && v != version) {
    throw Refusal.version;
  }
  if (!sameBytes(encode(value), document)) throw Refusal.form;
  return Members.all(value, read);
}

/// The members of an object, each taken once.
final class Members {
  Members._(this._left);

  /// Hands the members of [value] to [read] and refuses what it left.
  static T all<T>(Object? value, T Function(Members members) read) {
    if (value is! Json) throw Refusal.form;
    final members = Members._({...value});
    final made = read(members);
    if (members._left.isNotEmpty) throw Refusal.form;
    return made;
  }

  /// Hands the members of [value] to [read] and passes over what it left.
  static T some<T>(Object? value, T Function(Members members) read) =>
      value is Json ? read(Members._({...value})) : throw Refusal.form;

  final Json _left;

  bool has(String name) => _left.containsKey(name);

  /// Any value that is there.
  Object value(String name) => _left.remove(name) ?? (throw Refusal.form);

  T _of<T>(String name) => switch (value(name)) {
    final T value => value,
    _ => throw Refusal.form,
  };

  String text(String name) => _of<String>(name);

  int integer(String name) => _of<int>(name);

  Uint8List bytes(String name) => fromBase64(value(name));

  Hash hash(String name) => Hash.read(value(name));

  RandomId randomId(String name) => RandomId.read(value(name));

  /// The version, which [decode] read already.
  void version() => integer('v');

  List<T> list<T>(String name, T Function(Object? value) read) =>
      List.unmodifiable(_of<List<Object?>>(name).map(read));

  /// A member that may be missing, and is left out where it is empty.
  T? maybe<T>(String name, T Function(String name) read) {
    if (!has(name)) return null;
    final value = read(name);
    if (value is String && value.isEmpty ||
        value is Uint8List && value.isEmpty) {
      throw Refusal.form;
    }
    return value;
  }
}

/// An integer of a list.
int readInteger(Object? value) => value is int ? value : throw Refusal.form;

/// The text of [bytes]. Dart alone would pass over a byte order mark that
/// begins them, which JSON does not have.
String _textOf(Uint8List bytes) {
  if (bytes case [0xef, 0xbb, 0xbf, ...]) {
    throw const FormatException('a byte order mark');
  }
  return utf8.decode(bytes);
}

/// How many objects and lists of a word may stand in one another, the word
/// itself among them (Section 10.1).
const maxDepth = 10000;

/// Reads a word's bytes, which may be written in any way but one that two
/// readers would read apart: a member that is repeated at any depth, half
/// a character, a byte order mark, or more than [maxDepth] levels. It
/// throws a [FormatException].
Object? readStrictly(Uint8List bytes) {
  final text = _textOf(bytes);
  // It holds the grammar, so what follows only looks for texts.
  final value = jsonDecode(text);
  final open = <Set<String>?>[];
  for (var at = 0; at < text.length; at++) {
    if (open.length > maxDepth) throw const FormatException('too deep');
    switch (text[at]) {
      case '{':
        open.add({});
      case '[':
        open.add(null);
      case '}' || ']':
        open.removeLast();
      case '"':
        final from = at;
        for (at++; text[at] != '"'; at++) {
          if (text[at] == r'\') at++;
        }
        final said = jsonDecode(text.substring(from, at + 1)) as String;
        if (hasHalf(said)) throw const FormatException('half a character');
        final name = _colon.matchAsPrefix(text, at + 1) != null;
        if (name && !open.last!.add(said)) {
          throw const FormatException('a member is repeated');
        }
    }
  }
  return value;
}

final _colon = RegExp(r'[ \t\r\n]*:');

/// The characters nobody sees or that turn a text's direction. They are
/// listed and not read from a Unicode table, which differs by language
/// and release.
const _unseen = [
  (0x00, 0x1f),
  (0x7f, 0x9f),
  (0xad, 0xad),
  (0x61c, 0x61c),
  (0x115f, 0x1160),
  (0x200b, 0x200f),
  (0x2028, 0x202e),
  (0x2060, 0x206f),
  (0x3164, 0x3164),
  (0xfeff, 0xfeff),
  (0xffa0, 0xffa0),
];

/// Whether [text] may name a device.
bool validName(String text) {
  final runes = text.runes;
  return runes.isNotEmpty &&
      runes.length <= 64 &&
      !hasHalf(text) &&
      !runes.any(
        (rune) => _unseen.any((span) => rune >= span.$1 && rune <= span.$2),
      );
}

bool validAccount(String text) =>
    text.isNotEmpty &&
    text.length <= 200 &&
    text.codeUnits.every((unit) => unit >= 0x21 && unit <= 0x7e);
