import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/design/back_arrow.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/devices/link_port.dart';
import 'package:garam_mobile/devices/pc_words.dart';
import 'package:garam_mobile/devices/phone_keys.dart';
import 'package:garam_mobile/host/host_port.dart';
import 'package:garam_mobile/host/unlinked_host.dart';

import '../demo/fake_cowork.dart';
import '../demo/fake_devices.dart';
import '../demo/fake_link.dart';
import '../demo/fake_lock.dart';
import '../demo/fake_session.dart';

/// Says twice that no PC has approved the phone.
class _SaysTwice extends UnlinkedHost {
  const _SaysTwice();

  @override
  Stream<Home> watchHome() =>
      Stream.fromIterable(const [NoHomeHost(), NoHomeHost()]);
}

class _Says extends UnlinkedHost {
  const _Says(this.homes);

  final Stream<Home> homes;

  @override
  Stream<Home> watchHome() => homes;
}

Future<void> open(
  WidgetTester tester,
  FakeLink? link, {
  HostPort host = const UnlinkedHost(),
  FakeSession? session,
  FakeDevices? devices,
}) async {
  await tester.pumpWidget(
    GaramApp(
      cowork: FakeCowork(),
      host: host,
      lock: FakeLock(on: false),
      session: session ?? FakeSession(),
      link: link,
      devices: devices,
      locale: const Locale('ko'),
    ),
  );
  await tester.pumpAndSettle();
}

Future<void> scan(WidgetTester tester, FakeLink link) async {
  await tester.tap(find.text('QR 찍기'));
  await tester.pumpAndSettle();
  link.see!('RD1.code');
  // The camera reads the same code again before the screen is gone.
  link.see!('RD1.code');
  await tester.pumpAndSettle();
}

const _title = '쓰던 PC나 휴대폰에서\nQR을 띄우고 찍어 주세요';

