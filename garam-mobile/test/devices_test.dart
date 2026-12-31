import 'dart:async';
import 'dart:typed_data';
import 'dart:ui';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/design/back_arrow.dart';
import 'package:garam_mobile/design/icons.dart';
import 'package:garam_mobile/design/mix.dart';
import 'package:garam_mobile/design/tokens.g.dart';
import 'package:garam_mobile/devices/devices_port.dart';
import 'package:garam_mobile/devices/qr_card.dart';
import 'package:garam_mobile/devices/pc_words.dart';
import 'package:garam_mobile/host/unlinked_host.dart';
import 'package:zxing2/qrcode.dart';

import '../demo/fake_cowork.dart';
import '../demo/fake_devices.dart';
import '../demo/fake_host.dart';
import '../demo/fake_lock.dart';
import '../demo/fake_session.dart';

Future<void> open(WidgetTester tester, FakeDevices? devices) async {
  await tester.pumpWidget(
    GaramApp(
      cowork: FakeCowork(),
      host: const UnlinkedHost(),
      lock: FakeLock(on: false),
      session: FakeSession(),
      devices: devices,
      locale: const Locale('ko'),
      now: () => demoNow,
    ),
  );
  await tester.pumpAndSettle();
  await tester.tap(
    find.byWidgetPredicate((w) => w is Line && w.icon == LineIcon.settings),
  );
  await tester.pumpAndSettle();
}

/// Chooses what is added, from the settings.
Future<void> choose(WidgetTester tester, String kind) async {
  await tester.tap(find.text('기기 더하기'));
  await tester.pumpAndSettle();
  await tester.tap(find.text(kind));
  await tester.pumpAndSettle();
}

/// From the settings to the question of the new device.
Future<void> reach(
  WidgetTester tester,
  FakeDevices devices, [
  String kind = 'PC',
]) async {
  await choose(tester, kind);
  devices.see!('RD1.code');
  await tester.pumpAndSettle();
}

const _ask = '샘의 사무실 PC를\n허용할까요?';
const _added = '샘의 사무실 PC를\n허용했습니다';

