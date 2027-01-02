import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/devices/joining.dart';
import 'package:garam_mobile/devices/kept_list.dart';
import 'package:garam_mobile/devices/link_port.dart';
import 'package:garam_mobile/devices/phone_keys.dart';
import 'package:garam_mobile/devices/new_list.dart';
import 'package:garam_mobile/devices/relay.dart';
import 'package:garam_remote/garam_remote.dart';

import '../remote/test/software_key.dart';

const _account = 'grn:example/iam/user/1000';
const _wall = 1800000000000;

/// A listed or a new device: its keys and what it says of itself.
class _Device {
  _Device._(this.identity, this.approval, this.device);

  static Future<_Device> pc(String name, [Kind kind = Kind.pc]) async {
    final identity = SoftwareKey();
    final approval = SoftwareKey();
    Device device(Signed keys) => Device(
      approvalKey: ApprovalKey.p256(approval.publicKey),
      identityKey: identity.publicKey,
      keyDocument: keys,
      kind: kind,
      name: name,
      role: kind == Kind.pc ? Role.both : Role.viewer,
      suites: const [1, 2],
    );
    final id = device(Signed(Uint8List(0), Uint8List(0))).id;
    final keys = await KeyDocument(
      account: _account,
      at: _wall,
      device: id,
      keys: [
        ReceivingKey(
          key: newAgreementKey().publicKey,
          number: 1,
          suites: const [1],
        ),
        ReceivingKey(
          key: SoftwareKey().publicKey,
          number: 2,
          suites: const [2],
        ),
      ],
      sequence: 1,
    ).sign(identity);
    return _Device._(identity, approval, device(keys));
  }

  final SoftwareKey identity, approval;
  final Device device;
}

/// A PC with a list of its own, which shows a code and adds who scans it,
/// as the specification's package has a listed device do it.
class _Pc {
  _Pc._(this.list, this.self, this.showing) : listedOffer = showing.own;

  static Future<_Pc> start([Kind kind = Kind.pc]) async {
    final self = await _Device.pc('작업실 노트북', kind);
    final list = await DeviceList.begin(
      _account,
      _wall,
      self.device,
      self.approval,
    );
    return _Pc._(list, self, await _show(list, self, Kind.phone));
  }

  static Future<({Signed own, ListedShowing next})> _show(
    DeviceList list,
    _Device by,
    Kind adds,
  ) => AsListed(
    list: list,
    device: by.device,
    identity: by.identity,
    adds: adds,
  ).showCode(_moment());

  final DeviceList list;
  final _Device self;
  ({Signed own, ListedShowing next}) showing;
  Signed listedOffer;

  Future<void> _add(
    ({Signed own, ListedShowing next}) shown,
    _Device by,
    Signed offer,
    Hash proof,
  ) async {
    final newcomer = shown.next.offer(offer, proof, _moment());
    list.take(await list.signAdd(newcomer, _moment(), by.approval));
  }

  Future<void> showAgain() async {
    showing = await _show(list, self, Kind.phone);
    listedOffer = showing.own;
  }

  /// Adds the phone whose offer and proof came.
  Future<void> allow(Signed offer, Hash proof) =>
      _add(showing, self, offer, proof);

  /// Adds [other] as a PC would be, then shows the phone a new code.
  Future<_Device> withAnother() async {
    final other = await _Device.pc('거실 PC');
    final shown = await _show(list, self, Kind.pc);
    final answer = await AsNew(
      account: _account,
      device: other.device,
      identity: other.identity,
    ).scan(shown.next.code, _moment()).offer(shown.own, _moment());
    await _add(shown, self, answer.own, answer.proof);
    showing = await _show(list, self, Kind.phone);
    listedOffer = showing.own;
    return other;
  }

  /// Has [other] add the phone, which made its offer to this PC.
  Future<void> addBy(_Device other, Signed offer, SigningKey phone) async {
    final document =
        jsonDecode(utf8.decode(offer.document)) as Map<String, Object?>;
    final shown = await _show(list, other, Kind.phone);
    final answer = await AsNew(
      account: _account,
      device: Device.of(document['device']),
      identity: phone,
    ).scan(shown.next.code, _moment()).offer(shown.own, _moment());
    await _add(shown, other, answer.own, answer.proof);
  }
}

Moment _moment([Duration running = Duration.zero]) =>
    Moment(wall: _wall, running: running);

/// garam with one open approval, telling [pc] once both parts are in.
class _Garam {
  _Garam(this.pc);

  final _Pc pc;
  bool open = true;
  String account = _account;
  bool allows = true;

  /// Set, the addition is signed by another PC than the one that showed
  /// the code.
  Future<void> Function(Signed offer)? instead;

  /// The asks of where the list stands that get no answer.
  var drops = 0;

  /// The answers with [status] that the requests starting so get first.
  var fails = <String, int>{};
  int status = 503;

  /// What garam says the open approval is, and whether it has a list.
  late String approval = pc.showing.next.approvalId.text;
  Hash? listId;
  Hash? listHash;

  /// Run as it is asked where the list stands.
  void Function()? asking;
  bool noList = false;

  /// The first entry of the list the phone began, and what it replaced.
  Signed? begun;
  Object? replaced;

  /// How a new list is answered, and whether the answer is lost after
  /// garam took it.
  (int, String?) beginning = (201, null);
  bool lost = false;

  /// Set, the new list never arrives.
  bool unheard = false;

