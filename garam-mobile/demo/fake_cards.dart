import 'package:garam_mobile/cards/cards_port.dart';

import 'fake_host.dart';

/// The card of the approved drawing.
final demoCard = ChatCard(
  id: '$demoMarker card',
  kind: CardKind.choose,
  message: '늦어진 배송을 어떻게 알릴까요?',
  revision: '$demoMarker r1',
  state: CardState.open,
  at: DateTime(demoNow.year, demoNow.month, demoNow.day, 14, 12),
  choices: const [CardChoice('0', '문자로'), CardChoice('1', '메일로')],
);

class FakeCards implements CardsPort {
  FakeCards([ChatCard? card]) : card = card ?? demoCard;

  /// What [read] answers.
  ChatCard card;

  /// Thrown by the next read or answer, where set.
  Exception? unread, unanswered;

  /// Every answer sent, by what it took.
  final sent = <(String how, String what)>[];

  @override
  Future<ChatCard> read(String org, String bot, String id) async {
    if (unread case final failed?) {
      unread = null;
      throw failed;
    }
    return card;
  }

  @override
  Future<void> answer(String org, ChatCard asked, String pick) async => _send(
    'pick',
    pick,
    card.choices.firstWhere((choice) => choice.value == pick).title,
  );

  @override
  Future<void> say(String org, ChatCard asked, String words) async =>
      _send('words', words, words);

  void _send(String how, String what, String said) {
    if (unanswered case final failed?) {
      unanswered = null;
      throw failed;
    }
    sent.add((how, what));
    card = ChatCard(
      id: card.id,
      kind: card.kind,
      message: card.message,
      revision: card.revision,
      state: CardState.answered,
      at: card.at,
      choices: card.choices,
      answered: CardAnswered(said: said, at: demoNow),
      from: card.from,
    );
  }
}
