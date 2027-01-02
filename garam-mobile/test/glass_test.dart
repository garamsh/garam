import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/design/drawn.dart';
import 'package:garam_mobile/design/glass.dart';
import 'package:garam_mobile/design/theme.dart';
import 'package:garam_mobile/design/tokens.g.dart';
import 'package:garam_mobile/design/translucency.dart';

double _contrast(Color a, Color b) {
  final first = a.computeLuminance() + 0.05;
  final second = b.computeLuminance() + 0.05;
  return first > second ? first / second : second / first;
}

Future<void> _show(WidgetTester tester, {bool highContrast = false}) =>
    tester.pumpWidget(
      MaterialApp(
        theme: garamTheme(Brightness.light),
        home: MediaQuery(
          data: MediaQueryData(highContrast: highContrast),
          child: BackdropGroup(
            child: const Column(
              children: [
                Glass(radius: 30, child: SizedBox(height: 60, width: 300)),
                Glass.top(child: SizedBox(height: 60, width: 300)),
              ],
            ),
          ),
        ),
      ),
    );

const _fast = Duration(milliseconds: 8);
const _slow = Duration(milliseconds: 20);

void main() {
  tearDown(translucency.reset);

  test('words keep 4.5 to 1 on what they stand on', () {
    for (final p in [Palette.light, Palette.dark]) {
      for (final on in [p.background, p.muted, p.popover]) {
        for (final words in [p.foreground, p.mutedForeground, p.asking]) {
          expect(_contrast(words, on), greaterThanOrEqualTo(4.5));
        }
      }
      expect(_contrast(p.primaryForeground, p.primary), greaterThan(4.5));
      expect(_contrast(p.foreground, p.sheetSoft), greaterThan(4.5));
      expect(_contrast(p.danger, p.popover), greaterThan(4.5));
      // Whatever passes behind a see-through surface.
      for (final behind in [
        const Color(0xff000000),
        const Color(0xffffffff),
        p.primary,
      ]) {
        final seen = Color.alphaBlend(p.glass, behind);
        expect(_contrast(p.onGlass, seen), greaterThanOrEqualTo(4.5));
      }
      expect(_contrast(p.onGlass, p.glassSolid), greaterThan(4.5));
    }
  });

  testWidgets('it blurs, and is solid where the person asks', (tester) async {
    await _show(tester);
    expect(find.byType(BackdropFilter), findsNWidgets(2));

    await _show(tester, highContrast: true);
    expect(find.byType(BackdropFilter), findsNothing);

    await _show(tester);
    translucency.reduced = true;
    await tester.pump();
    expect(find.byType(BackdropFilter), findsNothing);
    translucency.reduced = false;
    await tester.pump();
    expect(find.byType(BackdropFilter), findsNWidgets(2));
  });

  testWidgets('a phone that draws late stays solid', (tester) async {
    List<Duration> window(int late) => [
      for (var i = 0; i < Translucency.window; i++) i < late ? _slow : _fast,
    ];

    // Late frames with nothing see-through on screen are not its doing.
    translucency.drawn([...window(60), ...window(60)]);
    expect(translucency.solid, isFalse);

    await _show(tester);
    translucency.drawn([...window(14), ...window(14)]);
    translucency.drawn([...window(15), ...window(0), ...window(15)]);
    expect(translucency.solid, isFalse);

    translucency.drawn(window(15));
    expect(translucency.solid, isTrue);
    translucency.drawn([...window(0), ...window(0)]);
    expect(translucency.solid, isTrue);
    await tester.pump();
    expect(find.byType(BackdropFilter), findsNothing);
  });

  testWidgets('an iPhone is asked for Reduce Transparency', (tester) async {
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      Translucency.channel,
      (call) async => call.method == 'reduced',
    );
    await translucency.read();
    expect(translucency.solid, isTrue);
  });

  test('nothing else blurs what is behind it', () {
    final others = [
      for (final file in Directory('lib').listSync(recursive: true))
        if (file is File && !file.path.endsWith('design/glass.dart'))
          if (file.readAsStringSync().contains('BackdropFilter')) file.path,
    ];
    expect(others, isEmpty);
  });
}
