import 'dart:convert';
import 'dart:io';

import 'package:garam_remote/garam_remote.dart';
import 'package:garam_remote/src/shapes.dart';
import 'package:test/test.dart';

import 'cast.dart';

/// What [to] makes of [text] from [from] in an envelope of the class.
Future<Taken> _say(
  DeviceList list,
  Actor from,
  Actor to,
  EnvelopeClass envelopeClass,
  String text,
) async => recipientOf(to, list).open(
  await sealTo(headOf(from, to, list, envelopeClass), from, to, text),
  now,
  stored,
);

void main() {
  final cases = casesOf(vectors<Object>('words.json'));

  group('a word', () {
    late Cast c;
    late DeviceList list;
    setUpAll(() async {
      c = await newCast();
      list = await listed(c.pc, [c.laptop, c.phone, c.browser]);
    });
    for (final (at, one) in cases.indexed) {
      test('$at: ${one['name']}', () async {
        final text = one['word']! as String;
        Word? got;
        // One of these pairs may say it in one of the classes.
        for (final (from, to) in [
          (c.browser, c.pc),
          (c.pc, c.browser),
          (c.pc, c.laptop),
        ]) {
          for (final envelopeClass in EnvelopeClass.values) {
            final taken = await _say(list, from, to, envelopeClass, text);
            if (taken.refused == null) {
              got = taken.word;
            } else if (one['refused'] != null) {
              expect(taken.refused!.reason, one['refused']);
            }
          }
        }
        if (one['refused'] != null) {
          expect(got, isNull);
          return;
        }
        final again = jsonDecode(utf8.decode(got!.bytes)) as Json;
        final given = jsonDecode(text) as Json;
        // A member of the word itself that nobody knows goes.
        given.removeWhere((name, _) => name == 'new' || name == 'Oldest');
        expect(again, given);
      });
    }
  });

  test('a word that is not written', () async {
    await expectThrows(Refusal.unknownWord, () => Word('terminal.open').bytes);
    await expectThrows(Refusal.word, () => Word('erased').bytes);
    await expectThrows(Refusal.word, () => Word('ack', data: {}).bytes);
    await expectThrows(
      Refusal.word,
      () => Word('erased', data: {'number': '1'}).bytes,
    );
    await expectThrows(Refusal.word, () => Word('ack', oldest: 0).bytes);
    await expectThrows(
      Refusal.word,
      () => Word('refused', data: {'reason': 'word'}).bytes,
    );
    final half = {'bot': 'b1', 'text': '\ud83d', 'writtenAt': now};
    await expectThrows(
      Refusal.word,
      () => Word('chat.write', data: half).bytes,
    );
    final long = {'bot': 'b1', 'text': 'a' * maxWord, 'writtenAt': now};
    await expectThrows(
      Refusal.size,
      () => Word('chat.write', data: long).bytes,
    );
  });

  // Every word of the specification's table is taken in its class and from
  // the devices it names, and in no other way.
  test('the table of words', () async {
    final spec = File('$specification/spec.md').readAsStringSync();
    final from = spec.indexOf('### 10.2 The words');
    final table = spec.substring(from, spec.indexOf('"PC to PC" is', from));
    final name = RegExp('`([a-z_.]+)`');
    final rules = {
      for (final line in table.split('\n'))
        if (line.split('|') case [_, final words, final of, final ways, _, _])
          for (final word in name.allMatches(words))
            word[1]!: (of: of.trim(), ways: ways.trim().split(', ')),
    };
    expect(rules, hasLength(32));
    final texts = {
      for (final one in cases)
        if (one['refused'] == null) one['name']: one['word']! as String,
    };

    final c = await newCast();
    final guest = await Actor.of(Kind.pc, Role.viewer, 'Viewer', [1]);
    final list = await listed(c.pc, [c.laptop, c.phone, c.browser, guest]);
    const asks = 'viewer to host', answers = 'host to viewer';
    for (final (from, to, ways) in [
      (c.phone, c.laptop, [asks]),
      (guest, c.laptop, [asks]),
      (c.browser, c.laptop, [asks, 'browser to host']),
      (c.laptop, c.phone, [answers]),
      (c.laptop, guest, [answers]),
      (c.laptop, c.browser, [answers]),
      (c.pc, c.laptop, [asks, 'PC to PC']),
      (c.laptop, c.pc, [answers, 'PC to PC']),
    ]) {
      for (final MapEntry(key: word, value: rule) in rules.entries) {
        final may = rule.ways.any(
          (way) => way == 'either' || ways.contains(way),
        );
        for (final envelopeClass in EnvelopeClass.values) {
          final taken = await _say(list, from, to, envelopeClass, texts[word]!);
          expect(
            taken.refused,
            may && envelopeClass.name == rule.of ? isNull : Refusal.word,
            reason:
                '$word from ${from.device.name} to ${to.device.name} '
                'as ${envelopeClass.name}',
          );
        }
      }
    }
  });

  // The shapes have the members of the published schema, no more and no
  // fewer, each of its type, and need those that it requires.
  test('the shapes are those of the schema', () {
    final schema = jsonDecode(
      File('$specification/words.schema.json').readAsStringSync(),
    ) as Json;
    final defs = (schema[r'$defs']! as Json).cast<String, Json>();
    expect({
      for (final name in dataShapes.keys) 'data.$name',
    }, defs.keys.where((name) => name.startsWith('data.')).toSet());
    for (final MapEntry(key: name, value: shape) in dataShapes.entries) {
      _sameShape(defs, name, defs['data.$name']!, shape);
    }
  });
}

void _sameShape(Map<String, Json> defs, String at, Json schema, Shape shape) {
  Json followed(Json schema) => switch (schema[r'$ref']) {
    final String ref => followed(defs[ref.substring(r'#/$defs/'.length)]!),
    _ => schema,
  };

  Json members(Json schema) => schema['properties'] as Json? ?? {};
  Set<String> required(Json schema) => {
    ...(schema['required'] as List<Object?>? ?? []).cast<String>(),
  };

  final one = followed(schema);
  final forms = members(one).isEmpty
      ? [
          for (final form in one['oneOf'] as List<Object?>? ?? [])
            followed(form! as Json),
        ]
      : <Json>[];
  switch (shape) {
    case Leaf(:final type):
      expect(one['const'] is String ? 'string' : one['type'], type, reason: at);
    case ListOf(:final of):
      expect(one['type'], 'array', reason: at);
      _sameShape(defs, '$at[]', one['items']! as Json, of);
    case ObjectOf():
      // One shape for every form: it has all their members, and needs
      // those that each form does.
      final whole = forms.isEmpty ? [one] : forms;
      expect(whole.map((form) => form['type']), everyElement('object'));
      final all = {for (final form in whole) ...members(form)};
      expect(
        {...shape.required.keys, ...shape.optional.keys},
        all.keys.toSet(),
        reason: at,
      );
      expect(
        shape.required.keys.toSet(),
        whole.map(required).reduce((a, b) => a.intersection(b)),
        reason: at,
      );
      for (final MapEntry(key: name, value: of) in {
        ...shape.required,
        ...shape.optional,
      }.entries) {
        _sameShape(defs, '$at.$name', all[name]! as Json, of);
      }
  }
}
