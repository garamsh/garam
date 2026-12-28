import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/tab_shell.dart';
import 'package:garam_mobile/chat/chat_row.dart';
import 'package:garam_mobile/host/unlinked_host.dart';

import 'pumped_app.dart';

Future<void> tapTab(WidgetTester tester, AppTab tab) async {
  await tester.tap(find.byKey(ValueKey(tab)));
  // The first frame starts a scroll, the second is after its end.
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 300));
}

void main() {
  testWidgets('opens on Home and the menu leads to each screen', (
    tester,
  ) async {
    usePhone(tester);
    await pumpApp(tester);
    expect(find.text('내 차례'), findsOneWidget);
    await tapTab(tester, AppTab.chat);
    expect(find.byType(ChatRow), findsWidgets);
    await tapTab(tester, AppTab.cowork);
    expect(find.byType(ChatRow), findsNothing);
    expect(find.text('Cowork'), findsNWidgets(2));
  });

  testWidgets('back leads to Home, and from Home leaves the app', (
    tester,
  ) async {
    usePhone(tester);
    await pumpApp(tester, startTab: AppTab.chat);
    expect(await tester.binding.handlePopRoute(), isTrue);
    await tester.pump(const Duration(milliseconds: 300));
    expect(find.text('내 차례'), findsOneWidget);
    expect(find.byType(ChatRow), findsNothing);
    final popped = <String>[];
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (call) async {
        popped.add(call.method);
        return null;
      },
    );
    await tester.binding.handlePopRoute();
    expect(popped, contains('SystemNavigator.pop'));
  });

  testWidgets('choosing the shown tab again goes to its top', (tester) async {
    usePhone(tester, size: const Size(390, 400));
    await pumpApp(tester, startTab: AppTab.chat);
    await tester.drag(find.byType(ListView), const Offset(0, -200));
    await tester.pump(const Duration(seconds: 1));
    final position = tester
        .state<ScrollableState>(find.byType(Scrollable))
        .position;
    expect(position.pixels, greaterThan(0));
    await tapTab(tester, AppTab.cowork);
    await tapTab(tester, AppTab.chat);
    expect(position.pixels, greaterThan(0), reason: 'a tab keeps its place');
    await tapTab(tester, AppTab.chat);
    expect(position.pixels, 0);
  });

  testWidgets('a phone with no PC says so on every screen', (tester) async {
    usePhone(tester);
    await pumpApp(tester, host: const UnlinkedHost());
    for (final tab in AppTab.values) {
      await tapTab(tester, tab);
      expect(find.text('연결한 PC가 없습니다.'), findsOneWidget);
    }
  });

  testWidgets('nothing overflows at the largest text', (tester) async {
    usePhone(tester, size: const Size(320, 640), textScale: 3.2);
    for (final tab in AppTab.values) {
      await pumpApp(tester, startTab: tab);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox());
    }
  });

  testWidgets('a menu without Cowork has no screen of it', (tester) async {
    usePhone(tester);
    await pumpApp(tester, cowork: false);

    expect(find.text('Cowork', skipOffstage: false), findsNothing);
    expect(find.byKey(const ValueKey(AppTab.chat)), findsOneWidget);
  });
}
