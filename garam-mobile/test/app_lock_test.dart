import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/design/back_arrow.dart';

import '../demo/fake_host.dart';
import '../demo/fake_lock.dart';
import '../demo/fake_session.dart';
import 'pumped_app.dart';

Future<void> _pump(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 400));
}

/// Leaves the app and comes back [after].
Future<void> _away(
  WidgetTester tester,
  Duration after,
  void Function(Duration) passes,
) async {
  for (final state in [
    AppLifecycleState.inactive,
    AppLifecycleState.hidden,
    AppLifecycleState.paused,
  ]) {
    tester.binding.handleAppLifecycleStateChanged(state);
  }
  passes(after);
  for (final state in [
    AppLifecycleState.hidden,
    AppLifecycleState.inactive,
    AppLifecycleState.resumed,
  ]) {
    tester.binding.handleAppLifecycleStateChanged(state);
  }
  await _pump(tester);
}

Future<(FakeLock, void Function(Duration))> _open(
  WidgetTester tester,
  FakeLock lock,
) async {
  usePhone(tester);
  var now = demoNow;
  await pumpApp(tester, lock: lock, now: () => now);
  await _pump(tester);
  return (lock, (Duration by) => now = now.add(by));
}

/// A phone that cannot tell whether the lock is on.
class _UnreadableLock extends FakeLock {
  @override
  Future<bool> isOn() async => throw StateError('unreadable');
}

final _home = find.text('내 차례');
final _locked = find.text('잠겨 있습니다');

void main() {
  testWidgets('nothing is shown until the person is checked', (tester) async {
    final (lock, _) = await _open(tester, FakeLock(passes: false));
    expect(_home, findsNothing);
    expect(_locked, findsOneWidget);

    lock.passes = true;
    await tester.tap(find.text('잠금 해제'));
    await _pump(tester);

    expect(_home, findsOneWidget);
  });

  testWidgets('a lock that cannot be read stays locked', (tester) async {
    final (lock, _) = await _open(tester, _UnreadableLock()..passes = false);
    expect(tester.takeException(), isStateError);
    expect(_home, findsNothing);

    lock.passes = true;
    await tester.tap(find.text('잠금 해제'));
    await _pump(tester);

    expect(_home, findsOneWidget);
  });

  testWidgets('a minute away locks again and less does not', (tester) async {
    final (lock, passes) = await _open(tester, FakeLock());
    expect(lock.asked, hasLength(1));

    await _away(tester, const Duration(seconds: 59), passes);
    expect(lock.asked, hasLength(1));
    expect(_home, findsOneWidget);

    lock.passes = false;
    await _away(tester, const Duration(minutes: 1), passes);
    expect(lock.asked, hasLength(2));
    expect(_home, findsNothing);
  });

  testWidgets('the app is covered once it is not the one in use', (
    tester,
  ) async {
    final (lock, passes) = await _open(tester, FakeLock());
    void go(AppLifecycleState state) =>
        tester.binding.handleAppLifecycleStateChanged(state);

    go(AppLifecycleState.inactive);
    await tester.pump();
    expect(_home.hitTestable(), findsNothing);

    go(AppLifecycleState.resumed);
    await tester.pump();
    expect(_home.hitTestable(), findsOneWidget);
    expect(lock.asked, hasLength(1), reason: 'a short while asks nothing');

    await lock.setOn(false);
    await tester.pump();
    go(AppLifecycleState.inactive);
    await tester.pump();
    expect(_home.hitTestable(), findsOneWidget);
    go(AppLifecycleState.resumed);
  });

  testWidgets('a clock set back locks', (tester) async {
    final (lock, passes) = await _open(tester, FakeLock());

    lock.passes = false;
    await _away(tester, const Duration(hours: -1), passes);

    expect(lock.asked, hasLength(2));
    expect(_home, findsNothing);
  });

  testWidgets('a phone with no screen lock shows nothing', (tester) async {
    final (lock, passes) = await _open(
      tester,
      FakeLock(on: false, screenLock: false),
    );
    expect(_home, findsNothing);
    expect(find.text('휴대폰에 화면 잠금을 설정해 주세요'), findsOneWidget);

    lock.screenLock = true;
    await _away(tester, const Duration(seconds: 1), passes);
    expect(_home, findsOneWidget);

    lock.screenLock = false;
    await _away(tester, const Duration(seconds: 1), passes);
    expect(_home, findsNothing);
  });

  testWidgets('turning the lock either way asks for the person', (
    tester,
  ) async {
    final (lock, _) = await _open(tester, FakeLock(on: false));
    expect(lock.asked, isEmpty, reason: 'a lock that is off asks nothing');
    await tester.tap(find.byTooltip('설정'));
    await _pump(tester);

    for (final on in [true, false]) {
      lock.passes = false;
      await tester.tap(find.text('앱 잠금'));
      await _pump(tester);
      expect(lock.on, !on);

      lock.passes = true;
      await tester.tap(find.text('앱 잠금'));
      await _pump(tester);
      expect(lock.on, on);
    }
    expect(lock.asked, hasLength(4));
  });

  testWidgets('a lock turned on asks after a minute away', (tester) async {
    final (lock, passes) = await _open(tester, FakeLock(on: false));
    await lock.setOn(true);
    await tester.pump();

    await _away(tester, const Duration(minutes: 2), passes);

    expect(lock.asked, hasLength(1));
  });

  testWidgets('at the largest text the lock screen overflows nothing', (
    tester,
  ) async {
    usePhone(tester, size: const Size(320, 640), textScale: 3.2);
    for (final lock in [FakeLock(passes: false), FakeLock(screenLock: false)]) {
      await pumpApp(tester, lock: lock);
      await _pump(tester);
      await tester.pumpWidget(const SizedBox());
    }
  });

  testWidgets('a screen with a password is covered with the lock off', (
    tester,
  ) async {
    usePhone(tester);
    final lock = FakeLock(on: false);
    await pumpApp(tester, lock: lock, session: FakeSession(signedIn: false));
    await _pump(tester);
    await tester.tap(find.text('비밀번호로 로그인'));
    await _pump(tester);
    expect(lock.concealed, isTrue);

    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    await tester.pump();

    expect(find.byType(TextField).hitTestable(), findsNothing);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pump();
    expect(find.byType(TextField).hitTestable(), findsWidgets);

    await tester.tap(find.byType(BackArrow));
    await _pump(tester);
    await _pump(tester);
    expect(lock.concealed, isFalse);
  });
}
