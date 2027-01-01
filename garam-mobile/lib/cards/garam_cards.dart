/// A bot's cards read from and answered on garam's API.
library;

import '../api/garam_api.dart';
import 'cards_port.dart';

/// How far back one card is looked for, 50 to a page, the latest first.
const _pages = 5;

class GaramCards implements CardsPort {
  const GaramCards(this._call);

  final ApiCall _call;

  @override
  Future<ChatCard> read(String org, String bot, String card) async {
    try {
      String? token;
      for (var page = 0; page < _pages; page++) {
        final body = await ask(
          _call,
          'GET',
          apiPath(
            ['orgs', org, 'chat', 'cards'],
            {'with': bot, 'pageToken': ?token},
          ),
        );
        for (final one in objects(body['cards'])) {
          if (one['id'] == card) {
            return _card(one) ?? (throw const CardUnread());
          }
        }
        token = text(body['nextPageToken']);
        if (token == null) break;
      }
      throw const CardGone();
    } on ApiRefused catch (refused) {
      if (refused.status == 403 || refused.status == 404) {
        throw const CardGone();
      }
      throw const CardUnread();
    } on ApiUnanswered {
      throw const CardUnread();
    }
  }

  @override
  Future<void> answer(String org, ChatCard card, String pick) =>
      _answer(org, card, {'pick': pick});

  @override
  Future<void> say(String org, ChatCard card, String words) =>
      _answer(org, card, {'words': words});

  Future<void> _answer(
    String org,
    ChatCard card,
    Map<String, Object> taken,
  ) async {
    try {
      await ask(
        _call,
        'POST',
        apiPath(['orgs', org, 'chat', 'cards', card.id, 'answer']),
        {'revision': card.revision, 'action': 'accept', ...taken},
      );
    } on ApiRefused catch (refused) {
      throw CardUnanswered(changed: refused.reason == 'chat.card_changed');
    } on ApiUnanswered {
      throw const CardUnanswered(unsure: true);
    }
  }

  static ChatCard? _card(Map<String, Object?> one) {
    final id = text(one['id']);
    final revision = text(one['revision']);
    final at = time(one['askedAt']);
    if (id == null || revision == null || at == null) return null;
    final choices = [
      for (final choice in objects(one['choices']))
        if (text(choice['const']) case final value?)
          CardChoice(
            value,
            text(choice['title']) ?? '',
            note: text(choice['note']),
          ),
    ];
    return ChatCard(
      id: id,
      kind: CardKind.values.asNameMap()[one['kind']] ?? CardKind.unknown,
      message: text(one['message']) ?? '',
      revision: revision,
      state: CardState.values.asNameMap()[one['state']] ?? CardState.unknown,
      at: at,
      choices: choices,
      task: switch (one['task']) {
        {'id': final Object? task} => text(task),
        _ => null,
      },
      answered: _answered(one['answer'], choices),
      from: [
        for (final source in objects(one['contentFrom']))
          if (source['attribution'] case final Map<String, Object?> service)
            if (text(service['name']) case final name? when name.isNotEmpty)
              CardSource(name, url: _web(text(service['url']))),
      ],
    );
  }

  static Uri? _web(String? address) {
    final url = Uri.tryParse(address ?? '');
    return url != null && url.isScheme('https') && url.host.isNotEmpty
        ? url
        : null;
  }

  static CardAnswered? _answered(Object? answer, List<CardChoice> choices) {
    if (answer is! Map) return null;
    final at = time(answer['at']);
    if (at == null) return null;
    final picked = choices
        .where((choice) => choice.value == answer['pick'])
        .firstOrNull;
    return CardAnswered(
      at: at,
      said: text(answer['words']) ?? picked?.title,
      declined: answer['action'] == 'decline',
    );
  }
}
