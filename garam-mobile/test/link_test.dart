import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/design/back_arrow.dart';
import 'package:garam_mobile/devices/pc_words.dart';
import 'package:garam_mobile/host/host_port.dart';
import 'package:garam_mobile/host/unlinked_host.dart';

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

  testWidgets('a new list leads to adding a PC', (tester) async {
    final link = FakeLink();
    final devices = FakeDevices();
    await open(tester, link, devices: devices);

    await press(tester, none);
    await press(tester, '새로 시작');
    expect(find.text('새 목록을 만들었습니다'), findsOneWidget);
    await press(tester, 'QR 찍기');

    expect(devices.asked, isNotEmpty);
    expect(find.text(_title), findsNothing);
  });

  testWidgets('a PC may be added later', (tester) async {
    await open(tester, FakeLink(), devices: FakeDevices());

    await press(tester, none);
    await press(tester, '새로 시작');
    await press(tester, '나중에');

    expect(find.text('새 목록을 만들었습니다'), findsNothing);
    expect(find.text(_title), findsNothing);
  });

  testWidgets('an old sign-in signs in again before the list is begun', (
    tester,
  ) async {
    final link = FakeLink()..signInOld = true;
    final session = FakeSession();
    await open(tester, link, session: session);

    await press(tester, none);
    await press(tester, '새로 시작');
    await press(tester, 'Google 계정으로 로그인');

    expect(link.asked, hasLength(2));
    expect(find.text('새 목록을 만들었습니다'), findsOneWidget);
  });

  testWidgets('a list that was not begun is said to have failed', (
    tester,
  ) async {
    await open(tester, FakeLink(allows: false));

    await press(tester, none);
    await press(tester, '새로 시작');

    expect(tester.takeException(), isFormatException);
    expect(find.textContaining('새 목록을 만들지 못했습니다'), findsOneWidget);
    expect(find.text('새 목록을 만들었습니다'), findsNothing);
  });
}