  /// Set, the new list is taken and answered with [beginning] all the
  /// same, as where the same entry came first.
  bool taken = false;

  /// Set, nothing is answered of where the list stands once one was sent.
  bool blind = false;
  var sent = false;

  /// Waited on before the entries are answered.
  Future<void>? gate;
  final parts = <String, Map<String, Object?>>{};
  final asked = <String>[];

  /// What a path is answered, and what was sent with it.
  final answers = <String, (int, Map<String, Object?>)>{};
  final bodies = <Object?>[];

  /// Has the PC add the phone by the parts it gave.
  Future<void> allowNow() => pc.allow(
    Signed.of(parts['new-offer']!['document']),
    Hash.read(parts['proof']!['value']),
  );

  Future<(int, Map<String, Object?>)> call(
    String method,
    String path, [
    Object? body,
  ]) async {
    asked.add('$method $path');
    final uri = Uri.parse(path);
    if (answers[uri.path] case final answer?) {
      bodies.add(body);
      return answer;
    }
    if (uri.path == '/v1/me/remote' && parts.length == 2 && drops > 0) {
      drops--;
      throw const SocketException('dropped');
    }
    for (final of in fails.keys) {
      if ('$method ${uri.path}'.startsWith(of) && fails[of]! > 0) {
        fails[of] = fails[of]! - 1;
        return (status, <String, Object?>{});
      }
    }
    switch ((method, uri.path)) {
      case ('GET', '/v1/me/remote'):
        asking?.call();
        if (blind && sent) throw const SocketException('dropped');
        final next = begun == null ? null : DeviceList.read(account, [begun!]);
        return (
          200,
          <String, Object?>{
            'account': account,
            'session': 'session-1',
            'list': noList
                ? null
                : {
                    'id': (listId ?? next?.id ?? pc.list.id).text,
                    'hash': (listHash ?? next?.newest ?? pc.list.newest).text,
                    'sequence': pc.list.sequence,
                  },
          },
        );
      case ('POST', '/v1/me/remote/lists'):
        final given = body! as Map<String, Object?>;
        sent = true;
        if (unheard) throw const SocketException('dropped');
        final (answer, reason) = beginning;
        if (answer == 201 || taken) {
          begun = Signed.of(given['entry']);
          replaced = given['replaces'];
        }
        if (answer != 201) return (answer, <String, Object?>{'reason': reason});
        if (lost) throw const SocketException('dropped');
        return (201, <String, Object?>{});
      case ('GET', '/v1/me/remote/approvals'):
        if (!open) return (404, <String, Object?>{});
        return (
          200,
          <String, Object?>{
            'approval': approval,
            'listedOffer': pc.listedOffer.json,
          },
        );
      case ('PUT', final part) when part.contains('/parts/'):
        parts[part.split('/').last] = body! as Map<String, Object?>;
        if (parts.length == 2 && instead != null) {
          await instead!(Signed.of(parts['new-offer']!['document']));
        } else if (allows && parts.length == 2) {
          await pc.allow(
            Signed.of(parts['new-offer']!['document']),
            Hash.read(parts['proof']!['value']),
          );
        }
        return (200, <String, Object?>{});
      case ('DELETE', _):
        open = false;
        return (204, <String, Object?>{});
      default:
        await gate;
        return (
          200,
          <String, Object?>{
            'entries': [for (final entry in pc.list.entries) entry.json],
          },
        );
    }
  }
}

class _Keys implements JoiningKeys {
  final made = <String>[];

  /// Set, the keys are not destroyed.
  bool stuck = false;

  /// Run as the keys are made.
  void Function()? making;
  SoftwareKey? identityKey;
  SoftwareKey get identityHeld => identityKey!;
  final destroyed = <String>[];

  @override
  Future<SigningKey> signer(String account, String reason) async {
    asked.add(reason);
    return signing!;
  }

  SoftwareKey? signing;
  final asked = <String>[];

  @override
  Future<NewKeys> make(String account) async {
    made.add(account);
    making?.call();
    signing = SoftwareKey();
    return (
      identity: identityKey = SoftwareKey(),
      approval: signing!.publicKey,
      receiving: newAgreementKey().publicKey,
    );
  }

  /// The reads of the identity key that a locked phone refuses first.
  var locked = 0;

  @override
  Future<Uint8List?> identity(String account) async {
    if (locked > 0) {
      locked--;
      throw const KeyRefused(KeyRefusal.locked);
    }
    return identityKey?.publicKey;
  }

  @override
  Future<void> destroy(String account) async {
    if (stuck) throw StateError('no keystore');
    destroyed.add(account);
    identityKey = null;
  }

  /// The keys made for a new list, beside those in use.
  SoftwareKey? nextIdentity, nextSigning;

  /// Set, the system's prompt is closed.
  KeyRefused? refused;

  @override
  Future<NewKeys> makeNext(String account) async {
    nextSigning = SoftwareKey();
    nextIdentity = SoftwareKey();
    return (
      identity: nextIdentity!,
      approval: nextSigning!.publicKey,
      receiving: newAgreementKey().publicKey,
    );
  }

  /// Run, and waited on, while the system asks for the person.
  void Function()? signing_;
  Future<void>? wait;

  @override
  Future<SigningKey> nextSigner(String account, String reason) async {
    asked.add(reason);
    signing_?.call();
    final signer = nextSigning!;
    await wait;
    if (refused case final why?) throw why;
    return signer;
  }

