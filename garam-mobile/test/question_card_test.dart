import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/design/icons.dart';
import 'package:garam_mobile/design/question_card.dart';
import 'package:garam_mobile/design/theme.dart';

Future<void> _show(
  WidgetTester tester,
  QuestionCard card, {
  double textScale = 1,
}) => tester.pumpWidget(
  MaterialApp(
    theme: garamTheme(Brightness.light),
    home: MediaQuery(
      data: MediaQueryData(textScaler: TextScaler.linear(textScale)),
      child: Scaffold(
        body: Align(
          alignment: Alignment.topLeft,
          child: SizedBox(width: 350, child: card),
        ),
      ),
    ),
  ),
);

Finder _line(LineIcon icon) =>
    find.byWidgetPredicate((w) => w is Line && w.icon == icon);

const _options = <CardOption>[
  (title: '2분 뒤', result: '대부분 성공해요', warns: false),
  (title: '30초 뒤', result: null, warns: false),
];

void main() {
  testWidgets('it stands as drawn', (tester) async {
    final picked = <int>[];
    await _show(
      tester,
      QuestionCard('언제 다시 할까요?', options: _options, onPick: picked.add),
    );
    // Inside the card: 20 and 22, and its edge of 1.
    final question = tester.getTopLeft(find.text('언제 다시 할까요?'));
    expect(question, const Offset(21, 23));
    // In an option, 17 in and 14 down.
    final option = find.ancestor(
      of: find.text('2분 뒤'),
      matching: find.byType(InkWell),
    );
    expect(tester.getTopLeft(option).dx, 21);
    expect(
      tester.getTopLeft(find.text('2분 뒤')) - tester.getTopLeft(option),
      const Offset(17, 14),
    );
    expect(tester.getSize(_line(LineIcon.chevronForward).first).width, 19);
    await tester.tap(find.text('대부분 성공해요'));
    expect(picked, [0]);
  });

  testWidgets('an answer on its way turns, and no other is taken', (
    tester,
  ) async {
    final picked = <int>[];
    await _show(
      tester,
      QuestionCard('q', options: _options, onPick: picked.add, sending: 1),
    );
    expect(find.byType(CircularProgressIndicator), findsOneWidget);
    expect(_line(LineIcon.chevronForward), findsOneWidget);
    await tester.tap(find.text('2분 뒤'));
    expect(picked, isEmpty);
  });

  testWidgets('answered, it keeps the question and the answer', (tester) async {
    await _show(
      tester,
      const QuestionCard('q', options: _options, said: '2분 뒤'),
    );
    expect(find.text('q'), findsOneWidget);
    expect(find.text('2분 뒤'), findsOneWidget);
    expect(find.text('30초 뒤'), findsNothing);
    expect(_line(LineIcon.check), findsOneWidget);
  });

  testWidgets('at the largest text the chevrons go', (tester) async {
    await _show(
      tester,
      const QuestionCard('q', options: _options),
      textScale: 2,
    );
    expect(_line(LineIcon.chevronForward), findsNothing);
  });
}
