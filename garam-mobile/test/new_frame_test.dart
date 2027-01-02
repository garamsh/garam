import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/bottom_menu.dart';
import 'package:garam_mobile/design/glass.dart';

import 'pumped_app.dart';

Finder _inMenu(String words) =>
    find.descendant(of: find.byType(BottomMenu), matching: find.text(words));

void main() {
  testWidgets('the menu of today has three tabs and does not float', (
    tester,
  ) async {
    usePhone(tester);
    await pumpApp(tester);
    expect(_inMenu('홈'), findsOneWidget);
    expect(_inMenu('팀'), findsNothing);
    expect(find.byType(Glass), findsNothing);
  });

  testWidgets('the new frame floats a menu of four tabs', (tester) async {
    usePhone(tester);
    await pumpApp(tester, newFrame: true);
    var left = 0.0;
    for (final words in ['인박스', '채팅', '팀', 'Cowork']) {
      expect(_inMenu(words), findsOneWidget);
      expect(tester.getCenter(_inMenu(words)).dx, greaterThan(left));
      left = tester.getCenter(_inMenu(words)).dx;
    }
    final menu = tester.getRect(find.byType(Glass));
    final screen = tester.view.physicalSize / tester.view.devicePixelRatio;
    expect(menu.left, 22);
    expect(menu.width, screen.width - 44);
    expect(menu.height, 60);
    expect(screen.height - menu.bottom, greaterThanOrEqualTo(28));
    await tester.tap(_inMenu('팀'));
    await tester.pump(const Duration(milliseconds: 300));
    expect(tester.takeException(), isNull);
  });

  testWidgets('a list ends clear of the floating menu', (tester) async {
    usePhone(tester);
    await pumpApp(tester, newFrame: true);
    await tester.tap(_inMenu('채팅'));
    await tester.pump(const Duration(milliseconds: 300));
    final list = tester.widget<ListView>(find.byType(ListView).hitTestable());
    final menu = tester.getRect(find.byType(Glass));
    final screen = tester.view.physicalSize / tester.view.devicePixelRatio;
    expect(
      (list.padding! as EdgeInsets).bottom,
      greaterThanOrEqualTo(screen.height - menu.top),
    );
  });
}