void main() {
  testWidgets('a build that cannot link lists no device', (tester) async {
    await open(tester, null);
    expect(find.text('기기'), findsNothing);
    expect(find.text('기기 더하기'), findsNothing);
  });

  testWidgets('every device but this one can be taken away', (tester) async {
    await open(tester, FakeDevices());
    expect(find.text('이 휴대폰'), findsOneWidget);
    expect(find.text('봇이 있는 PC, 연결됨'), findsOneWidget);
    expect(find.text('어제 연결'), findsOneWidget);
    expect(find.text('빼기'), findsNWidgets(2));
    expect(find.bySemanticsLabel('샘의 노트북 빼기'), findsOneWidget);
  });

  testWidgets('a device is taken away only after the person says so', (
    tester,
  ) async {
    final devices = FakeDevices();
    await open(tester, devices);
    await tester.tap(find.text('빼기').last);
    await tester.pumpAndSettle();
    expect(find.text('샘의 노트북을 뺄까요?'), findsOneWidget);
    await tester.tap(find.text('취소'));
    await tester.pumpAndSettle();
    expect(devices.asked, isEmpty);

    await tester.tap(find.text('빼기').last);
    await tester.pumpAndSettle();
    await tester.tap(find.text('빼기').last);
    await tester.pumpAndSettle();
    expect(devices.asked.single, endsWith('remove notebook'));
    // Until the PC has said it knows, the row says so.
    expect(find.text('뺐습니다'), findsOneWidget);
    expect(find.text('샘의 PC가 아직 확인하지 않았습니다'), findsOneWidget);
    expect(find.text('빼기'), findsOneWidget);
  });

  testWidgets('a device that could not be taken away is said', (tester) async {
    final devices = FakeDevices()..removes = false;
    await open(tester, devices);
    await tester.tap(find.text('빼기').last);
    await tester.pumpAndSettle();
    await tester.tap(find.text('빼기').last);
    await tester.pumpAndSettle();
    expect(find.text('빼지 못했습니다. 다시 시도해 주세요.'), findsOneWidget);
    expect(find.text('어제 연결'), findsOneWidget);
    expect(tester.takeException(), isFormatException);
  });

  testWidgets('a new PC is allowed only after what it gets is said', (
    tester,
  ) async {
    final devices = FakeDevices();
    await open(tester, devices);
    await reach(tester, devices);
    expect(find.text(_ask), findsOneWidget);
    expect(find.text('직접 시작한 것이 아니면 취소하세요.'), findsOneWidget);
    expect(devices.asked.where((one) => !one.contains(' add ')), hasLength(1));

    await tester.tap(find.text('허용'));
    await tester.pumpAndSettle();
    expect(find.text(_added), findsOneWidget);
    expect(find.byType(BackArrow), findsNothing);
    await tester.tap(find.text('확인'));
    await tester.pumpAndSettle();
    expect(find.text('기기 더하기'), findsOneWidget);
    expect(devices.cancelled, 0);
  });

  testWidgets('what is added is asked, and turning back begins nothing', (
    tester,
  ) async {
    final devices = FakeDevices();
    await open(tester, devices);
    await tester.tap(find.text('기기 더하기'));
    await tester.pumpAndSettle();
    expect(find.text('무엇을 더할까요?'), findsOneWidget);
    await tester.tapAt(const Offset(5, 5));
    await tester.pumpAndSettle();
    expect(find.text('무엇을 더할까요?'), findsNothing);
    expect(devices.asked, isEmpty);

    // And it is asked again the next time.
    await choose(tester, 'PC');
    expect(devices.asked.single, endsWith(' add computer'));
  });

  testWidgets('a browser in the list has its own mark', (tester) async {
    await open(tester, FakeDevices()..kindOfNotebook = DeviceKind.browser);
    Finder mark(LineIcon icon) =>
        find.byWidgetPredicate((w) => w is Line && w.icon == icon);
    expect(mark(LineIcon.globe), findsOneWidget);
    await tester.tap(find.text('빼기').last);
    await tester.pumpAndSettle();
    expect(mark(LineIcon.globe), findsNWidgets(2));
  });

  testWidgets('a browser is named and told what it gets', (tester) async {
    final devices = FakeDevices();
    await open(tester, devices);
    await choose(tester, '브라우저');
    expect(devices.asked.single, endsWith(' add browser'));
    expect(find.text('브라우저에 나온 QR을 맞춰 주세요'), findsOneWidget);
    devices.see!('RD1.code');
    await tester.pumpAndSettle();

    expect(find.text('이 브라우저를\n허용할까요?'), findsOneWidget);
    expect(find.text('Chrome, macOS'), findsOneWidget);
    expect(find.text('대화만 하는 브라우저'), findsOneWidget);
    expect(
      find.byWidgetPredicate((w) => w is Line && w.icon == LineIcon.globe),
      findsOneWidget,
    );
    expect(find.textContaining('"웹에서 쓰기"를 켠 PC의 봇들과'), findsOneWidget);
    expect(find.textContaining('대화를 모두 읽고'), findsNothing);
    await tester.tap(find.text('허용'));
    await tester.pumpAndSettle();
    expect(find.text('브라우저를 허용했습니다'), findsOneWidget);
    expect(find.textContaining('"웹에서 쓰기"를 켜세요'), findsOneWidget);
    expect(find.textContaining('새 PC'), findsNothing);
  });

  testWidgets('a browser that is not allowed is told where to begin again', (
    tester,
  ) async {
    final devices = FakeDevices()..allows = null;
    await open(tester, devices);
    await reach(tester, devices, '브라우저');
    await tester.tap(find.text('허용'));
    await tester.pumpAndSettle();
    expect(find.text('허용하지 못했습니다. 브라우저에서 QR을 다시 띄워 주세요.'), findsOneWidget);
    expect(tester.takeException(), isFormatException);
  });

  testWidgets('cancelling allows nothing', (tester) async {
    final devices = FakeDevices();
    await open(tester, devices);
    await reach(tester, devices);
    await tester.tap(find.text('취소'));
    await tester.pumpAndSettle();
    expect(devices.asked.where((one) => !one.contains(' add ')), hasLength(1));
    expect(devices.cancelled, 1);
    expect(find.text('기기 더하기'), findsOneWidget);
    expect(find.textContaining('허용하지 못했습니다'), findsNothing);
  });

  testWidgets('turning back from the phone\'s check keeps the question', (
    tester,
  ) async {
    final devices = FakeDevices(allows: false);
    await open(tester, devices);
    await reach(tester, devices);
    await tester.tap(find.text('허용'));
    await tester.pumpAndSettle();
    expect(find.text(_ask), findsOneWidget);
    expect(find.text(_added), findsNothing);
  });

  for (final (name, devices) in [
    ('a code that cannot be read', () => FakeDevices(reads: false)),
    ('an approval that fails', () => FakeDevices()..allows = null),
  ]) {
    testWidgets('$name is said, and nothing is called allowed', (tester) async {
      final fake = devices();
      await open(tester, fake);
      await reach(tester, fake);
      if (fake.reads) {
        await tester.tap(find.text('허용'));
        await tester.pumpAndSettle();
      }
      expect(find.text('허용하지 못했습니다. 새 PC에서 QR을 다시 띄워 주세요.'), findsOneWidget);
      expect(find.text(_added), findsNothing);
      expect(tester.takeException(), isFormatException);
    });
  }

  for (final (kind, bots, sees, role, gives) in [
    ('a PC that only chats', false, true, '대화만 하는 PC', '봇들과의 대화를 모두 읽고'),
    ('a PC with bots that reads too', true, true, '봇이 있는 PC', '봇들과의 대화를 모두 읽고'),
    ('a PC with bots alone', true, false, '봇이 있는 PC', '이 PC의 봇과 대화할 수'),
  ]) {
    testWidgets('what $kind is given is said', (tester) async {
      final devices = FakeDevices()
        ..newBots = bots
        ..newSees = sees;
      await open(tester, devices);
      await reach(tester, devices);

      expect(find.text(role), findsOneWidget);
      expect(find.textContaining(gives), findsOneWidget);
      expect(
        find.textContaining('대화를 모두 읽고'),
        sees ? findsOneWidget : findsNothing,
      );
    });
  }

  testWidgets('there is no way back while it is allowed', (tester) async {
    final answer = Completer<bool>();
    final devices = FakeDevices()..held = answer.future;
    await open(tester, devices);
    await reach(tester, devices);
    await tester.tap(find.text('허용'));
    await tester.pump();

    await tester.tap(find.byType(BackArrow));
    await tester.pumpAndSettle();
    expect(find.text(_ask), findsOneWidget);
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(find.text(_ask), findsOneWidget);
    expect(devices.cancelled, 0);

    answer.complete(true);
    await tester.pumpAndSettle();
    expect(find.text(_added), findsOneWidget);
  });

  testWidgets('an allowing that is not read yet is looked at again', (
    tester,
  ) async {
    final devices = FakeDevices()..known = false;
    await open(tester, devices);
    await reach(tester, devices);
    await tester.tap(find.text('허용'));
    await tester.pumpAndSettle();
    expect(find.text('아직 확인하지 못했습니다.'), findsOneWidget);
    expect(find.textContaining('허용하지 못했습니다'), findsNothing);
    expect(devices.cancelled, 0);

    await tester.tap(find.text('다시 확인'));
    await tester.pumpAndSettle();
    expect(find.text('아직 확인하지 못했습니다.'), findsOneWidget);

    devices.later = true;
    await tester.tap(find.text('다시 확인'));
    await tester.pumpAndSettle();
    expect(find.text(_added), findsOneWidget);
  });

  testWidgets('a removal that is not read yet is looked at again', (
    tester,
  ) async {
    final devices = FakeDevices()..known = false;
    await open(tester, devices);
    await tester.tap(find.text('빼기').last);
    await tester.pumpAndSettle();
    await tester.tap(find.text('빼기').last);
    await tester.pumpAndSettle();
    expect(find.text('아직 확인하지 못했습니다.'), findsOneWidget);

    devices.later = false;
    await tester.tap(find.text('다시 확인'));
    await tester.pumpAndSettle();
    expect(find.text('아직 확인하지 못했습니다.'), findsNothing);
    expect(find.text('빼지 못했습니다. 다시 시도해 주세요.'), findsOneWidget);
  });

  testWidgets('a list that is not the latest is said so', (tester) async {
    await open(tester, FakeDevices()..state = ListState.behind);
    expect(find.text('최신 목록이 아닙니다.'), findsOneWidget);
    expect(find.text('빼기'), findsWidgets);
  });

  testWidgets('a list that parted takes nothing in or out', (tester) async {
    await open(tester, FakeDevices()..state = ListState.forked);
    expect(find.textContaining('갈라져'), findsOneWidget);
    expect(find.text('빼기'), findsNothing);
    expect(find.text('기기 더하기'), findsNothing);
  });

  test('the particles follow the last syllable', () {
    expect(objectParticle('샘의 노트북'), '을');
    expect(objectParticle('샘의 PC'), '를');
    expect(subjectParticle('거실'), '이');
    expect(subjectParticle('샘의 PC'), '가');
  });

  test('the warning is mixed as the drawing mixes it', () {
    int argb(Palette palette) =>
        mixOklab(palette.warn, palette.background, 0.13).toARGB32();
    void near(int got, int want) {
      for (final shift in const [0, 8, 16]) {
        expect((got >> shift) & 255, closeTo((want >> shift) & 255, 1));
      }
    }

    near(argb(Palette.light), 0xfffaede3);
    near(argb(Palette.dark), 0xff252019);
  });

  testWidgets('a new phone scans the code shown and is then allowed', (
    tester,
  ) async {
    final devices = FakeDevices();
    await open(tester, devices);
    await choose(tester, '휴대폰');

    expect(devices.asked.first, endsWith(' add phone'));
    expect(find.text('새 휴대폰으로 찍어 주세요'), findsOneWidget);
    expect(find.byType(QrCard), findsOneWidget);
    expect(find.text('1분 52초 남음'), findsOneWidget);
    devices.remains = const Duration(seconds: 9);
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();
    expect(find.text('9초 남음'), findsOneWidget);

    devices.scanShown();
    await tester.pumpAndSettle();
    expect(find.text('샘의 새 휴대폰을\n허용할까요?'), findsOneWidget);
    expect(find.text('대화만 하는 휴대폰'), findsOneWidget);
    await tester.tap(find.text('허용'));
    await tester.pumpAndSettle();
    expect(find.text('새 휴대폰이 곧 연결됩니다.'), findsOneWidget);
    expect(devices.cancelled, 0);
  });

  testWidgets('a request that ended closes what asks, and says why', (
    tester,
  ) async {
    final devices = FakeDevices();
    await open(tester, devices);
    await choose(tester, '휴대폰');
    devices.scanShown();
    await tester.pumpAndSettle();
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('허용'), findsOneWidget);

    devices.over = const AddEnded();
    await tester.pump(const Duration(seconds: 1));
    await tester.pumpAndSettle();
    expect(find.text('허용'), findsNothing);
    expect(find.text('이미 끝난 요청이라 허용하지 않았습니다.'), findsOneWidget);
    expect(devices.cancelled, 1);
    expect(devices.asked.where((one) => one.endsWith(' allow')), isEmpty);
  });

  testWidgets('a request found over at the yes says why', (tester) async {
    final devices = FakeDevices();
    await open(tester, devices);
    await choose(tester, '휴대폰');
    devices.scanShown();
    await tester.pumpAndSettle();
    devices.over = const AddEnded();
    await tester.tap(find.text('허용'));
    await tester.pumpAndSettle();

    expect(find.text('이미 끝난 요청이라 허용하지 않았습니다.'), findsOneWidget);
  });

  testWidgets('the time ending while it asks is said as late', (tester) async {
    final devices = FakeDevices();
    await open(tester, devices);
    await choose(tester, '휴대폰');
    devices.scanShown();
    await tester.pumpAndSettle();
    devices.over = AddTimedOut();
    await tester.pump(const Duration(seconds: 1));
    await tester.pumpAndSettle();

    expect(find.text('2분이 지나\n연결을 멈췄습니다'), findsOneWidget);
  });

  testWidgets('a second yes and the system\'s back wait for the first', (
    tester,
  ) async {
    final held = Completer<bool>();
    final devices = FakeDevices()..held = held.future;
    await open(tester, devices);
    await choose(tester, '휴대폰');
    devices.scanShown();
    await tester.pumpAndSettle();
    await tester.tap(find.text('허용'));
    await tester.pump();
    await tester.tap(find.text('허용'));
    await tester.binding.handlePopRoute();
    // Not looked at while it is allowed: the entry may be given already.
    devices.over = const AddEnded();
    await tester.pump(const Duration(seconds: 2));
    expect(find.text('샘의 새 휴대폰을\n허용할까요?'), findsOneWidget);
    expect(devices.asked.where((one) => one.endsWith(' allow')), hasLength(1));

    held.complete(true);
    await tester.pumpAndSettle();
    expect(find.text('새 휴대폰이 곧 연결됩니다.'), findsOneWidget);
  });

  for (final asks in [false, true]) {
    final where = asks ? 'the question' : 'the shown code';
    testWidgets('the system\'s back from $where allows nothing', (
      tester,
    ) async {
      final devices = FakeDevices();
      await open(tester, devices);
      await choose(tester, '휴대폰');
      if (asks) {
        devices.scanShown();
        await tester.pumpAndSettle();
      }
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();

      expect(find.text('기기 더하기'), findsOneWidget);
      expect(devices.cancelled, 1);
    });
  }

  testWidgets('a code whose time is over is no longer shown', (tester) async {
    final devices = FakeDevices();
    await open(tester, devices);
    await choose(tester, '휴대폰');
    devices.remains = Duration.zero;
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();

    expect(find.byType(QrCard), findsNothing);
    expect(find.text('0초 남음'), findsOneWidget);
  });

  testWidgets('a scan behind another screen is asked once back', (
    tester,
  ) async {
    final devices = FakeDevices();
    await open(tester, devices);
    await choose(tester, '휴대폰');
    final navigator = tester.state<NavigatorState>(find.byType(Navigator));
    unawaited(
      navigator.push(
        MaterialPageRoute<void>(builder: (_) => const Text('above')),
      ),
    );
    await tester.pumpAndSettle();
    devices.scanShown();
    await tester.pumpAndSettle();
    expect(find.text('허용'), findsNothing);
    expect(find.byType(QrCard, skipOffstage: false), findsNothing);

    navigator.pop();
    await tester.pumpAndSettle();
    await tester.pump(const Duration(seconds: 1));
    await tester.pumpAndSettle();
    expect(find.text('허용'), findsOneWidget);
  });

  testWidgets('the code is covered as the app goes back', (tester) async {
    final devices = FakeDevices();
    await open(tester, devices);
    await choose(tester, '휴대폰');
    expect(find.byType(QrCard).hitTestable(), findsOneWidget);

    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    await tester.pump();
    expect(find.byType(QrCard).hitTestable(), findsNothing);

    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pump();
    expect(find.byType(QrCard).hitTestable(), findsOneWidget);
  });

  testWidgets('the drawn code reads back as the one shown', (tester) async {
    final devices = FakeDevices();
    await open(tester, devices);
    await choose(tester, '휴대폰');
    final shown = tester.widget<QrCard>(find.byType(QrCard)).code;
    final paint = find.descendant(
      of: find.byType(QrCard),
      matching: find.byType(CustomPaint),
    );
    final painter = tester.widget<CustomPaint>(paint).painter!;
    final size = tester.getSize(paint);

    // What is painted, on paper with a quiet zone, at three pixels a point.
    const scale = 3.0, quiet = 16.0;
    final side = ((size.width + 2 * quiet) * scale).round();
    final recorder = PictureRecorder();
    final canvas = Canvas(recorder)
      ..scale(scale)
      ..drawColor(const Color(0xffffffff), BlendMode.src)
      ..translate(quiet, quiet);
    painter.paint(canvas, size);
    final bytes = await tester.runAsync(() async {
      final image = await recorder.endRecording().toImage(side, side);
      return image.toByteData();
    });
    final rgba = bytes!.buffer.asUint8List();
    final pixels = Int32List.fromList([
      for (var at = 0; at < rgba.length; at += 4)
        0xff000000 | rgba[at] << 16 | rgba[at + 1] << 8 | rgba[at + 2],
    ]);
    final read = QRCodeReader().decode(
      BinaryBitmap(HybridBinarizer(RGBLuminanceSource(side, side, pixels))),
    );

    expect(read.text, shown);
    expect(shown, startsWith('RD1.'));
  });

  testWidgets('cancelling a shown code allows nothing', (tester) async {
    final devices = FakeDevices();
    await open(tester, devices);
    await choose(tester, '휴대폰');
    await tester.tap(find.text('취소'));
    await tester.pumpAndSettle();

    expect(find.byType(QrCard), findsNothing);
    expect(devices.cancelled, 1);
    // What answers a screen that is gone moves nothing.
    devices.scanShown();
    await tester.pumpAndSettle();
    expect(find.text('허용'), findsNothing);
    expect(find.textContaining('허용하지 못했습니다'), findsNothing);
  });

  testWidgets('an answer as the shown code is left takes nothing else away', (
    tester,
  ) async {
    final devices = FakeDevices();
    await open(tester, devices);
    await choose(tester, '휴대폰');
    await tester.tap(find.text('취소'));
    await tester.pump();
    // As the approval's end answers while the screen still slides away.
    devices.scanShown();
    await tester.pumpAndSettle();

    expect(find.text('기기 더하기'), findsOneWidget);
  });

  testWidgets('a code that ran out is begun again only when asked', (
    tester,
  ) async {
    final devices = FakeDevices();
    await open(tester, devices);
    await choose(tester, '휴대폰');
    devices.shown.completeError(AddTimedOut());
    devices.shown = Completer();
    await tester.pumpAndSettle();

    expect(find.text('2분이 지나\n연결을 멈췄습니다'), findsOneWidget);
    await tester.tap(find.text('다시 시작'));
    await tester.pumpAndSettle();
    expect(devices.cancelled, 1);
    expect(find.byType(QrCard), findsOneWidget);
    expect(
      devices.asked.where((one) => one.endsWith(' add phone')),
      hasLength(2),
    );

    devices.shown.completeError(AddTimedOut());
    await tester.pumpAndSettle();
    await tester.tap(find.text('닫기'));
    await tester.pumpAndSettle();
    expect(find.text('기기 더하기'), findsOneWidget);
    expect(
      devices.asked.where((one) => one.endsWith(' add phone')),
      hasLength(2),
    );
  });

  testWidgets('a shown code that fails says where to begin again', (
    tester,
  ) async {
    final devices = FakeDevices();
    await open(tester, devices);
    await choose(tester, '휴대폰');
    devices.shown.completeError(const FormatException('not reached'));
    await tester.pumpAndSettle();
    tester.takeException();

    expect(find.text('허용하지 못했습니다. QR을 다시 띄워 주세요.'), findsOneWidget);
    expect(devices.cancelled, 1);
  });

  /// From the settings to the number a browser shows.
  Future<void> byNumbers(WidgetTester tester, FakeDevices devices) async {
    await open(tester, devices);
    await choose(tester, '브라우저');
    await tester.tap(find.text('숫자로 연결'));
    await tester.pumpAndSettle();
  }

  testWidgets('a browser is connected by numbers and then allowed', (
    tester,
  ) async {
    final devices = FakeDevices();
    await byNumbers(tester, devices);
    // The camera's approval is over before the other begins.
    expect(devices.cancelled, 1);
    expect(find.text('브라우저에 나온 숫자를\n적어 주세요'), findsOneWidget);

    await tester.enterText(find.byType(TextField), '482913');
    await tester.pumpAndSettle();
    expect(find.text('706'), findsOneWidget);
    expect(find.text('254'), findsOneWidget);
    expect(find.text('1분 52초 남음'), findsOneWidget);
    expect(find.text('브라우저에 이 숫자를 적은 뒤\n"다음"을 누르세요.'), findsOneWidget);
    await tester.tap(find.text('다음'));
    await tester.pumpAndSettle();

    // Going on allows nothing by itself.
    expect(devices.asked.where((one) => one.endsWith('allow')), isEmpty);
    await tester.tap(find.text('허용'));
    await tester.pumpAndSettle();
    expect(devices.asked.last, endsWith('allow'));
    expect(find.text('브라우저를 허용했습니다'), findsOneWidget);
  });

  testWidgets('a browser that gives up allows nothing', (tester) async {
    final devices = FakeDevices();
    await byNumbers(tester, devices);
    await tester.enterText(find.byType(TextField), '482913');
    await tester.pumpAndSettle();

    devices.over = const AddEnded();
    await tester.pump(const Duration(seconds: 1));
    await tester.pumpAndSettle();

    expect(find.text('706'), findsNothing);
    expect(find.text('허용'), findsNothing);
    expect(devices.asked.where((one) => one.endsWith('allow')), isEmpty);
    expect(devices.cancelled, 2);
  });

  testWidgets('a wrong number ends the approval and is begun again', (
    tester,
  ) async {
    final devices = FakeDevices();
    await byNumbers(tester, devices);
    await tester.enterText(find.byType(TextField), '111111');
    await tester.pumpAndSettle();

    expect(find.text('숫자가 달라\n연결을 멈췄습니다'), findsOneWidget);
    expect(devices.cancelled, 2);
    await tester.tap(find.text('다시 시작'));
    await tester.pumpAndSettle();
    expect(find.byType(TextField), findsOneWidget);
    expect(
      devices.asked.where((one) => one.endsWith('add numbers')),
      hasLength(2),
    );
  });

  testWidgets('too many wrong numbers offer no other try', (tester) async {
    final devices = FakeDevices()..blocked = true;
    await byNumbers(tester, devices);

    expect(find.text('숫자를 다섯 번 틀렸습니다'), findsOneWidget);
    expect(find.text('다시 시작'), findsNothing);
    await tester.tap(find.text('닫기'));
    await tester.pumpAndSettle();
    expect(find.text('기기 더하기'), findsOneWidget);
  });

  testWidgets('the time ending while the number is typed is said', (
    tester,
  ) async {
    final devices = FakeDevices();
    await byNumbers(tester, devices);

    devices.over = AddTimedOut();
    await tester.pump(const Duration(seconds: 1));
    await tester.pumpAndSettle();

    expect(find.text('2분이 지나\n연결을 멈췄습니다'), findsOneWidget);
    expect(find.text('휴대폰과 브라우저에서\n다시 시작해 주세요.'), findsOneWidget);
  });

  testWidgets('turning back from the number goes to the camera', (
    tester,
  ) async {
    final devices = FakeDevices();
    await byNumbers(tester, devices);

    await tester.tap(find.byType(BackArrow));
    await tester.pumpAndSettle();

    expect(find.text('숫자로 연결'), findsOneWidget);
    expect(devices.cancelled, 2);
  });

  /// From the settings to the number this phone shows.
  Future<void> shownNumber(WidgetTester tester, FakeDevices devices) async {
    await byNumbers(tester, devices);
    await tester.enterText(find.byType(TextField), '482913');
    await tester.pumpAndSettle();
    expect(find.text('706'), findsOneWidget);
  }

  Future<void> second(WidgetTester tester) async {
    await tester.pump(const Duration(seconds: 1));
    await tester.pumpAndSettle();
  }

  testWidgets('cancelling on the shown number allows nothing', (tester) async {
    final devices = FakeDevices();
    await shownNumber(tester, devices);
    await tester.tap(find.text('취소'));
    await tester.pumpAndSettle();

    expect(find.text('706'), findsNothing);
    expect(find.text('허용'), findsNothing);
    expect(devices.cancelled, 2);
  });

  testWidgets('the system\'s back from the shown number allows nothing', (
    tester,
  ) async {
    final devices = FakeDevices();
    await shownNumber(tester, devices);
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();

    expect(find.text('706'), findsNothing);
    expect(find.text('허용'), findsNothing);
    expect(devices.cancelled, 2);
  });

  testWidgets('the time ending on the shown number is said', (tester) async {
    final devices = FakeDevices();
    await shownNumber(tester, devices);
    devices.over = AddTimedOut();
    await second(tester);

    expect(find.text('2분이 지나\n연결을 멈췄습니다'), findsOneWidget);
    expect(find.text('허용'), findsNothing);
  });

  for (final shown in [false, true]) {
    final on = shown ? 'shown' : 'typed';
    testWidgets('an end waits for the screen over the $on number', (
      tester,
    ) async {
      final devices = FakeDevices();
      await (shown ? shownNumber : byNumbers)(tester, devices);
      final navigator = tester.state<NavigatorState>(
        find.byType(Navigator).first,
      );
      unawaited(
        navigator.push(
          MaterialPageRoute<void>(builder: (_) => const Text('over it')),
        ),
      );
      await tester.pumpAndSettle();

      devices.over = const AddEnded();
      await second(tester);
      expect(find.text('over it'), findsOneWidget);

      navigator.pop();
      await tester.pumpAndSettle();
      await second(tester);
      expect(find.text('706'), findsNothing);
      expect(find.byType(TextField), findsNothing);
    });

    testWidgets('the $on number\'s look is not asked twice at once', (
      tester,
    ) async {
      final devices = FakeDevices();
      await (shown ? shownNumber : byNumbers)(tester, devices);
      final held = devices.looking = Completer<void>();
      devices.looks = 0;
      for (var i = 0; i < 3; i++) {
        await tester.pump(const Duration(seconds: 1));
      }
      expect(devices.looks, 1);

      held.complete();
      await tester.pumpAndSettle();
    });
  }

  testWidgets('a number typed again meanwhile is not sent again', (
    tester,
  ) async {
    final devices = FakeDevices();
    await byNumbers(tester, devices);
    final held = devices.typing = Completer<void>();
    await tester.enterText(find.byType(TextField), '482913');
    await tester.pump();
    final field = tester.widget<TextField>(find.byType(TextField));
    field.onChanged!('482913');
    await tester.pump();

    expect(devices.asked.where((one) => one.contains(' type ')), hasLength(1));
    held.complete();
    await tester.pumpAndSettle();
    expect(find.text('706'), findsOneWidget);
  });

  testWidgets('a failure by numbers says where to begin again', (tester) async {
    final devices = FakeDevices();
    await byNumbers(tester, devices);
    devices.over = const FormatException('another offer');
    await second(tester);
    expect(tester.takeException(), isA<FormatException>());

    expect(find.text('추가하지 못했습니다. 브라우저에서 처음부터 다시 해 주세요.'), findsOneWidget);
  });

  testWidgets('only a browser is offered the numbers', (tester) async {
    await open(tester, FakeDevices());
    await choose(tester, 'PC');
    expect(find.text('숫자로 연결'), findsNothing);
  });
}
