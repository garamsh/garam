/// A PC that has bots and the phone that exchanges envelopes with it.
library;

import 'dart:typed_data';

import 'package:garam_mobile/host/link/exchange.dart';
import 'package:garam_mobile/host/link/peer_state.dart';
import 'package:garam_remote/garam_remote.dart';

import '../remote/test/software_key.dart';

const account = 'grn:example/iam/user/1000';
const wall = 1800000000000;

/// Stores as JSON, so that what a restart reads is what was written.
class MemoryPeerStore implements PeerStore {
  final kept = <Hash, Json>{};

  /// Set, the next write stores nothing.
  var fails = false;

  /// Set, the next read of that PC fails.
  Hash? unreadable;

  /// Set, every read of that PC fails.
  Hash? broken;

  @override
  var cleared = 0;

  @override
  Future<PeerState?> read(Hash peer) async {
    if (broken == peer) throw const StateLost();
    if (unreadable == peer) {
      unreadable = null;
      throw const StateLost();
    }
    final json = kept[peer];
    return json == null ? null : PeerState.read(json);
  }

  @override
  Future<void> write(Hash peer, PeerState state, {required int since}) async {
    if (since != cleared) throw const StateForgotten();
    if (broken == peer) throw const StateLost();
    if (fails) {
      fails = false;
      throw StateError('not stored');
    }
    kept[peer] = state.json;
  }

  @override
  Future<void> clear() async {
    cleared++;
    kept.clear();
  }
}

/// A key that the lock can hold back.
class LockableKey implements AgreementKey {
  LockableKey() : _made = newAgreementKey() {
    _key = ReadAgreementKey(_made.publicKey, () async {
      if (locked) throw const FormatException('locked');
      return Uint8List.fromList(_made.privateKey);
    });
  }

  final NewAgreementKey _made;
  late final ReadAgreementKey _key;
  var locked = false;

  /// Run as the key is used.
  void Function()? opening;

  Uint8List get privateKey => _made.privateKey;

  @override
  Uint8List get publicKey => _key.publicKey;

  @override
  Future<Uint8List?> agree(Uint8List peer) {
    opening?.call();
    return _key.agree(peer);
  }
}

class _Own {
  _Own(this.kind, this.name);

  final Kind kind;
  final String name;
  final identity = SoftwareKey();
  final approval = SoftwareKey();
  final receiving = LockableKey();
  final _p256 = SoftwareKey();
  late final Device device;

  Device _device(Signed keys) => Device(
    approvalKey: ApprovalKey.p256(approval.publicKey),
    identityKey: identity.publicKey,
    keyDocument: keys,
    kind: kind,
    name: name,
    role: kind == Kind.phone ? Role.viewer : Role.both,
    suites: kind == Kind.pc ? const [1, 2] : const [1],
  );

  Future<Signed> keyDocument(
    int sequence,
    List<(int, AgreementKey)> keys,
    Hash id,
  ) => KeyDocument(
    account: account,
    at: wall,
    device: id,
    keys: [
      for (final (number, key) in keys)
        ReceivingKey(key: key.publicKey, number: number, suites: const [1]),
      // The browser's suite, which a PC opens and a phone does not.
      if (kind == Kind.pc)
        ReceivingKey(key: _p256.publicKey, number: 2, suites: const [2]),
    ],
    sequence: sequence,
  ).sign(identity);

  Future<void> make() async {
    final id = _device(Signed(Uint8List(0), Uint8List(0))).id;
    device = _device(await keyDocument(1, [(1, receiving)], id));
  }
}

class HostWorld {
  final phone = _Own(Kind.phone, '휴대폰');
  final pc = _Own(Kind.pc, 'PC');
  late DeviceList list;
  final store = MemoryPeerStore();

  /// The phone's clock.
  var now = wall;

  /// What the phone gave garam.
  final posted = <Envelope>[];

  /// Set, garam takes nothing.
  var down = false;

  /// Set, garam's answer to an envelope is lost.
  var unanswered = false;

  /// Each takes so long to be given to garam, the first given first.
  final delays = <Duration>[];

  /// How often the list was asked to be followed.
  var follows = 0;

  /// The words that ended, and whether the PC may have them.
  final arrived = <bool>[];

  /// Run as an envelope is given to garam.
  void Function()? posting;