  @override
  Future<void> adoptNext(String account, Uint8List identity) async {
    if (stuckAdopt) throw StateError('no keystore');
    if (nextIdentity case final next?
        when listEquals(next.publicKey, identity)) {
      identityKey = next;
      signing = nextSigning;
      nextIdentity = nextSigning = null;
      return;
    }
    if (!listEquals(identityKey?.publicKey, identity)) {
      throw StateError('not the keys of this list');
    }
  }

  /// Set, the keys of a new list do not take the place of the old.
  bool stuckAdopt = false;

  /// Set, the keys made for a new list are not destroyed.
  bool stuckNext = false;

  @override
  Future<void> discardNext() async {
    if (stuckNext) throw StateError('no keystore');
    nextIdentity = nextSigning = null;
  }

  /// Set, the system gave up the approval key in use.
  var unapproved = false;

  @override
  Future<bool> holds(String account, Uint8List identity) async =>
      listEquals(nextIdentity?.publicKey, identity) ||
      listEquals(identityKey?.publicKey, identity);

  @override
  Future<bool> approves(String account) async => !unapproved;
}

class _Store implements ListStore {
  KeptList? kept;

  @override
  Future<KeptList?> read() async => kept;

  /// Set, the next list is not written.
  bool failing = false;

  @override
  Future<void> write(KeptList list) async {
    if (failing) {
      failing = false;
      throw StateError('no storage');
    }
    kept = list;
  }

  Pending? beginning;
  @override
  Future<Pending?> pending() async => beginning;
  @override
  Future<void> keepPending(Pending? pending) async => beginning = pending;

  @override
  Future<void> clear() async {
    beginning = null;
    kept = named = null;
  }

  String? named;
  @override
  Future<String?> confirmed() async => named;
  @override
  Future<void> confirm(String account) async => named = account;
  @override
  Future<void> unconfirm() async => named = null;
}

KeptList _keptOf(_Pc pc) => (
  account: _account,
  own: Hash.random(),
  entries: pc.list.entries,
  forked: false,
);

