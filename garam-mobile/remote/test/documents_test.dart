import 'dart:convert';

import 'package:garam_remote/src/codec.dart';
import 'package:garam_remote/src/document.dart';
import 'package:test/test.dart';

import 'cast.dart';

void main() {
  final file = vectors<Json>('documents.json');

  group('encode', () {
    for (final one in casesOf(file['encode'])) {
      test(one['name'], () async {
        List<int>? document;
        await expectRefused(
          one['refused'],
          () => document = encode(jsonDecode(one['json']! as String)),
        );
        if (one['refused'] == null) {
          expect(
            utf8.decode(document!),
            utf8.decode(fromBase64(one['document'])),
          );
        }
      });
    }
  });

  test('a name', () {
    for (final one in casesOf(file['names'])) {
      final name = one['name']! as String;
      expect(validName(name), one['valid'], reason: jsonEncode(name));
    }
    expect(validName('a\ud83d'), isFalse, reason: 'half a character');
  });

  test('the input and the hash of a purpose', () {
    for (final one in casesOf(file['purposes'])) {
      final purpose = Purpose.values.singleWhere(
        (purpose) => purpose.label == one['purpose'],
      );
      final data = fromBase64(one['data']);
      expect(purpose.input([data]), fromBase64(one['input']));
      expect(purpose.hash([data]).text, one['hash']);
    }
  });

  test('bytes have one writing alone', () async {
    expect(fromBase64('_-8'), [0xff, 0xef]);
    for (final other in ['_-8=', '/+8', '_-9', '_-\n8', '_-8\n', '_', 1]) {
      await expectRefused('form', () => fromBase64(other), '$other');
    }
    await expectRefused('form', () => RandomId.read('A' * 43));
    await expectRefused('form', () => Hash.read('A' * 22));
  });

  test('a member of a word is read once', () {
    Object? read(String text) => readStrictly(utf8.encode(text));
    expect(read(r'{"a":{"b":1},"c":[{"b":"\"b\":"},{"b":2}]}'), isMap);
    for (final text in [
      '{"a":1,"a":1}',
      r'{"a":1,"\u0061":1}',
      '{"a" : 1, "a" : 1}',
      '[{"a":{"b":1,"c":[],"b":1}}]',
      r'{"a":"\ud83d"}',
      r'{"\ud83d":1}',
      '{"a":1} 2',
    ]) {
      expect(() => read(text), throwsFormatException, reason: text);
    }
  });
}