void main() {
  testWidgets('a build that cannot link shows none of it', (tester) async {
    await open(tester, null);
    expect(find.text('QR 찍기'), findsNothing);
  });

  testWidgets('a phone whose PCs are not yet known, or that has one, is not '
      'led to linking', (tester) async {
    final homes = StreamController<Home>();
    addTearDown(homes.close);
    await open(tester, FakeLink(), host: _Says(homes.stream));
    expect(find.text('QR 찍기'), findsNothing);

    homes.add(const HostHome(pcs: [], missing: ['PC']));
    await tester.pumpAndSettle();
    homes.add(const NoHomeHost());
    await tester.pumpAndSettle();

    expect(find.text('QR 찍기'), findsNothing);
  });

  testWidgets('a phone is led to linking only once', (tester) async {
    await open(tester, FakeLink(), host: const _SaysTwice());
    await tester.tap(find.byType(BackArrow));
    await tester.pumpAndSettle();
    expect(find.text(_title), findsNothing);
  });

  testWidgets('a phone that is in the list is led to adding a PC', (
    tester,
  ) async {
    final devices = FakeDevices();
    await open(tester, FakeLink()..listed = true, devices: devices);

    expect(find.text(_title), findsNothing);
    expect(devices.asked, isNotEmpty);
  });

  testWidgets('another list on garam opens no screen by itself', (
    tester,
  ) async {
    final link = FakeLink();
    await open(tester, link, host: _Says(Stream.value(const OtherListHome())));

    expect(find.textContaining('이 휴대폰의 것과 다릅니다'), findsOneWidget);
    expect(find.text(_title), findsNothing);
  });

  testWidgets('erasing another connection is said before linking', (
    tester,
  ) async {
    const said = '이 휴대폰에 남아 있는 다른 계정의 연결은 지워집니다.';
    for (final erases in [false, true]) {
      final link = FakeLink(erasesOther: erases);
      await tester.pumpWidget(const SizedBox());
      await open(tester, link);
      await scan(tester, link);
      expect(find.text(said), erases ? findsOneWidget : findsNothing);
      expect(link.asked, hasLength(1));
    }
  });

  testWidgets('a code is read once and the PC named before linking', (
    tester,
  ) async {
    final link = FakeLink();
    await open(tester, link);
    await scan(tester, link);
    expect(find.text('샘의 PC와 연결할까요?'), findsOneWidget);
    expect(link.asked, hasLength(1));

    await tester.tap(find.text('연결'));
    await tester.pumpAndSettle();
    expect(find.text('샘의 PC와 연결했습니다'), findsOneWidget);
    await tester.tap(find.text('시작하기'));
    await tester.pumpAndSettle();
    // Led there once: the app is not sent back to it.
    expect(find.text(_title), findsNothing);
    expect(find.text('시작하기'), findsNothing);
  });

  testWidgets('a phone that shows the code is told what to press there', (
    tester,
  ) async {
    final link = FakeLink(pcName: '샘의 Galaxy', onPhone: true);
    await open(tester, link);
    await scan(tester, link);

    expect(find.text('샘의 Galaxy와\n연결할까요?'), findsOneWidget);
    expect(find.text('쓰던 휴대폰에서도 허용을 눌러 주세요.'), findsOneWidget);
    expect(find.text('PC에서도 허용을 눌러 주세요.'), findsNothing);
  });

  testWidgets('cancel links nothing', (tester) async {
    final link = FakeLink();
    await open(tester, link);
    await scan(tester, link);
    await tester.tap(find.text('취소'));
    await tester.pumpAndSettle();
    expect(find.text(_title), findsOneWidget);
    expect(link.asked, [contains(' read '), endsWith(' cancel')]);
    expect(find.textContaining('연결하지 못했습니다'), findsNothing);
  });

  for (final (name, link) in [
    ('a code that is none of garam\'s', FakeLink(reads: false)),
    ('a PC that does not allow it', FakeLink(allows: false)),
  ]) {
    testWidgets('$name is said to have failed', (tester) async {
      await open(tester, link);
      await scan(tester, link);
      if (link.reads) {
        await tester.tap(find.text('연결'));
        await tester.pumpAndSettle();
      }
      expect(tester.takeException(), isA<FormatException>());
      expect(find.text(_title), findsOneWidget);
      expect(find.textContaining('연결하지 못했습니다'), findsOneWidget);
    });
  }

  testWidgets('a PC that answers after the person turned back moves nothing', (
    tester,
  ) async {
    final link = FakeLink()..waits = Completer<void>();
    await open(tester, link);
    await scan(tester, link);
    await tester.tap(find.text('연결'));
    await tester.pump();
    await tester.tap(find.byType(BackArrow));
    await tester.pumpAndSettle();
    link.waits!.complete();
    await tester.pumpAndSettle();
    expect(find.text(_title), findsOneWidget);
    expect(find.text('샘의 PC와 연결했습니다'), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('a connection that turning back ended is not reported', (
    tester,
  ) async {
    final link = FakeLink(allows: false)..waits = Completer<void>();
    await open(tester, link);
    await scan(tester, link);
    await tester.tap(find.text('연결'));
    await tester.pump();
    await tester.tap(find.byType(BackArrow));
    await tester.pumpAndSettle();
    expect(link.asked.last, endsWith(' cancel'));

    link.waits!.complete();
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    expect(find.textContaining('연결하지 못했습니다'), findsNothing);
  });

  testWidgets('turning back from the camera reads nothing', (tester) async {
    final link = FakeLink();
    await open(tester, link);
    await tester.tap(find.text('QR 찍기'));
    await tester.pumpAndSettle();
    await tester.tap(find.bySemanticsLabel('닫기'));
    await tester.pumpAndSettle();
    expect(find.text(_title), findsOneWidget);
    expect(link.asked, isEmpty);
  });

  test('the particle follows the last sound of a name', () {
    expect(withParticle('샘의 PC'), '와');
    expect(withParticle('사무실 컴퓨터'), '와');
    expect(withParticle('거실'), '과');
  });

  Future<void> press(WidgetTester tester, String words) async {
    await tester.ensureVisible(find.text(words).last);
    await tester.tap(find.text(words).last);
    await tester.pumpAndSettle();
  }

  const none = '쓰던 기기가 하나도 없어요';

  testWidgets('a new list is asked about before it is begun', (tester) async {
    final link = FakeLink();
    await open(tester, link);

    await press(tester, none);
    await press(tester, '취소');

    expect(find.text(_title), findsOneWidget);
    expect(link.asked, isEmpty);
  });

  /// A link to an account with no list yet, so nothing is signed in for.
  FakeLink unlisted({bool allows = true}) =>
      FakeLink(allows: allows)..hasList = false;

  testWidgets('a new list leads to adding a PC', (tester) async {
    final link = unlisted();
    final devices = FakeDevices();
    await open(tester, link, devices: devices);

    await press(tester, none);
    await press(tester, '새로 시작');
    expect(find.text('새 목록을 만들었습니다'), findsOneWidget);
    await press(tester, 'QR 찍기');

    expect(devices.asked, isNotEmpty);
    expect(find.text(_title), findsNothing);
  });

  testWidgets('a lost device is signed out from there', (tester) async {
    await open(tester, unlisted(), devices: FakeDevices());

    await press(tester, none);
    await press(tester, '새로 시작');
    await press(tester, '잃어버린 기기에서 로그아웃');
    expect(find.text('로그인한 기기'), findsOneWidget);
    await tester.tap(find.byType(BackArrow).last);
    await tester.pumpAndSettle();

    expect(find.text('새 목록을 만들었습니다'), findsOneWidget);
  });

  testWidgets('a PC may be added later', (tester) async {
    await open(tester, unlisted(), devices: FakeDevices());

    await press(tester, none);
    await press(tester, '새로 시작');
    await press(tester, '나중에');

    expect(find.text('새 목록을 만들었습니다'), findsNothing);
    expect(find.text(_title), findsNothing);
  });

  testWidgets('a list is replaced only after signing in once more', (
    tester,
  ) async {
    final link = FakeLink();
    await open(tester, link);

    await press(tester, none);
    await press(tester, '새로 시작');
    expect(link.asked, isEmpty);
    await press(tester, 'Google 계정으로 로그인');

    expect(link.asked, hasLength(1));
    expect(find.text('새 목록을 만들었습니다'), findsOneWidget);
  });

  testWidgets('an old sign-in signs in again before the list is begun', (
    tester,
  ) async {
    final link = unlisted()..signInOld = true;
    await open(tester, link);

    await press(tester, none);
    await press(tester, '새로 시작');
    await press(tester, 'Google 계정으로 로그인');

    expect(link.asked, hasLength(2));
    expect(find.text('새 목록을 만들었습니다'), findsOneWidget);
  });

  testWidgets('a list that was not begun is said to have failed', (
    tester,
  ) async {
    await open(tester, unlisted(allows: false));

    await press(tester, none);
    await press(tester, '새로 시작');

    expect(tester.takeException(), isFormatException);
    expect(find.textContaining('새 목록을 만들지 못했습니다'), findsOneWidget);
    expect(find.text('새 목록을 만들었습니다'), findsNothing);
  });

  for (final (name, error, says) in <(String, Exception, String)>[
    ('not heard of', ListUnknown(), '아직 모릅니다'),
    ('begun elsewhere first', ListMoved(), '다른 기기에서'),
    ('without a screen lock', const KeyRefused(KeyRefusal.noLock), '화면 잠금'),
  ]) {
    testWidgets('a list $name is said so', (tester) async {
      final link = unlisted()..startFails = error;
      await open(tester, link);

      await press(tester, none);
      await press(tester, '새로 시작');

      expect(find.textContaining(says), findsOneWidget);
      expect(find.textContaining('만들지 못했습니다'), findsNothing);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('a list not heard of is checked again', (tester) async {
    final link = FakeLink()..unknown = true;
    await open(tester, link);

    await press(tester, '다시 확인');
    await press(tester, '다시 확인');

    // Without another sign-in.
    expect(link.asked, hasLength(1));
    expect(find.text('새 목록을 만들었습니다'), findsOneWidget);
  });

  testWidgets('after another device came first its way is shown', (
    tester,
  ) async {
    final link = unlisted()..startFails = ListMoved();
    await open(tester, link);
    await press(tester, none);
    await press(tester, '새로 시작');

    expect(find.text('새로 시작'), findsNothing);
    await press(tester, '그 기기에서 허용받기');

    expect(find.text(_title), findsOneWidget);
    expect(link.asked, hasLength(1));
  });

  testWidgets('a closed prompt is back at the question, saying nothing', (
    tester,
  ) async {
    final link = unlisted()
      ..startFails = const KeyRefused(KeyRefusal.cancelled);
    await open(tester, link);

    await press(tester, none);
    await press(tester, '새로 시작');

    expect(find.text('새로 시작'), findsOneWidget);
    expect(find.textContaining('만들지 못했습니다'), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('a connection of another account is said to go', (tester) async {
    await open(tester, FakeLink(erasesOther: true));

    await press(tester, none);

    expect(find.textContaining('다른 계정'), findsOneWidget);
  });

  testWidgets('after no answer the same list is checked', (tester) async {
    final link = FakeLink()..startFails = ListUnknown();
    await open(tester, link);
    await press(tester, none);
    await press(tester, '새로 시작');
    await press(tester, 'Google 계정으로 로그인');

    await press(tester, '다시 확인');

    // Checked, and not begun again nor signed in for again.
    expect(link.asked.map((one) => one.split(' ').skip(1).join(' ')), [
      'start over',
      'check',
    ]);
    expect(find.text('새 목록을 만들었습니다'), findsOneWidget);
  });

  testWidgets('a check stays a check once nothing waits', (tester) async {
    // Taken up, or dropped, behind the screen.
    final link = FakeLink()
      ..startFails = ListUnknown()
      ..settled = true;
    await open(tester, link);
    await press(tester, none);
    await press(tester, '새로 시작');
    await press(tester, 'Google 계정으로 로그인');

    await press(tester, '다시 확인');

    expect(link.asked.last, endsWith('check'));
  });

  testWidgets('one sign-in serves the presses after it', (tester) async {
    final link = FakeLink()
      ..startFails = const KeyRefused(KeyRefusal.cancelled);
    await open(tester, link);
    await press(tester, none);
    await press(tester, '새로 시작');
    await press(tester, 'Google 계정으로 로그인');

    await press(tester, '새로 시작');

    expect(link.asked, hasLength(2));
    expect(find.text('새 목록을 만들었습니다'), findsOneWidget);
  });

  testWidgets('a lost approval key leads to linking and is said', (
    tester,
  ) async {
    final link = FakeLink()
      ..listed = true
      ..lostApproval = true;
    await open(tester, link, devices: FakeDevices());

    expect(find.text(_title), findsOneWidget);
    expect(find.textContaining('승인 키가 없어졌습니다'), findsOneWidget);
  });

  testWidgets('nothing opens by itself where nothing was answered', (
    tester,
  ) async {
    await open(tester, FakeLink()..deaf = true, devices: FakeDevices());

    expect(find.text(_title), findsNothing);
  });

  testWidgets('a list not heard of is said, and may be given up', (
    tester,
  ) async {
    final link = FakeLink()
      ..unknown = true
      ..mayGiveUp = true;
    await open(tester, link);
    expect(find.text('확인하지 못한 새 목록이 있습니다'), findsOneWidget);
    expect(find.text(none), findsNothing);

    await press(tester, '그만두기');

    expect(link.asked.single, endsWith('give up'));
    expect(find.text('확인하지 못한 새 목록이 있습니다'), findsNothing);
    expect(find.text(none), findsOneWidget);
  });

  testWidgets('it is not given up where the old list may be gone', (
    tester,
  ) async {
    await open(tester, FakeLink()..unknown = true);

    expect(find.text('다시 확인'), findsOneWidget);
    expect(find.text('그만두기'), findsNothing);
  });
}
