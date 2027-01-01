import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/cards/card_screen.dart';
import 'package:garam_mobile/cards/cards_port.dart';

import '../demo/fake_cards.dart';
import '../demo/fake_host.dart';
import 'pumped_app.dart';

/// Keeps an answer on its way until [answered] is completed.
class _Held extends FakeCards {
  _Held(super.card);

  final answered = Completer<void>();
  var asked = 0;

  @override
  Future<void> answer(String org, ChatCard card, String pick) {
    asked++;
    return answered.future;
  }
}

ChatCard _card({
  CardKind kind = CardKind.choose,
  CardState state = CardState.open,
  String? task,
  List<CardChoice>? choices,
  List<CardSource> from = const [],
}) => ChatCard(
  id: 'c',
  kind: kind,
  message: '어떻게 알릴까요?',
  revision: 'r',
  state: state,
  at: demoNow,
  task: task,
  choices: choices ?? demoCard.choices,
  from: from,
);

Future<FakeCards> _show(
  WidgetTester tester,
  ChatCard card, {
  FakeCards? cards,
  void Function(BuildContext, String)? onOpenTask,
  Future<bool> Function(Uri)? openUrl,
}) async {
  usePhone(tester);
  final port = cards ?? FakeCards(card);
  await tester.pumpWidget(
    appOn(
      CardScreen(
        cards: port,
        org: 'seum',
        orgName: '세움',
        bot: 'grn:seum/iam/bot/kai',
        card: card.id,
        name: '카이',
        now: () => demoNow,
        onOpenTask: onOpenTask,
        openUrl: openUrl ?? (_) async => true,
      ),
    ),
  );
  await tester.pumpAndSettle();
  return port;
}

Future<void> _press(WidgetTester tester, String words) async {
  await tester.tap(find.text(words));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('nothing is sent until a choice is pressed', (tester) async {
    final cards = await _show(tester, _card());
    expect(find.text('어떻게 알릴까요?'), findsOneWidget);
    expect(cards.sent, isEmpty);
    await _press(tester, '메일로');
    expect(cards.sent, [('pick', '1')]);
    // The card as it now is.
    expect(find.text('문자로'), findsNothing);
    expect(find.text('메일로'), findsOneWidget);
    expect(find.byType(TextField), findsNothing);
  });

  testWidgets('one press is one answer', (tester) async {
    final cards = _Held(_card());
    await _show(tester, cards.card, cards: cards);
    await tester.tap(find.text('메일로'));
    await tester.pump();
    await tester.tap(find.text('문자로'), warnIfMissed: false);
    await tester.pump();
    expect(cards.asked, 1);
    cards.answered.complete();
    await tester.pumpAndSettle();
  });

  testWidgets('the person\'s own words answer it', (tester) async {
    final cards = await _show(tester, _card());
    await tester.enterText(find.byType(TextField), '  전화로  ');
    await tester.testTextInput.receiveAction(TextInputAction.send);
    await tester.pumpAndSettle();
    expect(cards.sent, [('words', '전화로')]);
  });

  testWidgets('a long or third choice takes a line of its own', (tester) async {
    await _show(tester, _card());
    double top(String words) => tester.getTopLeft(find.text(words)).dy;
    expect(top('문자로'), top('메일로'));
    await tester.pumpWidget(const SizedBox());
    await _show(
      tester,
      _card(
        choices: const [
          CardChoice('0', '가', note: '덧붙인 말'),
          CardChoice('1', '나'),
          CardChoice('2', '다'),
        ],
      ),
    );
    expect(top('나'), greaterThan(top('가')));
    expect(find.text('덧붙인 말'), findsOneWidget);
  });

  testWidgets('what a phone cannot answer says where, with no button', (
    tester,
  ) async {
    for (final (card, words) in [
      (_card(kind: CardKind.contact), '데스크톱 앱에서 답해 주세요.'),
      (_card(kind: CardKind.send), '데스크톱 앱에서 답해 주세요.'),
      (_card(kind: CardKind.unknown), '답하려면 앱을 업데이트해 주세요.'),
      (_card(state: CardState.unknown), '답하려면 앱을 업데이트해 주세요.'),
      (_card(state: CardState.withdrawn), '질문을 거두었습니다'),
      (_card(task: 't1'), '태스크에서 답해 주세요.'),
    ]) {
      await tester.pumpWidget(const SizedBox());
      await _show(tester, card);
      expect(find.text(words), findsOneWidget);
      expect(find.text('문자로'), findsNothing);
      expect(find.byType(TextField), findsNothing);
    }
  });

  final sources = [
    CardSource('가', url: Uri.parse('https://a.example/terms')),
    const CardSource('나'),
  ];

  testWidgets('the sources are named in every state of a card', (tester) async {
    for (final card in [
      _card(from: sources),
      _card(from: sources, kind: CardKind.send),
      _card(from: sources, state: CardState.withdrawn),
    ]) {
      await tester.pumpWidget(const SizedBox());
      await _show(tester, card);
      for (final words in ['내용을 가져온 곳', '가', '나']) {
        expect(find.text(words), findsOneWidget);
      }
    }
    await tester.pumpWidget(const SizedBox());
    final cards = await _show(tester, _card(from: sources));
    await _press(tester, '문자로');
    expect(cards.card.state, CardState.answered);
    expect(find.text('내용을 가져온 곳'), findsOneWidget);
    await tester.pumpWidget(const SizedBox());
    await _show(tester, _card());
    expect(find.text('내용을 가져온 곳'), findsNothing);
  });

  testWidgets('a source opens only once asked, one with no address never', (
    tester,
  ) async {
    final opened = <Uri>[];
    await _show(
      tester,
      _card(from: sources),
      openUrl: (url) async {
        opened.add(url);
        return true;
      },
    );
    await _press(tester, '나');
    expect(find.text('https://a.example/terms'), findsNothing);
    await _press(tester, '가');
    expect(find.textContaining('a.example', findRichText: true), findsWidgets);
    expect(opened, isEmpty);
    await _press(tester, '열기');
    expect(opened, [Uri.parse('https://a.example/terms')]);
  });

  testWidgets('a task\'s card opens the task', (tester) async {
    String? opened;
    await _show(
      tester,
      _card(task: 't1'),
      onOpenTask: (_, task) => opened = task,
    );
    await _press(tester, '태스크 열기');
    expect(opened, 't1');
  });

  testWidgets('a changed question is read again and said', (tester) async {
    final cards = await _show(tester, _card());
    cards.unanswered = const CardUnanswered(changed: true);
    await tester.enterText(find.byType(TextField), '쓴 말');
    await _press(tester, '메일로');
    expect(find.text('질문이 바뀌었습니다. 다시 읽고 답해 주세요.'), findsOneWidget);
    expect(find.text('쓴 말'), findsOneWidget);
    expect(find.text('메일로'), findsOneWidget);
  });

  testWidgets('a card that is gone says so', (tester) async {
    await _show(
      tester,
      _card(),
      cards: FakeCards(_card())..unread = const CardGone(),
    );
    expect(find.text('이 질문은 더 볼 수 없습니다.'), findsOneWidget);
  });

  testWidgets('one not read is asked for again', (tester) async {
    await _show(
      tester,
      _card(),
      cards: FakeCards(_card())..unread = const CardUnread(),
    );
    await _press(tester, '다시 시도');
    expect(find.text('어떻게 알릴까요?'), findsOneWidget);
  });
}
