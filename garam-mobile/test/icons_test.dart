import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/design/icons.dart';

/// How far apart the drawn pixels are looked at: eight to a unit of
/// Lucide's grid.
const double _side = 192;

/// The alpha of each pixel of [icon] as the app draws it.
Future<List<int>> _drawn(WidgetTester tester, LineIcon icon) async {
  await tester.pumpWidget(
    Center(
      child: RepaintBoundary(
        child: Line(icon, size: _side, color: const Color(0xff000000)),
      ),
    ),
  );
  final boundary = tester.renderObject<RenderRepaintBoundary>(
    find.byType(RepaintBoundary),
  );
  final bytes = await tester.runAsync(() async {
    final image = await boundary.toImage();
    final data = await image.toByteData(format: ui.ImageByteFormat.rawRgba);
    image.dispose();
    return data!.buffer.asUint8List();
  });
  return [for (var i = 3; i < bytes!.length; i += 4) bytes[i]];
}

void main() {
  testWidgets('every icon draws, inside its square', (tester) async {
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);

    for (final icon in LineIcon.values) {
      final alpha = await _drawn(tester, icon);
      expect(alpha.any((a) => a > 128), isTrue, reason: icon.lucide);
      // Lucide keeps a unit clear on every side of its grid.
      for (var at = 0; at < alpha.length; at++) {
        final x = at % _side.toInt(), y = at ~/ _side.toInt();
        if (x < 4 || y < 4 || x >= _side - 4 || y >= _side - 4) {
          expect(alpha[at], 0, reason: '${icon.lucide} at $x,$y');
        }
      }
    }
  });

  testWidgets('a stroke is two units wide, with round ends', (tester) async {
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    // Lucide's x: two lines from (6,6) and (18,6) to the far corners.
    final alpha = await _drawn(tester, LineIcon.close);
    int at(double x, double y) =>
        alpha[(y * 8).toInt() * _side.toInt() + (x * 8).toInt()];

    // Across the line from (6,6), 0.8 and 1.3 units from its middle.
    expect(at(9.57, 8.43), 255);
    expect(at(9.92, 8.08), 0);
    // 1.2 units from the end at (6,6): a square end reaches it and a
    // round one does not.
    expect(at(5.4, 5.4), 255);
    expect(at(4.8, 6), 0);
  });

  testWidgets('a dot Lucide fills is filled', (tester) async {
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final alpha = await _drawn(tester, LineIcon.key);

    // The centre of key-round's dot, of radius a half.
    expect(alpha[(7.5 * 8).toInt() * _side.toInt() + (16.5 * 8).toInt()], 255);
  });
}
