import 'package:garam_remote/garam_remote.dart';
import 'package:garam_remote/src/document.dart' show Purpose;
import 'package:test/test.dart';

import 'cast.dart';

void main() {
  final lists = vectors<Json>('list.json');

  group('entries', () {
    for (final one in casesOf(lists['cases'])) {
      test(one['name'], () async {
        final entries = signedOf(one['entries']);
        final reason = one['refused'];
        final before = reason == null
            ? entries
            : entries.sublist(0, entries.length - 1);
        if (before.isEmpty) {
          await expectRefused(reason, () => DeviceList.read(account, entries));
          return;
        }
        final list = DeviceList.read(account, before);
        if (reason != null) {
          await expectRefused(reason, () => list.take(entries.last));
        }
        expect(list.newest.text, one['newest']);
        expect(list.sequence, before.length);
        expect(list.id.text, one['id']);
        expect([for (final device in list.devices) device.id], one['devices']);
      });
    }
  });

  group('a whole list, after', () {
    for (final one in casesOf(lists['after'])) {
      test(one['name'], () async {
        final list = DeviceList.read(account, signedOf(one['entries']));
        await expectRefused(
          one['refused'],
          () => list.goesOnFrom(Hash.read(one['last'])),
        );
      });
    }
  });

  group('the next key document', () {
    final file = vectors<Json>('key-documents.json');
    final device = Device.of(file['device']);
    for (final one in casesOf(file['cases'])) {
      test(one['name'], () async {
        final held = Signed.of(one['held']);
        int? sequence;
        await expectRefused(one['refused'], () {
          final next = Signed.of(one['next']);
          sequence = KeyDocument.next(held, next, account, device).sequence;
        });
        expect(sequence, one['sequence']);
      });
    }
  });

  test('an account is of visible characters, 200 at most', () async {
    await expectRefused('first', () => DeviceList.read(account, []));
    final c = await newCast();
    for (final (name, reason) in [
      ('a' * 200, 'device'),
      ('a' * 201, 'account'),
      ('', 'account'),
      ('a b', 'account'),
      ('a\u00e9', 'account'),
    ]) {
      // Its key document is of another account, which is checked after.
      await expectRefused(
        reason,
        () => DeviceList.begin(name, now, c.pc.device, c.pc.approval),
        name,
      );
    }
  });

  test('nothing that a list gives out changes it', () async {
    final c = await newCast();
    final list = await listed(c.pc, [c.tablet]);
    expect(() => list.entries.clear(), throwsUnsupportedError);
    expect(() => list.devices.clear(), throwsUnsupportedError);
    final device = list.device(c.tablet.id)!;
    expect(() => device.suites.clear(), throwsUnsupportedError);
    expect(() => device.identityKey[1] ^= 1, throwsUnsupportedError);
    for (final signed in [list.entries.first, device.keyDocument]) {
      expect(() => signed.document[1] ^= 1, throwsUnsupportedError);
      expect(() => signed.signature[1] ^= 1, throwsUnsupportedError);
    }
  });

  test('a session is claimed with the identity key', () async {
    final file = vectors<Json>('sessions.json');
    final given = Signed.of((casesOf(file['cases']).first)['claim']);
    final list = DeviceList.read(account, signedOf(file['entries']));
    final device = list.devices.first;
    final c = await newCast();
    final own = await signClaim(
      account: account,
      at: now,
      device: device.id,
      session: 'session-1',
      identity: c.phone.identity,
    );
    expect(own.document, given.document);
    expect(given.isBy(device.identityKey, Purpose.session), isTrue);
    expect(own.isBy(c.phone.identity.publicKey, Purpose.session), isTrue);
  });
}