void main() {
  late _Pc pc;
  late _Garam garam;
  late _Keys keys;
  late _Store store;
  late Duration running;
  // How many keys had been made each time what was kept of the PCs was
  // deleted.
  final forgotten = <int>[];

  Joining joining() => Joining(
    relay: Relay(garam.call),
    store: store,
    keys: keys,
    forgetPeers: () async => forgotten.add(keys.made.length),
    name: '휴대폰',
    now: () async => _moment(running),
    pause: Duration.zero,
  );

  Future<void> given() async {
    while (garam.parts.length < 2) {
      await pumpEventQueue();
    }
  }

  Future<void> taking() async {
    while (!garam.asked.any((one) => one.contains('/entries'))) {
      await pumpEventQueue();
    }
  }

  /// A new approval of a new list.
  Future<void> next() async {
    pc = await _Pc.start();
    garam = _Garam(pc);
    store.kept = null;
  }

  setUp(() async {
    pc = await _Pc.start();
    garam = _Garam(pc);
    keys = _Keys();
    store = _Store();
    running = Duration.zero;
  });

  test('a scanned code names the PC and gives garam nothing yet', () async {
    final ask = await joining().read(pc.showing.next.code);

    expect(ask.name, '작업실 노트북');
    expect(garam.parts, isEmpty);
    expect(store.kept, isNull);
  });

  test(
    'a phone that shows the code is named as one and adds this one',
    () async {
      pc = await _Pc.start(Kind.phone);
      garam = _Garam(pc);
      final ask = await joining().read(pc.showing.next.code);
      expect(ask.onPhone, isTrue);

      await ask.connect();

      expect(store.kept!.entries, hasLength(2));
    },
  );

  test('a PC that shows the code is not taken for a phone', () async {
    final ask = await joining().read(pc.showing.next.code);
    expect(ask.onPhone, isFalse);
  });

  test('new keys are made only once the old PCs are forgotten', () async {
    forgotten.clear();
    final ask = await joining().read(pc.showing.next.code);
    expect(forgotten, isEmpty);

    await ask.connect();

    expect(forgotten, [0]);
    expect(keys.made, hasLength(1));
  });

  test('connecting joins the list and keeps it', () async {
    final ask = await joining().read(pc.showing.next.code);

    await ask.connect();

    expect(store.kept!.account, _account);
    expect(store.kept!.entries, hasLength(2));
    expect(pc.list.device(store.kept!.own)!.name, '휴대폰');
    expect(keys.destroyed, [_account]);
  });

  MyPc chosenAs(Device device) =>
      MyPc(name: device.name, on: true, device: device.id.text, listed: device);

  test('the code of the chosen PC is read as chosen', () async {
    final ask = await joining().read(
      pc.showing.next.code,
      chosen: chosenAs(pc.self.device),
    );

    expect(ask.chosen, isTrue);
  });

  test('a code of another PC than the chosen one ends the approval', () async {
    final other = await _Device.pc('거실 PC');

    await expectLater(
      joining().read(pc.showing.next.code, chosen: chosenAs(other.device)),
      throwsA(isA<NotTheChosenPc>()),
    );

    expect(garam.open, isFalse);
    expect(garam.parts, isEmpty);
  });

  test('a PC chosen outside any list is asked about again', () async {
    final ask = await joining().read(
      pc.showing.next.code,
      chosen: const MyPc(name: '새 PC', on: true, session: 's'),
    );

    expect(ask.chosen, isFalse);
  });

  test('the PCs of the list and those waiting outside it are named', () async {
    garam.answers['/v1/me/remote/requests/pcs'] = (
      200,
      {
        'pcs': [
          {'session': 's', 'name': '새 PC'},
        ],
      },
    );
    garam.answers['/v1/me/remote/devices'] = (
      200,
      {
        'devices': [
          {'device': pc.self.device.id.text, 'connected': true},
        ],
        'nextPageToken': '',
      },
    );

    final pcs = await joining().pcs();

    expect([for (final one in pcs!) one.outside], [false, true]);
    expect(
      [for (final one in pcs) (one.name, one.on, one.device, one.session)],
      [
        ('작업실 노트북', true, pc.self.device.id.text, null),
        ('새 PC', true, null, 's'),
      ],
    );
  });

  test('a garam that takes no requests names none', () async {
    garam.answers['/v1/me/remote/requests/pcs'] = (404, {});

    expect(await joining().pcs(), isNull);
  });

  for (final (status, reason, says) in [
    (200, null, AskAnswer.refused),
    (409, 'remote.pc_off', AskAnswer.off),
    (429, 'remote.ask_limit', AskAnswer.limit),
  ]) {
    test('asking a PC comes to ${says.name}', () async {
      garam.answers['/v1/me/remote/asks'] = (
        status,
        {'reason': ?reason, if (reason == null) 'answer': says.name},
      );

      expect(
        await joining().ask(const MyPc(name: 'p', on: true, device: 'd')),
        says,
      );
      expect(garam.bodies.last, containsPair('device', 'd'));
      expect(garam.bodies.last, isNot(contains('session')));
    });
  }

  test('a PC that never allows it ends the approval and the keys', () async {
    garam.allows = false;
    final ask = await joining().read(pc.showing.next.code);
    final refused = expectLater(ask.connect(), throwsA(isA<JoinRefused>()));
    while (garam.parts.length < 2) {
      await pumpEventQueue();
    }
    running = approvalLasts + joinGrace;
    await refused;

    expect(store.kept, isNull);
    expect(keys.destroyed, [_account, _account]);
    expect(garam.open, isFalse);
  });

  test('a confirm that comes too late deletes and makes nothing', () async {
    store.kept = _keptOf(pc);
    final ask = await joining().read(pc.showing.next.code);
    running = approvalLasts;

    await expectLater(ask.connect(), throwsA(isA<JoinRefused>()));

    expect(keys.destroyed, isEmpty);
    expect(keys.made, isEmpty);
    expect(store.kept, isNotNull);
    expect(garam.parts, isEmpty);
    expect(garam.open, isFalse);
  });

  test('a time that ends as the account is asked deletes nothing', () async {
    store.kept = _keptOf(pc);
    final ask = await joining().read(pc.showing.next.code);
    garam.asking = () => running = approvalLasts;

    await expectLater(ask.connect(), throwsA(isA<JoinRefused>()));

    expect(keys.destroyed, isEmpty);
    expect(store.kept, isNotNull);
  });

  test('a code of another approval is refused', () async {
    final other = await _Pc.start();

    await expectLater(
      joining().read(other.showing.next.code),
      throwsA(isA<Refusal>()),
    );

    expect(keys.destroyed, isEmpty);
    expect(garam.parts, isEmpty);
  });

  test('reading a code deletes and makes nothing', () async {
    store.kept = _keptOf(pc);

    final ask = await joining().read(pc.showing.next.code);

    expect(ask.erasesOther, isFalse);
    expect(keys.made, isEmpty);
    expect(keys.destroyed, isEmpty);
    expect(store.kept, isNotNull);
  });

  test('another account is told of, and its keys go first', () async {
    final old = _keptOf(pc);
    store.kept = (
      account: 'grn:example/iam/user/1',
      own: old.own,
      entries: old.entries,
      forked: false,
    );
    final ask = await joining().read(pc.showing.next.code);
    expect(ask.erasesOther, isTrue);

    await ask.connect();

    expect(keys.destroyed, [_account]);
    expect(store.kept!.account, _account);
  });

  test('keys that cannot be destroyed make no approval', () async {
    store.kept = _keptOf(pc);
    final ask = await joining().read(pc.showing.next.code);
    keys.stuck = true;

    await expectLater(ask.connect(), throwsStateError);

    expect(keys.made, isEmpty);
    expect(garam.parts, isEmpty);
  });

  test('a list begun anew is joined in the old one\'s place', () async {
    store.kept = _keptOf(await _Pc.start());

    await (await joining().read(pc.showing.next.code)).connect();

    expect(store.kept!.entries.first.document, pc.list.entries.first.document);
  });

  test('an addition by another PC than the scanned one is refused', () async {
    final other = await pc.withAnother();
    garam.instead = (offer) => pc.addBy(other, offer, keys.identityHeld);
    final ask = await joining().read(pc.showing.next.code);

    await expectLater(ask.connect(), throwsA(Refusal.approvalList));

    expect(store.kept, isNull);
    expect(keys.destroyed, [_account, _account]);
  });

  test('a connection that drops while waiting ends nothing', () async {
    garam.drops = 2;
    final ask = await joining().read(pc.showing.next.code);

    await ask.connect();

    expect(store.kept, isNotNull);
  });

  test('an earlier join that fails leaves the later one\'s keys', () async {
    garam.allows = false;
    final one = joining();
    final first = await one.read(pc.showing.next.code);
    final second = await one.read(pc.showing.next.code);
    final firstFails = expectLater(first.connect(), throwsA(anything));
    while (garam.parts.length < 2) {
      await pumpEventQueue();
    }
    final secondFails = expectLater(second.connect(), throwsA(anything));
    while (keys.made.length < 2) {
      await pumpEventQueue();
    }
    running = approvalLasts + joinGrace;
    await Future.wait([firstFails, secondFails]);

    // Before each was made, and once for the later one that failed.
    expect(keys.destroyed, hasLength(3));
  });

  for (final (name, say) in <(String, void Function(_Garam))>[
    ('another list', (garam) => garam.listId = Hash.random()),
    ('no list', (garam) => garam.noList = true),
  ]) {
    test(
      'a phone in the list keeps its keys though garam says $name',
      () async {
        await (await joining().read(pc.showing.next.code)).connect();
        final kept = store.kept;
        await pc.showAgain();
        garam
          ..approval = pc.showing.next.approvalId.text
          ..open = true;
        say(garam);
        keys.destroyed.clear();

        await expectLater(
          joining().read(pc.showing.next.code),
          throwsA(isA<JoinRefused>()),
        );

        expect(keys.destroyed, isEmpty);
        expect(keys.identityKey, isNotNull);
        expect(store.kept, kept);
      },
    );
  }

  test('a list joined after the code was read keeps its keys', () async {
    final one = joining();
    final first = await one.read(pc.showing.next.code);
    final second = await one.read(pc.showing.next.code);
    await first.connect();
    keys.destroyed.clear();

    await expectLater(second.connect(), throwsA(isA<JoinRefused>()));

    expect(keys.destroyed, isEmpty);
    expect(store.kept, isNotNull);
  });

  test('a phone that was taken off its list joins it again', () async {
    store.kept = _keptOf(pc);

    await (await joining().read(pc.showing.next.code)).connect();

    expect(pc.list.device(store.kept!.own), isNotNull);
  });

  test('another approval than the code names is over', () async {
    garam.approval = RandomId.random().text;

    await expectLater(
      joining().read(pc.showing.next.code),
      throwsA(isA<JoinRefused>()),
    );
  });

  test('an approval that changes while waited for is over', () async {
    garam.allows = false;
    final ask = await joining().read(pc.showing.next.code);
    final refused = expectLater(ask.connect(), throwsA(isA<JoinRefused>()));
    await given();
    garam.approval = RandomId.random().text;

    await refused;

    expect(keys.identityKey, isNull);
  });

  test('an approval that allows at the last is waited for', () async {
    garam.allows = false;
    final ask = await joining().read(pc.showing.next.code);
    final connecting = ask.connect();
    await given();
    running = approvalLasts + joinGrace - const Duration(seconds: 1);
    await pumpEventQueue();
    await garam.allowNow();

    await connecting;

    expect(store.kept, isNotNull);
  });

  test('a phone that slept gives up only after an answer', () async {
    garam.allows = false;
    final ask = await joining().read(pc.showing.next.code);
    final connecting = ask.connect();
    await given();
    garam.drops = 3;
    await garam.allowNow();
    running = const Duration(hours: 1);

    await connecting;

    expect(garam.drops, 0);
    expect(store.kept, isNotNull);
    expect(keys.identityKey, isNotNull);
  });

  test('server errors that pass are asked again', () async {
    for (final status in [503, 429]) {
      final ask = await joining().read(pc.showing.next.code);
      garam
        ..status = status
        ..fails = {
          'GET /v1/me/remote': 1,
          'PUT /v1/me/remote/approvals': 2,
          'GET /v1/me/remote/lists': 2,
        };

      await ask.connect();

      expect(garam.fails.values, everyElement(0));
      expect(store.kept, isNotNull);
      await next();
    }
  });

  test('a server error that stays ends at the time of the approval', () async {
    final ask = await joining().read(pc.showing.next.code);
    garam.fails = {'PUT /v1/me/remote/approvals': 1000000};
    final refused = expectLater(ask.connect(), throwsA(isA<JoinRefused>()));
    await pumpEventQueue();
    running = approvalLasts;

    await refused;

    expect(keys.identityKey, isNull);
    expect(garam.open, isFalse);
  });

  test('a part garam refuses is not given again', () async {
    final ask = await joining().read(pc.showing.next.code);
    garam
      ..status = 409
      ..fails = {'PUT /v1/me/remote/approvals': 2};

    await expectLater(ask.connect(), throwsA(isA<RelayRefused>()));

    expect(garam.fails.values, [1]);
  });

  test('an offer is not given once the time is over', () async {
    final ask = await joining().read(pc.showing.next.code);
    keys.making = () => running = approvalLasts;

    await expectLater(ask.connect(), throwsA(isA<JoinRefused>()));

    expect(garam.parts, isEmpty);
  });

  test('a phone that locks while waiting joins once unlocked', () async {
    final ask = await joining().read(pc.showing.next.code);
    keys.locked = 2;

    await ask.connect();

    expect(keys.locked, 0);
    expect(store.kept, isNotNull);
  });

  test('with no answer it asks less and less often', () async {
    final waits = <Duration>[];
    final ask = await Joining(
      relay: Relay(garam.call),
      store: store,
      keys: keys,
      forgetPeers: () async {},
      name: '휴대폰',
      now: () async => _moment(running),
      timer: (length, over) {
        waits.add(length);
        return Timer(Duration.zero, over);
      },
    ).read(pc.showing.next.code);
    garam.drops = 7;

    await ask.connect();

    expect(waits.map((wait) => wait.inSeconds), [1, 2, 4, 8, 16, 30, 30]);
  });

  test('turning back does not wait for the pause to end', () async {
    garam.allows = false;
    final ask = await Joining(
      relay: Relay(garam.call),
      store: store,
      keys: keys,
      forgetPeers: () async {},
      name: '휴대폰',
      now: () async => _moment(running),
      pause: const Duration(hours: 1),
    ).read(pc.showing.next.code);
    final refused = expectLater(ask.connect(), throwsA(isA<JoinRefused>()));
    await given();
    await pumpEventQueue();

    await ask.cancel();
    await refused;

    expect(keys.identityKey, isNull);
  });

  test('no list is kept once its keys are gone', () async {
    final open = Completer<void>();
    garam.gate = open.future;
    final ask = await joining().read(pc.showing.next.code);
    final refused = expectLater(ask.connect(), throwsA(isA<JoinRefused>()));
    await taking();
    keys.identityKey = null;
    open.complete();

    await refused;

    expect(store.kept, isNull);
  });

  test('keys that stay after a failure still end the approval', () async {
    garam.allows = false;
    final ask = await joining().read(pc.showing.next.code);
    final refused = expectLater(ask.connect(), throwsA(anything));
    await given();
    keys.stuck = true;
    running = approvalLasts + joinGrace;

    await refused;

    expect(garam.open, isFalse);
  });

  test('turning back ends the approval and the keys', () async {
    garam.allows = false;
    final ask = await joining().read(pc.showing.next.code);
    final refused = expectLater(ask.connect(), throwsA(isA<JoinRefused>()));
    await given();

    await ask.cancel();
    await refused;

    expect(keys.identityKey, isNull);
    expect(garam.open, isFalse);
    expect(store.kept, isNull);
  });

  test('turning back while the list is taken keeps none of it', () async {
    final open = Completer<void>();
    garam.gate = open.future;
    final ask = await joining().read(pc.showing.next.code);
    final refused = expectLater(ask.connect(), throwsA(isA<JoinRefused>()));
    await taking();
    await ask.cancel();
    open.complete();

    await refused;

    expect(store.kept, isNull);
  });

  test('turning back before connecting ends the approval alone', () async {
    store.kept = _keptOf(pc);
    final ask = await joining().read(pc.showing.next.code);

    await ask.cancel();

    expect(garam.open, isFalse);
    expect(keys.made, isEmpty);
    expect(store.kept, isNotNull);
  });

  test('turning back once connected changes nothing', () async {
    final ask = await joining().read(pc.showing.next.code);
    await ask.connect();
    garam.open = true;

    await ask.cancel();

    expect(garam.open, isTrue);
    expect(keys.identityKey, isNotNull);
  });

  test('connecting twice runs once', () async {
    final ask = await joining().read(pc.showing.next.code);

    await Future.wait([ask.connect(), ask.connect()]);

    expect(keys.made, hasLength(1));
  });

  test('a sign-out while the list is taken leaves nothing', () async {
    final open = Completer<void>();
    garam.gate = open.future;
    final ask = await joining().read(pc.showing.next.code);

    final connecting = ask.connect();
    while (!garam.asked.any((one) => one.contains('/entries'))) {
      await pumpEventQueue();
    }
    final forgetting = forgetList(store, () async {});
    await pumpEventQueue();
    open.complete();
    await Future.wait([connecting, forgetting]);

    expect(store.kept, isNull);
  });

  test('a code read before another signed in is not connected', () async {
    final ask = await joining().read(pc.showing.next.code);
    garam.account = 'grn:example/iam/user/1';

    await expectLater(ask.connect(), throwsA(isA<JoinRefused>()));

    expect(keys.made, isEmpty);
    expect(keys.destroyed, isEmpty);
  });

  group('a new list', () {
    /// The list the person is asked about.
    String? seen() => garam.noList ? null : pc.list.newest.text;
    Future<void> anew() => joining().startAnew('why', seen());
    Future<void> check() => joining().checkAnew(seen());
    test('takes the place of the old one with this phone alone', () async {
      forgotten.clear();
      store.kept = _keptOf(pc);

      await anew();

      expect(garam.replaced, pc.list.newest.text);
      final list = DeviceList.read(_account, [garam.begun!]);
      expect(list.devices.single.id, store.kept!.own);
      expect(list.devices.single.kind, Kind.phone);
      expect(store.kept!.entries.single.document, garam.begun!.document);
      expect(keys.asked, ['why']);
      expect(forgotten, [0]);
    });

    test('where the account has none replaces nothing', () async {
      garam.noList = true;

      await anew();

      expect(garam.replaced, isNull);
      expect(store.kept, isNotNull);
    });

    /// A phone in the account's list, with its keys.
    SoftwareKey listed() {
      store.kept = _keptOf(pc);
      return keys.identityKey = SoftwareKey();
    }

    void untouched(KeptList kept, SoftwareKey identity) {
      expect(store.kept, same(kept));
      expect(keys.identityKey, same(identity));
      expect(keys.destroyed, isEmpty);
      expect(forgotten, isEmpty);
    }

    Future<void> nothingBegun() async {
      expect(await store.pending(), isNull);
      expect(keys.nextIdentity, isNull);
    }

    for (final (answer, reason, thrown) in [
      (403, 'sign_in_again', isA<SignInTooOld>()),
      (400, 'remote.entry_refused', isA<RelayRefused>()),
    ]) {
      test('refused with $reason leaves what was there', () async {
        forgotten.clear();
        final identity = listed();
        final kept = store.kept!;
        garam.beginning = (answer, reason);

        await expectLater(anew(), throwsA(thrown));

        untouched(kept, identity);
        await nothingBegun();
      });
    }

    test('turned back from leaves what was there', () async {
      forgotten.clear();
      final identity = listed();
      final kept = store.kept!;
      keys.refused = const KeyRefused(KeyRefusal.cancelled);

      await expectLater(anew(), throwsA(isA<KeyRefused>()));

      untouched(kept, identity);
      await nothingBegun();
    });

    test('that another device came before says so', () async {
      forgotten.clear();
      final identity = listed();
      final kept = store.kept!;
      garam.beginning = (409, 'remote.list_moved');
      garam.asking = () {
        if (!garam.sent) return;
        garam
          ..listId = Hash.random()
          ..listHash = Hash.random();
      };

      await expectLater(anew(), throwsA(isA<ListMoved>()));

      untouched(kept, identity);
      await nothingBegun();
    });

    test('refused as moved by its own earlier try is taken', () async {
      listed();
      garam
        ..beginning = (409, 'remote.list_moved')
        ..taken = true;

      await anew();

      expect(store.kept!.entries.single.document, garam.begun!.document);
      await nothingBegun();
    });

    test('whose answer is lost is kept where garam took it', () async {
      garam.lost = true;

      await anew();

      expect(store.kept!.entries.single.document, garam.begun!.document);
    });

    test('not heard of is kept beside what was there', () async {
      forgotten.clear();
      final identity = listed();
      final kept = store.kept!;
      garam
        ..lost = true
        ..blind = true;

      await expectLater(anew(), throwsA(isA<ListUnknown>()));

      untouched(kept, identity);
      expect(await store.pending(), isNotNull);
      final next = keys.nextIdentity!;

      garam.blind = false;
      await check();

      expect(keys.identityKey, same(next));
      expect(store.kept!.entries.single.document, garam.begun!.document);
      expect(keys.asked, ['why']);
      await nothingBegun();
    });

    test('that never arrived is sent again when asked', () async {
      listed();
      garam.unheard = true;
      await expectLater(anew(), throwsA(isA<ListUnknown>()));
      final entry = (await store.pending())!.entry;

      garam.unheard = false;
      await check();

      expect(garam.begun!.document, entry.document);
      expect(keys.asked, ['why']);
      await nothingBegun();
    });

    test('is sent again only where the person asks', () async {
      listed();
      garam.unheard = true;
      await expectLater(anew(), throwsA(isA<ListUnknown>()));
      garam.sent = false;

      final came = await NewList(
        relay: Relay(garam.call),
        store: store,
        holdsKeys: keys.holds,
        adoptKeys: keys.adoptNext,
        discardKeys: keys.discardNext,
        forgetPeers: () async {},
      ).settle();

      expect(came, Begun.unknown);
      expect(garam.sent, isFalse);
    });

    test('is kept where sending it again takes a newer sign-in', () async {
      listed();
      garam.unheard = true;
      await expectLater(anew(), throwsA(isA<ListUnknown>()));
      final next = keys.nextIdentity;

      garam
        ..unheard = false
        ..beginning = (403, 'sign_in_again');
      await expectLater(check(), throwsA(isA<SignInTooOld>()));

      expect(await store.pending(), isNotNull);
      expect(keys.nextIdentity, same(next));
    });

    test(
      'that garam holds and this phone did not write is taken later',
      () async {
        listed();
        store.failing = true;

        await expectLater(anew(), throwsStateError);
        expect(await store.pending(), isNotNull);
        await check();

        expect(store.kept!.entries.single.document, garam.begun!.document);
        expect(keys.identityKey!.publicKey, isNotNull);
        await nothingBegun();
      },
    );

    test('is not begun by a phone already in the list', () async {
      store.kept = (
        account: _account,
        own: DeviceList.read(_account, pc.list.entries).devices.first.id,
        entries: pc.list.entries,
        forked: false,
      );

      expect((await joining().startAsk()).listed, isTrue);
      await expectLater(anew(), throwsA(isA<JoinRefused>()));

      expect(garam.begun, isNull);
    });

    test('says what it takes before it is asked for', () async {
      store.kept = (
        account: 'grn:example/iam/user/1',
        own: Hash.random(),
        entries: pc.list.entries,
        forked: false,
      );

      final ask = await joining().startAsk();

      expect((ask.hasList, ask.erasesOther, ask.unknown), (true, true, false));
    });

    const other = 'grn:example/iam/user/1';

    /// A new list that was sent and not heard of.
    Future<Pending> unheard() async {
      listed();
      garam.unheard = true;
      await expectLater(anew(), throwsA(isA<ListUnknown>()));
      garam.unheard = false;
      return (await store.pending())!;
    }

    test("says another account's unfinished one goes", () async {
      final entry = (await unheard()).entry;
      store.kept = null;
      garam.account = other;

      expect((await joining().startAsk()).erasesOther, isTrue);
      expect((await store.pending())!.entry.document, entry.document);
    });

    test("drops another account's record before its keys go", () async {
      await unheard();
      store.kept = null;
      garam.account = other;
      keys.refused = const KeyRefused(KeyRefusal.cancelled);

      await expectLater(anew(), throwsA(isA<KeyRefused>()));

      await nothingBegun();
    });

    test('a record without its keys is dropped and not sent', () async {
      await unheard();
      keys.nextIdentity = null;
      garam.sent = false;

      await expectLater(check(), throwsA(isA<ListNotMade>()));

      expect(garam.sent, isFalse);
      expect(await store.pending(), isNull);
    });

    test('dropping forgets the record before the keys', () async {
      listed();
      garam.beginning = (400, 'remote.entry_refused');
      keys.stuckNext = true;

      await expectLater(anew(), throwsStateError);

      expect(await store.pending(), isNull);
    });

    test('refused as moved and then not heard of keeps its keys', () async {
      listed();
      garam
        ..beginning = (409, 'remote.list_moved')
        ..taken = true
        ..blind = true;

      await expectLater(anew(), throwsA(isA<ListUnknown>()));

      expect(await store.pending(), isNotNull);
      expect(keys.nextIdentity, isNotNull);
    });

    test('sent again keeps its keys on a refusal about nothing', () async {
      await unheard();
      garam.beginning = (404, 'remote.off');

      await expectLater(check(), throwsA(isA<ListUnknown>()));

      expect(await store.pending(), isNotNull);
      expect(keys.nextIdentity, isNotNull);
    });

    test('taken behind the screen is found made when looked at', () async {
      garam.lost = true;
      garam.blind = true;
      await expectLater(anew(), throwsA(isA<ListUnknown>()));
      garam.blind = false;
      await NewList(
        relay: Relay(garam.call),
        store: store,
        holdsKeys: keys.holds,
        adoptKeys: keys.adoptNext,
        discardKeys: keys.discardNext,
        forgetPeers: () async {},
      ).settle();
      expect(await store.pending(), isNull);
      garam.sent = false;

      await check();

      expect(garam.sent, isFalse);
    });

    test('looked at once another device moved on begins none', () async {
      await unheard();
      store.beginning = null;
      keys.nextIdentity = null;
      garam
        ..sent = false
        ..listId = Hash.random()
        ..listHash = Hash.random();

      await expectLater(check(), throwsA(isA<ListMoved>()));

      expect(garam.sent, isFalse);
    });

    test('is not begun over a list that changed since asked', () async {
      final before = seen();
      garam.listHash = Hash.random();

      await expectLater(
        joining().startAnew('why', before),
        throwsA(isA<ListMoved>()),
      );

      expect(garam.sent, isFalse);
      expect(keys.nextIdentity, isNull);
      // Nobody is asked for before it is known to be the list seen.
      expect(keys.asked, isEmpty);
    });

    test('keeps what was of the PCs until the keys have changed', () async {
      listed();
      forgotten.clear();
      keys.stuckAdopt = true;

      await expectLater(anew(), throwsStateError);

      expect(forgotten, isEmpty);
      expect(await store.pending(), isNotNull);
    });

    test('is not sent once the list changed while signing', () async {
      listed();
      keys.signing_ = () => garam.listHash = Hash.random();

      await expectLater(anew(), throwsA(isA<ListMoved>()));

      expect(garam.sent, isFalse);
      await nothingBegun();
    });

    test('a sign-out while signing sends and keeps nothing', () async {
      listed();
      final open = Completer<void>();
      keys.wait = open.future;
      final refused = expectLater(anew(), throwsA(isA<JoinRefused>()));
      while (keys.asked.isEmpty) {
        await pumpEventQueue();
      }

      // The list's turn is free while the system waits for the person.
      await forgetList(store, () async {
        await keys.destroy(_account);
        await keys.discardNext();
      });
      open.complete();
      await refused;

      expect(garam.sent, isFalse);
      expect(store.kept, isNull);
      await nothingBegun();
    });

    test('that stopped after the keys changed is taken later', () async {
      listed();
      var fails = true;
      Joining stopping() => Joining(
        relay: Relay(garam.call),
        store: store,
        keys: keys,
        forgetPeers: () async {
          if (fails) throw StateError('stopped');
        },
        name: '휴대폰',
        now: () async => _moment(running),
      );
      await expectLater(stopping().startAnew('why', seen()), throwsStateError);
      expect(await store.pending(), isNotNull);

      fails = false;
      await stopping().checkAnew(seen());

      expect(store.kept!.entries.single.document, garam.begun!.document);
      await nothingBegun();
    });

    test('by a listed phone without its approval key is begun', () async {
      store.kept = (
        account: _account,
        own: DeviceList.read(_account, pc.list.entries).devices.first.id,
        entries: pc.list.entries,
        forked: false,
      );
      keys.unapproved = true;

      final ask = await joining().startAsk();
      expect((ask.listed, ask.lostApproval), (true, true));
      await anew();

      expect(garam.begun, isNotNull);
    });

    test('may be given up only while the old list stands', () async {
      await unheard();
      expect((await joining().startAsk()).mayGiveUp, isTrue);

      garam.listHash = Hash.random();
      expect((await joining().startAsk()).mayGiveUp, isFalse);
      await joining().giveUp();
      expect(await store.pending(), isNotNull);

      garam.listHash = null;
      await joining().giveUp();
      await nothingBegun();
    });
  });
}