  final ended = <String>[];

  Moment get _moment => Moment(wall: now, running: Duration.zero);

  Future<void> start() async {
    await phone.make();
    await pc.make();
    list = await DeviceList.begin(account, wall, pc.device, pc.approval);
    await _add(phone);
  }

  /// The PC allows [device].
  Future<void> _add(_Own device) async {
    final scan = AsListed(
      list: list,
      device: pc.device,
      identity: pc.identity,
      adds: device.kind,
    ).beginScan(_moment);
    final shown = await AsNew(
      account: account,
      device: device.device,
      identity: device.identity,
    ).showCode(scan.approvalId, _moment);
    final answer = await scan
        .scan(shown.next.code, _moment)
        .offer(shown.own, _moment);
    list.take(await list.signAdd(answer.newcomer, _moment, pc.approval));
  }

  final _others = <Hash, _Own>{};
  final _otherNumbers = <Hash, Numbers>{};

  /// Another PC that has bots, now listed.
  Future<Hash> addPc() async {
    final other = _Own(Kind.pc, '다른 PC');
    await other.make();
    await _add(other);
    _others[other.device.id] = other;
    return other.device.id;
  }

  Hash get host => pc.device.id;

  Exchange exchange({
    Hash? own,
    void Function(Hash, RandomId, SendRequest)? onSend,
  }) => Exchange(
    onSend: onSend,
    account: account,
    own: own ?? phone.device.id,
    list: () => list,
    identity: phone.identity,
    receiving: (number, suite) =>
        number == 1 && suite == 1 ? phone.receiving : null,
    store: store,
    now: () => now,
    post: (envelope) async {
      posting?.call();
      if (delays.isNotEmpty) await Future<void>.delayed(delays.removeAt(0));
      if (down) throw const NotTaken();
      posted.add(envelope);
      if (unanswered) throw const FormatException('no answer');
    },
    follow: () async => follows++,
    onEnded: (to, word, {required mayHaveArrived}) {
      ended.add(word.name);
      arrived.add(mayHaveArrived);
    },
  );

  /// The receiving key of the PC that opens what was given to it, by the
  /// number.
  final keys = <int, AgreementKey>{};
  final _numbers = Numbers();

  /// Opens [envelope] as the PC does, or as the other PC [by].
  Future<Taken> open(Envelope envelope, {Hash? by}) => Recipient(
    account: account,
    self: by ?? host,
    list: list,
    key: (number, suite) => by != null
        ? _others[by]!.receiving
        : number == 1
        ? pc.receiving
        : keys[number],
    numbers: (from) =>
        by == null ? _numbers : _otherNumbers.putIfAbsent(by, Numbers.new),
  ).open(envelope, now, (taken) async {});

  Uint8List get hostKey => pc.receiving.privateKey;

  /// Opens [envelope] as a PC that keeps nothing does.
  Future<Taken> reread(Envelope envelope) => Recipient(
    account: account,
    self: host,
    list: list,
    key: (number, suite) => pc.receiving,
    numbers: (from) => Numbers(),
  ).open(envelope, now, (taken) async {});

  /// The words the PC reads of what was given to it since it last looked.
  Future<List<Taken>> heard() async {
    final taken = [for (final one in posted) await open(one)];
    posted.clear();
    return taken;
  }

  final _next = <EnvelopeClass, int>{};
  var _at = wall;

  /// Seals a word of the PC to the phone.
  Future<Envelope> from(
    String name, {
    Json? data,
    EnvelopeClass envelopeClass = EnvelopeClass.kept,
    int? number,
    RandomId? answers,
    int received = 0,
    Hash? listed,
    Hash? by,
  }) async {
    final given = number ?? (_next[envelopeClass] ?? 0) + 1;
    _next[envelopeClass] = given;
    final at = _at = _at >= now ? _at + 1 : now;
    return seal(
      Head(
        account: account,
        at: at,
        envelopeClass: envelopeClass,
        from: by ?? host,
        key: 1,
        list: listed ?? list.newest,
        number: given,
        suite: 1,
        to: phone.device.id,
        until: at + envelopeClass.lasts.inMilliseconds,
      ),
      Word(name, data: data, answers: answers, received: received).bytes,
      phone.receiving.publicKey,
      by == null ? pc.identity : _others[by]!.identity,
    );
  }
}
