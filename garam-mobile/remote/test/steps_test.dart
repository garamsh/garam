import 'package:garam_remote/garam_remote.dart';
import 'package:garam_remote/src/offer.dart';
import 'package:test/test.dart';

import 'cast.dart' hide now;
import 'cast.dart' as wall show now;
import 'software_key.dart';

/// So many milliseconds after the approvals here begin. [set] is by how
/// much a person set the time of day on.
Moment _after(int milliseconds, {int set = 0}) => Moment(
  wall: wall.now + milliseconds + set,
  running: Duration(hours: 5, milliseconds: milliseconds),
);

final now = _after(0);

/// The first moment at which an approval that began at [now] is over, and
/// the last at which it is not.
final _over = _after(approvalLasts.inMilliseconds);
final _last = _after(approvalLasts.inMilliseconds - 1);

/// A listed computer and a new phone.
final class _Pair {
  _Pair(this.cast, this.list);

  static Future<_Pair> of() async {
    final cast = await newCast();
    return _Pair(cast, await listed(cast.pc));
  }

  final Cast cast;
  final DeviceList list;

  AsListed listedOne({Kind adds = Kind.phone, SigningKey? identity}) =>
      AsListed(
        list: list,
        device: cast.pc.device,
        identity: identity ?? cast.pc.identity,
        adds: adds,
      );

  AsNew newOne({Actor? actor, SigningKey? identity}) => AsNew(
    account: account,
    device: (actor ?? cast.phone).device,
    identity: identity ?? (actor ?? cast.phone).identity,
  );

  /// The phone's own offer in the approval [id], as garam alone could give
  /// it.
  Future<Signed> offerOf(RandomId id, Way way) => Offer.sign(
    Reading(account, id, way),
    at: wall.now,
    device: cast.phone.device,
    identity: cast.phone.identity,
  );

  /// The listed device adds the newcomer, and the new one checks the list.
  Future<void> joins(Newcomer newcomer, Sponsor sponsor) async {
    expect(newcomer.device.json, cast.phone.device.json);
    expect(sponsor.device.json, cast.pc.device.json);
    final approval = cast.pc.approval;
    await expectThrows(
      Refusal.ended,
      () => list.signAdd(newcomer, _over, approval),
    );
    final entry = await list.signAdd(newcomer, _last, approval);
    await expectThrows(Refusal.approvalList, () => list.joined(sponsor));
    list
      ..take(entry)
      ..joined(sponsor);
  }
}

