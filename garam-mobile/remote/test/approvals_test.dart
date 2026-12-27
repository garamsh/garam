import 'dart:convert';

import 'package:garam_remote/garam_remote.dart';
import 'package:garam_remote/src/approval.dart' show checkNumber;
import 'package:garam_remote/src/offer.dart';
import 'package:test/test.dart';

import 'cast.dart';

/// The approval that the offers of the vectors are of.
Reading _reading(Json one) => Reading(
  account,
  RandomId.read(one['approval']),
  Way.values.byName(one['way']! as String),
);

void main() {
  final file = vectors<Json>('approvals.json');

  group('an offer', () {
    for (final one in casesOf(file['offers'])) {
      test(one['name'], () async {
        final reading = _reading(one);
        final offer = Signed.of(one['offer']);
        final kind = Kind(one['kind']! as String);
        await expectRefused(one['refused'], () {
          one['by'] == 'new'
              ? reading.ofNew(offer, kind)
              : reading.ofListed(offer, kind);
        });
      });
    }
  });

  group('two numbers', () {
    for (final one in casesOf(file['numbers'])) {
      test(one['name'], () async {
        final ofNew = Signed.of(one['new']);
        await expectRefused(
          one['refused'],
          () => checkCommitment(Hash.read(one['commitment']), ofNew),
        );
        if (one['refused'] != null) return;
        final numbers = numbersOf(ofNew, Signed.of(one['listed']));
        expect(numbers.first, one['first']);
        expect(numbers.second, one['second']);
      });
    }
  });

  group('a code', () {
    for (final one in casesOf(file['qr'])) {
      test(one['name'], () async {
        await expectRefused(one['refused'], () {
          final text = one['text']! as String;
          final code = QrCode.read(text, byNew: one['byNew']! as bool);
          expect(code.text, text);
          code
            ..checkOffer(Signed.of(one['shown']))
            ..checkProof(Signed.of(one['scanning']), Hash.read(one['proof']));
        });
      });
    }
  });

  group('the PC a code names', () {
    for (final one in casesOf(file['qr'])) {
      // The codes that a listed device shows.
      if (one['byNew'] == true || one['refused'] != null) continue;
      test(one['name'], () {
        final text = one['text']! as String;
        final shown = Signed.of(one['shown']);
        final adds = Signed.of(one['shown']).document;
        final kind = Kind(
          (jsonDecode(utf8.decode(adds)) as Json)['adds']! as String,
        );
        ({RandomId approval, Device device, ListPlace list}) name(
          Signed offer,
        ) => shownBy(text, offer, account: account, own: kind);

        expect(name(shown).device.kind, isNot(Kind.browser));
        expect(() => name(Signed.of(one['scanning'])), throwsA(Refusal.offer));
      });
    }
  });

  test('an offer other than the one the code is of names no PC', () async {
    final c = await newCast();
    final list = await listed(c.pc);
    final shown = await AsListed(
      list: list,
      device: c.pc.device,
      identity: c.pc.identity,
      adds: Kind.phone,
    ).showCode(const Moment(wall: now, running: Duration.zero));
    final other = await Offer.sign(
      Reading(account, shown.next.approvalId, Way.qr),
      at: now,
      device: c.pc.device,
      identity: c.pc.identity,
      adds: Kind.phone,
      list: (hash: list.newest, id: Hash.random(), sequence: 1),
    );

    await expectThrows(
      Refusal.offer,
      () => shownBy(shown.next.code, other, account: account, own: Kind.phone),
    );
  });

  test('the code of either side is told from other texts', () {
    for (final one in casesOf(file['qr'])) {
      if (one['refused'] != null) continue;
      for (final byNew in [true, false]) {
        expect(
          isCode(one['text']! as String, byNew: byNew),
          (one['byNew'] == true) == byNew,
        );
      }
    }
    for (final text in ['', 'RD1.', 'RD1.abc', 'https://example.com']) {
      expect(isCode(text, byNew: false), isFalse);
    }
  });

  group('a number that is typed', () {
    for (final one in casesOf(file['typed'])) {
      test(one['name'], () async {
        await expectRefused(
          one['refused'],
          () => checkNumber(
            one['right']! as String,
            one['typed']! as String,
            now,
            Tries(),
          ),
        );
      });
    }
  });

  group('wrong numbers', () {
    for (final one in casesOf(file['tries'])) {
      test(one['name'], () async {
        var tries = Tries();
        for (final at in (one['wrong']! as List<Object?>).cast<int>()) {
          await expectThrows(
            Refusal.number,
            () => checkNumber('012345', '012346', at, tries),
          );
          // Kept across a restart.
          tries = Tries.read(tries.json);
        }
        final at = Moment(wall: one['at']! as int, running: Duration.zero);
        final c = await newCast();
        final listedOne = AsListed(
          list: await listed(c.pc),
          device: c.pc.device,
          identity: c.pc.identity,
          adds: Kind.phone,
        );
        final newOne = AsNew(
          account: account,
          device: c.phone.device,
          identity: c.phone.identity,
        );
        await expectRefused(
          one['refused'],
          () => listedOne.beginNumbers(at, tries),
        );
        await expectRefused(
          one['refused'],
          () => newOne.beginNumbers(RandomId.random(), at, tries),
        );
      });
    }
  });

  group('the new device joins', () {
    // The one offer of the listed device that all of them are made from.
    final reading = _reading(
      casesOf(file['offers']).firstWhere((one) => one['by'] == 'listed'),
    );
    for (final one in casesOf(file['joins'])) {
      test(one['name'], () async {
        final list = DeviceList.read(account, signedOf(one['entries']));
        final own = Device.of(one['own']);
        final sponsor = Sponsor.of(
          own,
          reading.ofListed(Signed.of(one['listed']), own.kind),
        );
        await expectRefused(one['refused'], () => list.joined(sponsor));
      });
    }
  });
}
