import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/home/entry_row.dart';
import 'package:garam_mobile/host/host_port.dart';

import 'pumped_app.dart';

const _name = '박서연';

Future<void> _row(WidgetTester tester, double textScale) async {
  usePhone(tester, textScale: textScale);
  await tester.pumpWidget(
    appOn(
      Scaffold(
        body: HomeRow(
          face: null,
          title: '점검은 제가 갑니다',
          from: _name,
          space: const Organization('미르 스튜디오'),
          time: '14:05',
          kind: '확인해 주세요',
          onOpen: () {},
        ),
      ),
    ),
  );
  await tester.pump();
}

void main() {
  testWidgets('the sender is read whole in the largest text', (tester) async {
    await _row(tester, 3.12);
    final name = tester.renderObject<RenderBox>(find.text(_name));
    expect(
      name.size.width,
      greaterThanOrEqualTo(name.getMaxIntrinsicWidth(double.infinity)),
    );
    expect(
      tester.getBottomLeft(find.text(_name)).dy,
      lessThanOrEqualTo(tester.getTopLeft(find.text('미르 스튜디오')).dy),
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets('one line holds who, where and what in usual text', (
    tester,
  ) async {
    await _row(tester, 1);
    final middle = tester.getCenter(find.text(_name)).dy;
    expect(tester.getCenter(find.text('미르 스튜디오')).dy, middle);
    expect(tester.getCenter(find.text('확인해 주세요')).dy, closeTo(middle, 2));
  });
}