void main() {
  late _Pair p;
  setUp(() async => p = await _Pair.of());

  /// Holds a step to one use, within the time.
  Future<void> expectOver(void Function(Moment now) step, {Moment? at}) =>
      expectThrows(Refusal.ended, () => step(at ?? now));

  test('by two numbers', () async {
    final tries = Tries();
    final waiting = p.listedOne().beginNumbers(now, tries);
    final atNew = await p.newOne().beginNumbers(waiting.approvalId, now, tries);
    final committed = await waiting.commitment(atNew.commitment, now);
    await expectThrows(
      Refusal.ended,
      () => waiting.commitment(atNew.commitment, now),
    );
    final first = atNew.next.offer(committed.own, now);
    await expectOver((now) => atNew.next.offer(committed.own, now));
    final typing = committed.next.offer(first.own, now);
    await expectOver((now) => committed.next.offer(first.own, now));
    final right = typing.typed(first.first, now, tries);
    await expectOver((now) => typing.typed(first.first, now, tries));
    final sponsor = first.next.typed(right.second, now, tries);
    await expectOver((now) => first.next.typed(right.second, now, tries));
    await p.joins(right.newcomer, sponsor);
  });

  test('two steps at once are one', () async {
    final waiting = p.listedOne().beginNumbers(now, Tries());
    final commitment = Hash.random();
    final one = waiting.commitment(commitment, now);
    final other = expectThrows(
      Refusal.ended,
      () => waiting.commitment(commitment, now),
    );
    await one;
    await other;
  });

  group('by two numbers, refused:', () {
    /// Goes up to the step before the typing.
    Future<({ListedTyping atListed, NewTyping atNew, String first})> steps(
      Tries tries,
    ) async {
      final waiting = p.listedOne().beginNumbers(now, tries);
      final atNew = await p.newOne().beginNumbers(
        waiting.approvalId,
        now,
        tries,
      );
      final committed = await waiting.commitment(atNew.commitment, now);
      final first = atNew.next.offer(committed.own, now);
      return (
        atListed: committed.next.offer(first.own, now),
        atNew: first.next,
        first: first.first,
      );
    }

    test('a wrong number ends the approval', () async {
      final tries = Tries();
      final at = await steps(tries);
      await expectThrows(
        Refusal.number,
        () => at.atListed.typed('x', now, tries),
      );
      await expectOver((now) => at.atListed.typed(at.first, now, tries));
      await expectThrows(Refusal.number, () => at.atNew.typed('x', now, tries));
      expect(tries.json['wrong'], [wall.now, wall.now]);
    });

    test('a number out of its time is not counted', () async {
      final tries = Tries();
      final at = await steps(tries);
      await expectOver(
        (now) => at.atListed.typed(at.first, now, tries),
        at: _over,
      );
      await expectOver(
        (now) => at.atListed.typed(at.first, now, tries),
        at: _after(-1),
      );
      await expectOver((now) => at.atNew.typed('x', now, tries), at: _over);
      expect(tries.json['wrong'], isEmpty);
      at.atListed.typed(at.first, _last, tries);
    });

    test('setting the time of day changes nothing of the time', () async {
      const hour = Duration.millisecondsPerHour;
      final tries = Tries();
      final at = await steps(tries);
      final back = _after(approvalLasts.inMilliseconds, set: -hour);
      await expectOver(
        (now) => at.atListed.typed(at.first, now, tries),
        at: back,
      );
      at.atListed.typed(at.first, _after(1000, set: hour), tries);
    });

    test('nothing is typed while numbers are closed', () async {
      final tries = Tries();
      final at = await steps(tries);
      final closed = Tries.read({'wrong': <int>[], 'until': wall.now + 1});
      await expectThrows(
        Refusal.tries,
        () => at.atListed.typed(at.first, now, closed),
      );
      at.atListed.typed(at.first, now, tries);
    });

    test('a step out of its time, and an offer not committed to', () async {
      final tries = Tries();
      final waiting = p.listedOne().beginNumbers(now, tries);
      final id = waiting.approvalId;
      final atNew = await p.newOne().beginNumbers(id, now, tries);
      await expectThrows(
        Refusal.ended,
        () => waiting.commitment(atNew.commitment, _over),
      );
      final committed = await waiting.commitment(atNew.commitment, now);
      await expectOver(
        (now) => atNew.next.offer(committed.own, now),
        at: _over,
      );
      final other = await p.newOne().beginNumbers(id, now, tries);
      final swapped = other.next.offer(committed.own, now).own;
      await expectOver((now) => committed.next.offer(swapped, now), at: _over);
      await expectThrows(
        Refusal.commit,
        () => committed.next.offer(swapped, now),
      );
    });

    test('another kind than the person chose', () async {
      final tries = Tries();
      final by = p.listedOne(adds: Kind.pc);
      var waiting = by.beginNumbers(now, tries);
      final atNew = await p.newOne().beginNumbers(
        waiting.approvalId,
        now,
        tries,
      );
      var committed = await waiting.commitment(atNew.commitment, now);
      await expectThrows(
        Refusal.kind,
        () => atNew.next.offer(committed.own, now),
      );
      waiting = by.beginNumbers(now, tries);
      final asked = await p.offerOf(waiting.approvalId, Way.numbers);
      committed = await waiting.commitment(commitmentTo(asked), now);
      await expectThrows(Refusal.kind, () => committed.next.offer(asked, now));
    });
  });

  test('by a code that the new device shows', () async {
    final scanning = p.listedOne().beginScan(now);
    final showing = await p.newOne().showCode(scanning.approvalId, now);
    expect(showing.next.approvalId, scanning.approvalId);
    await expectOver((now) => scanning.scan(showing.next.code, now), at: _over);
    final scanned = scanning.scan(showing.next.code, now);
    await expectOver((now) => scanning.scan(showing.next.code, now));
    await expectThrows(Refusal.ended, () => scanned.offer(showing.own, _over));
    final by = await scanned.offer(showing.own, now);
    await expectThrows(Refusal.ended, () => scanned.offer(showing.own, now));
    await expectOver(
      (now) => showing.next.offer(by.own, by.proof, now),
      at: _over,
    );
    final sponsor = showing.next.offer(by.own, by.proof, now);
    await expectOver((now) => showing.next.offer(by.own, by.proof, now));
    await p.joins(by.newcomer, sponsor);
  });

  test('by a code that the new device shows, refused', () async {
    final scanning = p.listedOne().beginScan(now);
    final showing = await p.newOne().showCode(scanning.approvalId, now);
    // Another device's offer in the same approval.
    final swapped = await p
        .newOne(actor: p.cast.laptop)
        .showCode(scanning.approvalId, now);
    await expectThrows(
      Refusal.offer,
      () => scanning.scan(showing.next.code, now).offer(swapped.own, now),
    );

    final again = p.listedOne().beginScan(now);
    final shown = await p.newOne().showCode(again.approvalId, now);
    final by = await again.scan(shown.next.code, now).offer(shown.own, now);
    await expectThrows(
      Refusal.proof,
      () => shown.next.offer(by.own, Hash.random(), now),
    );

    final elsewhere = await p.newOne().showCode(RandomId.random(), now);
    for (final text in [elsewhere.next.code, 'x']) {
      await expectThrows(
        Refusal.code,
        () => p.listedOne().beginScan(now).scan(text, now),
      );
    }

    final forAnother = p.listedOne(adds: Kind.browser).beginScan(now);
    final phone = await p.newOne().showCode(forAnother.approvalId, now);
    final scanned = forAnother.scan(phone.next.code, now);
    await expectThrows(Refusal.kind, () => scanned.offer(phone.own, now));
  });

  test('by a code that the listed device shows', () async {
    final showing = await p.listedOne().showCode(now);
    final scanned = p.newOne().scan(showing.next.code, now);
    expect(scanned.approvalId, showing.next.approvalId);
    await expectThrows(Refusal.ended, () => scanned.offer(showing.own, _over));
    final by = await scanned.offer(showing.own, now);
    await expectThrows(Refusal.ended, () => scanned.offer(showing.own, now));
    await expectOver(
      (now) => showing.next.offer(by.own, by.proof, now),
      at: _over,
    );
    final newcomer = showing.next.offer(by.own, by.proof, now);
    await expectOver((now) => showing.next.offer(by.own, by.proof, now));

    // Where garam took another entry first, it refuses this one, and the
    // person is asked again and it is signed anew. From garam it would be
    // a fork.
    final entry = await p.list.signAdd(newcomer, now, p.cast.pc.approval);
    p.list.take(await signAdd(p.list, p.cast.browser, p.cast.pc));
    await expectThrows(Refusal.fork, () => p.list.take(entry));
    await p.joins(newcomer, by.sponsor);
  });

  test('by a code that the listed device shows, refused', () async {
    await expectThrows(Refusal.code, () => p.newOne().scan('x', now));
    final showing = await p.listedOne().showCode(now);
    final other = await p.listedOne().showCode(now);
    await expectThrows(
      Refusal.offer,
      () => p.newOne().scan(other.next.code, now).offer(showing.own, now),
    );
    final by = await p
        .newOne()
        .scan(showing.next.code, now)
        .offer(showing.own, now);
    await expectThrows(
      Refusal.proof,
      () => showing.next.offer(by.own, Hash.random(), now),
    );

    final forAnother = await p.listedOne(adds: Kind.pc).showCode(now);
    final code = forAnother.next.code;
    await expectThrows(
      Refusal.kind,
      () => p.newOne().scan(code, now).offer(forAnother.own, now),
    );
    // The new device's own offer, with the proof the code gives.
    final asked = await p.offerOf(forAnother.next.approvalId, Way.qr);
    final proof = QrCode.read(code, byNew: false).prove(asked);
    await expectThrows(
      Refusal.kind,
      () => forAnother.next.offer(asked, proof, now),
    );
    final id = RandomId.random();
    final last = await p.newOne().showCode(id, now);
    final own = await p.offerOf(id, Way.qr);
    final proven = QrCode.read(last.next.code, byNew: true).prove(own);
    await expectThrows(Refusal.offer, () => last.next.offer(own, proven, now));
  });

  test('a key that is locked gives nothing', () async {
    final locked = LockedKey(p.cast.phone.identity.publicKey);
    final own = p.newOne(identity: locked);
    final by = p.listedOne(identity: locked);
    final id = RandomId.random();
    Future<void> fails(Future<Object?> Function() step) =>
        expectLater(step, throwsStateError);

    await fails(() => own.beginNumbers(id, now, Tries()));
    await fails(() => own.showCode(id, now));
    await fails(() => by.showCode(now));
    final waiting = by.beginNumbers(now, Tries());
    await fails(() => waiting.commitment(Hash.random(), now));
    await expectThrows(
      Refusal.ended,
      () => waiting.commitment(Hash.random(), now),
    );
    final shown = await p.listedOne().showCode(now);
    final scanned = own.scan(shown.next.code, now);
    await fails(() => scanned.offer(shown.own, now));
  });
}
