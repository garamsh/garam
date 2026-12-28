import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/devices/adding.dart';
import 'package:garam_mobile/devices/devices_port.dart'
    show
        AddAsk,
        AddEnded,
        AddNumbers,
        AddShow,
        AddTimedOut,
        DeviceKind,
        NumbersBlocked,
        ResultUnknown,
        WrongNumber;
import 'package:garam_mobile/devices/kept_list.dart';
import 'package:garam_mobile/devices/relay.dart';
import 'package:garam_remote/garam_remote.dart';

import 'device_world.dart';

void main() {
  late World world;
  setUp(() async => await (world = World()).start());

  test('the new PC that scanned is added by an entry it takes', () async {
    world.late = 2;
    final scan = await world.begin();
    final ask = await scan.read(await world.show());

    expect(ask.name, '새 PC');
    expect(world.appended, isNull);
    // What the phone gave is what the new PC takes.
    final sponsor = world.showing!.offer(
      Signed.of((world.parts['listed-offer']! as Map)['document']),
      Hash.read((world.parts['proof']! as Map)['value']),
      world.moment(),
    );
    expect(sponsor.device.id, world.self.id);

    expect(await ask.allow(), isTrue);
    // The system's prompt says which device is added.
    expect(world.keys.reason, '새 PC 허용합니다');
    expect(world.list.devices.map((one) => one.name), contains('새 PC'));
  });

  for (final (kind, made) in [
    (DeviceKind.computer, Kind.pc),
    (DeviceKind.browser, Kind.browser),
  ]) {
    test('a new ${kind.name} is added as what was chosen', () async {
      final scan = await world.begin(kind);
      final ask = await scan.read(await world.show('새 기기', null, made));

      expect(world.openAdds, made.name);
      expect(ask.kind, kind);
      expect(await ask.allow(), isTrue);
      expect(world.list.devices.last.kind, made);
    });

    for (final other in [Kind.pc, Kind.phone, Kind.browser]) {
      if (other == made) continue;
      test(
        'a ${other.name} is refused where a ${kind.name} was chosen',
        () async {
          final scan = await world.begin(kind);

          await expectLater(
            scan.read(await world.show('새 기기', null, other)),
            throwsA(Refusal.kind),
          );
          expect(world.appended, isNull);
        },
      );
    }
  }

  test('a new phone that scanned this one\'s code is added', () async {
    final show = await world.shows();
    expect(world.openAdds, Kind.phone.name);
    // What garam has when the new phone reads it.
    expect(world.parts, contains('listed-offer'));
    expect(await show.left(), approvalLasts);

    await world.scan(show.code);
    final ask = await show.scanned();

    expect(ask.kind, DeviceKind.phone);
    expect(ask.name, '새 휴대폰');
    expect(ask.seesChats, isTrue);
    expect(world.appended, isNull);
    expect(await ask.allow(), isTrue);
    expect(world.list.devices.last.kind, Kind.phone);
  });

  test('a shown code is not followed by a proof alone', () async {
    final show = await world.shows();
    await world.scan(show.code);
    world.scannedProof = null;

    final scanned = show.scanned();
    var answered = false;
    unawaited(scanned.then((_) => answered = true, onError: (_) => true));
    await Future<void>.delayed(const Duration(milliseconds: 20));
    expect(answered, isFalse);
    await show.cancel();
    await expectLater(scanned, throwsA(isA<AddRefused>()));
  });

  test('a proof that is not of the shown code is refused', () async {
    final show = await world.shows();
    await world.scan(show.code);
    final proof = world.scannedProof!;
    world.scannedProof =
        (proof.startsWith('A') ? 'B' : 'A') + proof.substring(1);

    await expectLater(show.scanned(), throwsA(Refusal.proof));
    expect(world.appended, isNull);
  });

  test('a shown code is over after two minutes', () async {
    final show = await world.shows();
    await world.scan(show.code);
    world.running += approvalLasts + const Duration(seconds: 1);

    expect(await show.left(), Duration.zero);
    await expectLater(show.scanned(), throwsA(isA<AddTimedOut>()));
  });

  test('a phone that was not allowed in time is not added', () async {
    final show = await world.shows();
    await world.scan(show.code);
    final ask = await show.scanned();
    world.running += approvalLasts;

    await expectLater(ask.allow(), throwsA(isA<AddTimedOut>()));
    expect(world.appended, isNull);
  });

  test('an offer garam does not take ends the approval', () async {
    world.refusesParts = true;

    await expectLater(world.shows(), throwsA(isA<RelayRefused>()));
    expect(world.open, isNull);
  });

  test('a list that is not garam\'s latest shows no code', () async {
    world.standing = Standing.forked;

    await expectLater(world.shows(), throwsA(isA<AddRefused>()));
    expect(world.open, isNull);
  });

  test('a list that is not garam\'s latest begins no approval', () async {
    world.standing = Standing.forked;

    await expectLater(world.begin(), throwsA(isA<AddRefused>()));
    expect(world.open, isNull);
  });

  test('a list that parted since adds nothing', () async {
    final scan = await world.begin();
    final ask = await scan.read(await world.show());
    world.standing = Standing.behind;

    await expectLater(ask.allow(), throwsA(isA<AddRefused>()));
    expect(world.appended, isNull);
  });

  test('turning back from the phone\'s check gives garam no entry', () async {
    final scan = await world.begin();
    final ask = await scan.read(await world.show());
    world.keys.held.refuses = true;

    expect(await ask.allow(), isFalse);
    expect(world.appended, isNull);

    world.keys.held.refuses = false;
    expect(await ask.allow(), isTrue);
  });

  for (final (name, spend) in <(String, void Function(World))>[
    ('before the person says yes', (world) => world.running = approvalLasts),
    (
      'while the prompt is up',
      (world) => world.keys.held.asking = () => world.running = approvalLasts,
    ),
  ]) {
    test('a time that ends $name gives garam no entry', () async {
      final scan = await world.begin();
      final ask = await scan.read(await world.show());
      spend(world);

      await expectLater(ask.allow(), throwsA(anything));
      expect(world.appended, isNull);
    });
  }

  test('an approval that was ended takes no offer', () async {
    final scan = await world.begin();
    final code = await world.show();
    world.open = 'another';

    await expectLater(scan.read(code), throwsA(isA<AddEnded>()));
    expect(world.parts, isEmpty);
  });

  for (final (name, end) in <(String, void Function(World))>[
    ('the new device ends it', (world) => world.open = null),
    ('another is begun', (world) => world.open = 'another'),
  ]) {
    test('where $name after its offer, nobody is asked for', () async {
      final ask = await (await world.shows()).scannedBy(world);
      await ask.check();
      var prompts = 0;
      world.keys.held.asking = () => prompts++;
      end(world);

      await expectLater(ask.check(), throwsA(isA<AddEnded>()));
      await expectLater(ask.allow(), throwsA(isA<AddEnded>()));
      expect(prompts, 0);
      expect(world.appended, isNull);
    });

    test('where $name while the prompt is up, nothing is given', () async {
      final ask = await (await world.shows()).scannedBy(world);
      world.keys.held.asking = () => end(world);

      await expectLater(ask.allow(), throwsA(isA<AddEnded>()));
      expect(world.appended, isNull);
    });

    test('where $name, a PC that showed its code is not added', () async {
      final scan = await world.begin();
      final ask = await scan.read(await world.show());
      world.keys.held.asking = () => end(world);

      await expectLater(ask.allow(), throwsA(isA<AddEnded>()));
      expect(world.appended, isNull);
    });
  }

  test('a look that is not answered says nothing', () async {
    final ask = await (await world.shows()).scannedBy(world);
    world.fails['GET /v1/me/remote/approvals'] = 1;

    await ask.check();
  });

  test('a look after the time says it is over', () async {
    final ask = await (await world.shows()).scannedBy(world);
    world.running += approvalLasts;

    await expectLater(ask.check(), throwsA(isA<AddTimedOut>()));
  });

  test('another offer under the same proof is refused', () async {
    final show = await world.shows();
    await world.scan(show.code);
    final proof = world.scannedProof;
    await world.scan(show.code, '다른 휴대폰');
    world.scannedProof = proof;

    await expectLater(show.scanned(), throwsA(Refusal.proof));
    expect(world.appended, isNull);
  });

  for (final kind in [Kind.pc, Kind.browser]) {
    test('a ${kind.name} that scanned a phone\'s code is refused', () async {
      final show = await world.shows();
      Object? refused;
      try {
        await world.scan(show.code, '새 기기', kind);
        await show.scanned();
      } on Object catch (error) {
        refused = error;
      }

      expect(refused, Refusal.kind);
      expect(world.appended, isNull);
    });
  }

  test('a cancelled approval is ended and adds nothing', () async {
    final scan = await world.begin();
    final ask = await scan.read(await world.show());

    await scan.cancel();

    expect(world.open, isNull);
    await expectLater(ask.allow(), throwsA(isA<AddRefused>()));
    expect(world.appended, isNull);
  });

  test('an error that passes is asked through', () async {
    final scan = await world.begin();
    final code = await world.show();
    world.fails['GET /v1/me/remote/approvals'] = 1;
    world.fails['PUT'] = 1;
    final ask = await scan.read(code);
    world.fails['POST /v1/me/remote/lists'] = 1;

    expect(await ask.allow(), isTrue);
    expect(world.appended, isNotNull);
  });

  test('an entry that garam kept counts where its answer is lost', () async {
    world.answers = Answers.lost;
    final scan = await world.begin();
    final ask = await scan.read(await world.show());
    // The phone stops asking where the time ends.
    world.appending = () => world.running = approvalLasts;

    expect(await ask.allow(), isTrue);
  });

  test('an entry that the list does not hold is not allowed', () async {
    final scan = await world.begin();
    final ask = await scan.read(await world.show());
    // garam says so, and the list it gives out does not have it.
    world.answers = Answers.kept;
    final before = world.list;
    final self = world.self;
    world.appending = () =>
        world.list = DeviceList.read(account, before.entries);
    world.following = () {
      if (world.appended != null) {
        world.list = DeviceList.read(account, before.entries.take(1).toList());
        world.self = self;
      }
    };

    await expectLater(ask.allow(), throwsA(isA<AddRefused>()));
  });

  test('a refused entry is said as refused', () async {
    world.answers = Answers.refused;
    final scan = await world.begin();
    final ask = await scan.read(await world.show());
    world.appending = () => world.running = approvalLasts;

    await expectLater(ask.allow(), throwsA(isNot(isA<ResultUnknown>())));
    expect(world.appended, isNull);
  });

  test('an entry whose list is not read is looked for again', () async {
    final scan = await world.begin();
    final ask = await scan.read(await world.show());
    final old = world.store.kept;
    world.answers = Answers.lost;
    world.appending = () {
      world.running = approvalLasts;
      world.reached = false;
    };

    Object? thrown;
    try {
      // The phone has not written the entry down.
      world.following = () => world.store.kept = old;
      await ask.allow();
    } on ResultUnknown catch (unknown) {
      thrown = unknown;
    }
    final unknown = thrown! as ResultUnknown;
    await expectLater(unknown.check(), throwsA(isA<ResultUnknown>()));

    world
      ..following = null
      ..reached = true;
    expect(await unknown.check(), isTrue);
  });

  test('what the phone wrote down counts where following fails', () async {
    final scan = await world.begin();
    final ask = await scan.read(await world.show());
    world.appending = () => world.reached = false;

    expect(await ask.allow(), isTrue);
  });

  test('a list begun anew since the scan takes no entry', () async {
    final scan = await world.begin();
    final ask = await scan.read(await world.show());
    world.list = await DeviceList.begin(
      account,
      wall + 1,
      world.self,
      world.keys.held.key,
    );

    await expectLater(ask.allow(), throwsA(isA<AddRefused>()));
    expect(world.appended, isNull);
  });

  test('a cancel while the list is followed asks for nobody', () async {
    final scan = await world.begin();
    final ask = await scan.read(await world.show());
    var prompts = 0;
    world.keys.held.asking = () => prompts++;
    world.following = () => unawaited(scan.cancel());

    await expectLater(ask.allow(), throwsA(isA<AddRefused>()));
    expect(prompts, 0);
  });

  test('a cancel as the key is taken asks for nobody', () async {
    final scan = await world.begin();
    final ask = await scan.read(await world.show());
    var prompts = 0;
    world.keys.held.asking = () => prompts++;
    world.keys.taking = () => unawaited(scan.cancel());

    await expectLater(ask.allow(), throwsA(isA<AddRefused>()));
    expect(prompts, 0);
  });

  test('a cancel while the prompt is up gives garam no entry', () async {
    final scan = await world.begin();
    final ask = await scan.read(await world.show());
    world.keys.held.asking = () => unawaited(scan.cancel());

    await expectLater(ask.allow(), throwsA(isA<AddRefused>()));
    expect(world.appended, isNull);
  });

  test('a cancel while the entry is given stops the asking', () async {
    final scan = await world.begin();
    final ask = await scan.read(await world.show());
    world.answers = Answers.refused;
    var given = 0;
    world.appending = () {
      given++;
      unawaited(scan.cancel());
    };

    await expectLater(ask.allow(), throwsA(anything));
    expect(given, 1);
  });

  test('signing out while the prompt is up gives garam no entry', () async {
    final scan = await world.begin();
    final ask = await scan.read(await world.show());
    world.keys.held.asking = () => unawaited(world.store.clear());

    await expectLater(ask.allow(), throwsA(isA<AddRefused>()));
    expect(world.appended, isNull);
  });

  test('a code that is no code gives garam nothing', () async {
    final scan = await world.begin();
    await world.show();

    await expectLater(scan.read('https://example.com'), throwsA(anything));
    expect(world.parts, isEmpty);
  });

  test('an offer that is not the shown code\'s gives garam nothing', () async {
    final scan = await world.begin();
    final code = await world.show();
    await world.show('다른 PC');

    await expectLater(scan.read(code), throwsA(anything));
    expect(world.parts, isEmpty);
  });

  for (final (role, bots, sees) in [
    (Role.both, true, true),
    (Role.host, true, false),
    (Role.viewer, false, true),
  ]) {
    test('what a ${role.name} PC is for is read from its offer', () async {
      final scan = await world.begin();
      final ask = await scan.read(await world.show('새 PC', role));

      expect(ask.hostsBots, bots);
      expect(ask.seesChats, sees);
    });
  }

  /// An approval by numbers in which the browser has begun its half.
  Future<AddNumbers> byNumbers() async {
    final numbers = await world.adding().numbers();
    await world.browses();
    while (world.browserShows == null) {
      await numbers.check();
      await Future<void>.delayed(Duration.zero);
    }
    return numbers;
  }

  String other(String number) => number == '000000' ? '000001' : '000000';

  test('a browser is added by the two numbers, and only by allowing', () async {
    final numbers = await byNumbers();
    expect(world.openWay, 'numbers');
    expect(world.openAdds, Kind.browser.name);

    final (:number, :ask) = await numbers.type(world.browserShows!);
    // The browser takes the number the phone shows.
    world.browserTyping!.typed(number, world.moment(), Tries());
    expect(ask.kind, DeviceKind.browser);
    expect(ask.name, 'Chrome');
    expect(world.appended, isNull);

    expect(await ask.allow(), isTrue);
    expect(world.list.devices.last.kind, Kind.browser);
  });

  test('a wrong number is noted and adds nothing', () async {
    final numbers = await byNumbers();

    await expectLater(
      numbers.type(other(world.browserShows!)),
      throwsA(isA<WrongNumber>()),
    );
    expect(world.tries.kept!['wrong'], hasLength(1));
    expect(world.appended, isNull);
  });

  test('the fifth wrong number begins no more approvals', () async {
    for (var time = 1; time <= 5; time++) {
      world
        ..browser = null
        ..commitment = null
        ..browserOffer = null
        ..browserShows = null
        ..parts.clear();
      final numbers = await byNumbers();
      await expectLater(
        numbers.type(other(world.browserShows!)),
        throwsA(time < 5 ? isA<WrongNumber>() : isA<NumbersBlocked>()),
      );
    }
    world.asked.clear();

    await expectLater(world.adding().numbers(), throwsA(isA<NumbersBlocked>()));
    expect(world.asked, isNot(contains('POST /v1/me/remote/approvals')));
  });

  test('a number typed after the browser gave up is not taken', () async {
    final numbers = await byNumbers();
    final number = world.browserShows!;
    // The phone has the browser's offer by now.
    await Future<void>.delayed(const Duration(milliseconds: 20));
    world.open = null;

    await expectLater(numbers.type(number), throwsA(isA<AddEnded>()));
    await expectLater(numbers.check(), throwsA(isA<AddEnded>()));
  });

  test('an approval by numbers is over after two minutes', () async {
    final numbers = await world.adding().numbers();
    world.running += approvalLasts;

    expect(await numbers.left(), Duration.zero);
    await expectLater(numbers.check(), throwsA(isA<AddTimedOut>()));
  });

  test('an offer that was not committed to is refused', () async {
    final numbers = await world.adding().numbers();
    await world.browses();
    // Another hash than the browser's.
    world.commitment = world.list.id;

    await expectLater(numbers.type('123456'), throwsA(Refusal.commit));
    await expectLater(numbers.check(), throwsA(Refusal.commit));
  });

  test('a wrong number is told only once it is stored', () async {
    final numbers = await byNumbers();
    final writing = world.tries.writing = Completer<void>();
    Object? told;
    final typed = numbers
        .type(other(world.browserShows!))
        .then<void>((_) {}, onError: (Object error) => told = error);
    await Future<void>.delayed(const Duration(milliseconds: 20));
    expect(told, isNull);

    writing.complete();
    await typed;
    expect(told, isA<WrongNumber>());
  });

  test('a count that cannot be read allows nothing', () async {
    final numbers = await byNumbers();
    final number = world.browserShows!;
    world.tries.kept = {'wrong': 'none', 'until': 0};
    world.asked.clear();

    await expectLater(numbers.type(number), throwsA(isA<AddRefused>()));
    await expectLater(world.adding().numbers(), throwsA(isA<AddRefused>()));
    expect(world.asked, isNot(contains('POST /v1/me/remote/approvals')));
    expect(world.tries.kept!['wrong'], 'none');
  });

  /// The question of a browser connected by numbers.
  Future<AddAsk> asked() async {
    final numbers = await byNumbers();
    return (await numbers.type(world.browserShows!)).ask;
  }

  test('a browser that was not allowed in time is not added', () async {
    final ask = await asked();
    world.running += approvalLasts;

    await expectLater(ask.allow(), throwsA(isA<AddTimedOut>()));
    expect(world.appended, isNull);
  });

  test('signing out keeps a browser from being added', () async {
    final ask = await asked();
    await world.store.clear();

    await expectLater(ask.allow(), throwsA(isA<AddRefused>()));
    expect(world.appended, isNull);
  });

  test('an approval by numbers that was left adds nothing', () async {
    final numbers = await byNumbers();
    final ask = (await numbers.type(world.browserShows!)).ask;
    await numbers.cancel();

    await expectLater(ask.allow(), throwsA(isA<AddRefused>()));
    expect(world.appended, isNull);
  });
}

extension on AddShow {
  Future<AddAsk> scannedBy(World world) async {
    await world.scan(code);
    return scanned();
  }
}
