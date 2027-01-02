import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/chat/composer.dart';
import 'package:garam_mobile/chat/stop_sheet.dart';

import 'pumped_app.dart';

void main() {
  testWidgets('a running turn offers a stop until words are typed', (
    tester,
  ) async {
    usePhone(tester);
    final semantics = tester.ensureSemantics();
    var stops = 0;
    await tester.pumpWidget(
      appOn(
        Scaffold(
          body: Composer(
            botName: '로아',
            onSend: (_) async {},
            onStop: () => stops++,
          ),
        ),
      ),
    );

    await tester.tap(find.bySemanticsLabel('멈추기'));
    expect(stops, 1);
    await tester.enterText(find.byType(TextField), '잠깐');
    await tester.pump();
    expect(find.bySemanticsLabel('멈추기'), findsNothing);
    semantics.dispose();
  });

  group('stopping', () {
    Future<List<String>> press(
      WidgetTester tester, {
      required bool hasWorkers,
      String? answer,
    }) async {
      usePhone(tester);
      final stopped = <String>[];
      await tester.pumpWidget(
        appOn(
          Builder(
            builder: (context) => TextButton(
              onPressed: () => stopTurn(
                context,
                botName: '로아',
                hasWorkers: hasWorkers,
                stop: () async => stopped.add('stopped'),
              ),
              child: const Text('press'),
            ),
          ),
        ),
      );
      await tester.tap(find.text('press'));
      await tester.pumpAndSettle();
      if (answer != null) {
        expect(stopped, isEmpty);
        expect(find.text('로아를 멈출까요?'), findsOneWidget);
        await tester.tap(find.text(answer));
        await tester.pumpAndSettle();
      }
      return stopped;
    }

    testWidgets('with no workers stops at once', (tester) async {
      expect(await press(tester, hasWorkers: false), ['stopped']);
    });

    testWidgets('with workers asks, and a yes stops', (tester) async {
      expect(await press(tester, hasWorkers: true, answer: '멈추기'), ['stopped']);
    });

    testWidgets('with workers asks, and keeping on stops nothing', (
      tester,
    ) async {
      expect(await press(tester, hasWorkers: true, answer: '계속하기'), isEmpty);
    });
  });
}
