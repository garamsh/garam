import 'dart:convert';
import 'dart:io';

import 'package:garam_remote/garam_remote.dart';
import 'package:test/test.dart';

import 'cast.dart';

/// The other way round than envelopes_test.dart, which opens what Go
/// sealed: this writes envelopes in the form of envelopes.json, and `make
/// test` has lib/remote open them.
void main() {
  test('envelopes for lib/remote to open', () async {
    final c = await newCast();
    final list = await listed(c.pc, [c.laptop, c.phone, c.browser]);
    final cases = <Json>[];
    Future<void> add(Actor from, Actor to, EnvelopeClass of, Word word) async {
      for (final suite in to.device.suites) {
        final head = headOf(from, to, list, of, suite: suite);
        final sealed = await seal(
          head,
          word.bytes,
          to.receiving.publicKey,
          from.identity,
        );
        cases.add({
          'name':
              '${word.name} to ${to.device.name} by suite $suite, '
              '${sealed.ciphertext!.length} bytes',
          'to': to.id.text,
          'now': now,
          'envelope': sealed.json,
          'word': utf8.decode(word.bytes),
        });
      }
    }

    const live = EnvelopeClass.live, kept = EnvelopeClass.kept;
    await add(c.phone, c.pc, live, Word('view.get', data: {'after': 3}));
    await add(c.browser, c.pc, EnvelopeClass.latest, Word('opened'));
    Word write(String text) =>
        Word('chat.write', data: {'bot': 'b1', 'text': text, 'writtenAt': now});
    await add(c.phone, c.laptop, kept, write('안녕 "\\\n📱'));
    final rest = maxWord - write('').bytes.length;
    for (final length in [1000, 4000, rest]) {
      await add(c.phone, c.laptop, kept, write('a' * length));
    }
    final receipt = Word(
      'receipt',
      answers: RandomId.random(),
      data: {'outcome': 'received'},
      received: 4,
      oldest: 2,
    );
    await add(c.pc, c.phone, kept, receipt);
    await add(c.pc, c.browser, kept, receipt);

    File('build/sealed.json')
      ..createSync(recursive: true)
      ..writeAsStringSync(
        jsonEncode({
          'account': account,
          'keys': {
            for (final one in [c.pc, c.laptop, c.phone, c.browser])
              one.id.text: toBase64(one.receivingPrivate),
          },
          'entries': [for (final entry in list.entries) entry.json],
          'leaving': (await signLeaving(c.browser, list.newest)).json,
          'cases': cases,
        }),
      );
  });
}
