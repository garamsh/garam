import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/devices/phone_scanner.dart';
import 'package:garam_mobile/devices/scan_screen.dart';
import 'package:garam_mobile/l10n/app_localizations.dart';

const _other = 'garam 코드가 아닙니다';
const _denied = 'QR을 찍으려면 카메라를 허용해 주세요';

void main() {
  late List<String> asked;
  late List<String> read;
  const camera = MethodChannel('sh.garam.mobile/qr/7');

  Future<void> open(WidgetTester tester) async {
    // The system makes its view once.
    var shown = false;
    asked = [];
    read = [];
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(camera, (
      call,
    ) async {
      asked.add(call.method);
      return null;
    });
    await tester.pumpWidget(
      MaterialApp(
        locale: const Locale('ko'),
        localizationsDelegates: Words.localizationsDelegates,
        supportedLocales: Words.supportedLocales,
        home: const SizedBox(),
      ),
    );
    tester
        .state<NavigatorState>(find.byType(Navigator))
        .push<String>(
          MaterialPageRoute(
            builder: (_) => ScanScreen(
              aim: '맞춰 주세요',
              scanner: (onCode) => PhoneScanner(
                accepts: (text) => text == 'ours',
                onCode: (code) {
                  read.add(code);
                  onCode(code);
                },
                view: (made) {
                  if (!shown) {
                    WidgetsBinding.instance.addPostFrameCallback(
                      (_) => made(7),
                    );
                  }
                  shown = true;
                  return const SizedBox.expand();
                },
              ),
            ),
          ),
        );
    await tester.pumpAndSettle();
  }

  Future<void> say(WidgetTester tester, String method, [Object? with_]) async {
    await tester.binding.defaultBinaryMessenger.handlePlatformMessage(
      camera.name,
      const StandardMethodCodec().encodeMethodCall(MethodCall(method, with_)),
      (_) {},
    );
    await tester.pump();
  }

  testWidgets('another code is said to be none and the camera reads on', (
    tester,
  ) async {
    await open(tester);

    await say(tester, 'read', 'https://example.com');

    expect(find.text(_other), findsOneWidget);
    expect(read, isEmpty);
    expect(asked, ['start']);
  });

  testWidgets('one code is taken and the camera stops', (tester) async {
    await open(tester);

    await say(tester, 'read', 'ours');
    await say(tester, 'read', 'ours');
    await tester.pumpAndSettle();

    expect(read, ['ours']);
    expect(asked, contains('stop'));
    expect(asked.where((one) => one == 'start'), hasLength(1));
    expect(find.byType(ScanScreen), findsNothing);
  });

  testWidgets('leaving the screen stops the camera', (tester) async {
    await open(tester);

    await tester.tap(find.bySemanticsLabel('닫기'));
    await tester.pumpAndSettle();

    expect(asked.last, 'stop');
  });

  testWidgets('the camera is off while the app is behind', (tester) async {
    await open(tester);

    for (final state in [
      AppLifecycleState.inactive,
      AppLifecycleState.hidden,
    ]) {
      tester.binding.handleAppLifecycleStateChanged(state);
    }
    expect(asked.last, 'stop');
    for (final state in [
      AppLifecycleState.inactive,
      AppLifecycleState.resumed,
    ]) {
      tester.binding.handleAppLifecycleStateChanged(state);
    }
    expect(asked.last, 'start');
  });

  testWidgets('a camera that is refused says why and leads to the settings', (
    tester,
  ) async {
    await open(tester);

    await say(tester, 'denied');

    expect(find.text(_denied), findsOneWidget);
    expect(find.text('맞춰 주세요'), findsNothing);
    await tester.tap(find.text('설정 열기'));
    expect(asked.last, 'settings');

    await say(tester, 'allowed');
    expect(find.text(_denied), findsNothing);
    expect(find.text('맞춰 주세요'), findsOneWidget);
  });

  testWidgets('a camera that does not open is said and tried on the way back', (
    tester,
  ) async {
    await open(tester);

    await say(tester, 'failed');

    expect(find.text('카메라를 열 수 없습니다'), findsOneWidget);
    expect(find.text('맞춰 주세요'), findsNothing);
    for (final state in [
      AppLifecycleState.inactive,
      AppLifecycleState.hidden,
      AppLifecycleState.inactive,
      AppLifecycleState.resumed,
    ]) {
      tester.binding.handleAppLifecycleStateChanged(state);
    }
    expect(asked, ['start', 'stop', 'start']);

    await say(tester, 'allowed');
    expect(find.text('카메라를 열 수 없습니다'), findsNothing);
    expect(find.text('맞춰 주세요'), findsOneWidget);
  });
}
