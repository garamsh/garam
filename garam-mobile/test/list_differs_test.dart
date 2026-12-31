import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/chat/composer.dart';
import 'package:garam_mobile/devices/devices_port.dart';
import 'package:garam_mobile/host/host_port.dart';
import 'package:garam_mobile/host/unlinked_host.dart';

import '../demo/fake_cowork.dart';
import '../demo/fake_devices.dart';
import '../demo/fake_host.dart';
import '../demo/fake_link.dart';
import '../demo/fake_lock.dart';
import '../demo/fake_session.dart';
import 'pumped_app.dart';

/// A phone that reads that the account's list is another, and no chat.
class _Other extends UnlinkedHost {
  const _Other();

  @override
  Stream<Home> watchHome() => Stream.value(const OtherListHome());
}

/// The same, with a chat still on the screen.
class _OtherWithChats extends FakeHost {
  @override
  Stream<Home> watchHome() => Stream.value(const OtherListHome());
}

void main() {
  final said = find.textContaining('이 휴대폰의 것과 다릅니다');

  Future<void> press(WidgetTester tester, Finder found) async {
    await tester.tap(found);
    await tester.pumpAndSettle();
  }

  Future<void> open(
    WidgetTester tester, {
    HostPort host = const _Other(),
    FakeDevices? devices,
  }) async {
    usePhone(tester);
    await tester.pumpWidget(
      GaramApp(
        cowork: FakeCowork(),
        host: host,
        lock: FakeLock(on: false),
        session: FakeSession(),
        link: FakeLink(),
        devices: devices,
        locale: const Locale('ko'),
      ),
    );
    // A working bot's ring turns without end, so nothing settles.
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
  }

  testWidgets('the home says so, and leads to linking', (tester) async {
    await open(tester);
    expect(find.text('QR 찍기'), findsNothing);

    await press(tester, find.text('다시 연결'));

    expect(find.text('QR 찍기'), findsOneWidget);
  });

  testWidgets('the chat list says so in place of why it is empty', (
    tester,
  ) async {
    await open(tester);

    await press(tester, find.text('채팅'));

    expect(said.hitTestable(), findsOneWidget);
    expect(find.text('연결한 PC가 없습니다.').hitTestable(), findsNothing);
  });

  testWidgets('a chat has it where words are written', (tester) async {
    await open(tester, host: _OtherWithChats());
    await tester.tap(find.text('채팅'));
    await tester.pump(const Duration(seconds: 1));

    // The chat's working ring turns without end.
    await tester.tap(find.text('로아'));
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));

    expect(find.byType(Composer), findsNothing);
    expect(said.hitTestable(), findsOneWidget);
  });

  testWidgets('the settings show this phone alone, and add none', (
    tester,
  ) async {
    await open(tester, devices: FakeDevices()..state = ListState.other);

    await press(tester, find.byTooltip('설정'));

    expect(said.hitTestable(), findsOneWidget);
    expect(find.text('기기 더하기'), findsNothing);
    expect(find.text('빼기'), findsNothing);
  });
}
