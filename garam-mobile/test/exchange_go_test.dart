/// The exchange against the Go implementation, both ways round: it takes
/// what lib/remote sealed, and writes what it gives to garam for lib/remote
/// to open (`make test`).
library;

import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/host/link/exchange.dart';
import 'package:garam_remote/garam_remote.dart';

import '../remote/test/software_key.dart';
import 'host_world.dart';

void main() {
  test('a word a PC sealed in Go is heard', () async {
    final vectors = jsonDecode(
      File('../specs/remote-devices/vectors/envelopes.json').readAsStringSync(),
    ) as Json;
    final of = (vectors['cases']! as List<Object?>).cast<Json>().singleWhere(
      (one) => one['name'] == 'a host answers a phone',
    );
    final account = vectors['account']! as String;
    final list = DeviceList.read(account, [
      for (final entry in vectors['entries']! as List<Object?>)
        Signed.of(entry),
    ]);
    final own = Hash.read(of['to']);
    final phone = list.device(own)!;
    final public = KeyDocument.read(
      phone.keyDocument,
      account,
      phone,
    ).keys.singleWhere((key) => key.number == 1).key;
    final private =
        ((vectors['keys']! as Json)[own.text]! as Json)['1']! as String;
    final posted = <Envelope>[];

    final heard = await Exchange(
      account: account,
      own: own,
      list: () => list,
      identity: SoftwareKey(),
      receiving: (number, suite) => ReadAgreementKey(
        public,
        () async => Uint8List.fromList(fromBase64(private)),
      ),
      store: MemoryPeerStore(),
      now: () => of['now']! as int,
      post: (envelope) async => posted.add(envelope),
      follow: () async {},
    ).take(Envelope.of(of['envelope']));

    expect(heard!.word.name, 'refused');
    expect(
      heard.word.data,
      (jsonDecode(of['word']! as String) as Json)['data'],
    );
  });

  test('what the phone gives garam is written for Go to open', () async {
    final world = HostWorld();
    await world.start();
    final exchange = world.exchange();
    await exchange.write(
      world.host,
      'chat.write',
      data: {'chat': 'c1', 'text': '안녕 "\\\n📱', 'writtenAt': wall},
    );
    await exchange.say(world.host, 'view.open', data: {});
    await exchange.take(
      await world.from(
        'list.confirmed',
        data: {'entry': world.list.newest.text},
      ),
    );

    final cases = <Json>[
      for (final envelope in world.posted)
        {
          'name': 'the phone\'s ${(await world.reread(envelope)).word.name}',
          'to': world.host.text,
          'now': wall,
          'envelope': envelope.json,
          'word': utf8.decode((await world.reread(envelope)).word.bytes),
        },
    ];
    expect(cases, hasLength(3));
    File('build/sealed.json')
      ..createSync(recursive: true)
      ..writeAsStringSync(
        jsonEncode({
          'account': account,
          'keys': {
            world.host.text: {'1': toBase64(world.hostKey)},
          },
          'entries': [for (final entry in world.list.entries) entry.json],
          'cases': cases,
        }),
      );
  });
}
