import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/cards/cards_port.dart';
import 'package:garam_mobile/cards/garam_cards.dart';

import 'fake_api.dart';

const _list = 'GET /v1/orgs/seum/chat/cards';
const _send = 'POST /v1/orgs/seum/chat/cards/c1/answer';
const _bot = 'grn:seum/iam/bot/kai';

Map<String, Object?> _card([Map<String, Object?> more = const {}]) => {
  'id': 'c1',
  'org': 'seum',
  'bot': _bot,
  'turn': 't',
  'kind': 'choose',
  'message': '어떻게 알릴까요?',
  'choices': [
    {'const': '0', 'title': '문자로', 'note': '바로 갑니다'},
    {'const': '1', 'title': '메일로'},
  ],
  'facts': <Object>[],
  'revision': 'r1',
  'state': 'open',
  'askedAt': '2027-01-01T05:12:00Z',
  ...more,
};

Future<ChatCard> _read(FakeApi api) =>
    GaramCards(api.call).read('seum', _bot, 'c1');

void main() {
  test('a card is looked for in the bot\'s chat, page by page', () async {
    final api = FakeApi()
      ..on[_list] = (path, _) => path.queryParameters['pageToken'] == null
          ? (
              200,
              {
                'cards': [
                  _card({'id': 'other'}),
                ],
                'nextPageToken': '2',
              },
            )
          : (
              200,
              {
                'cards': [_card()],
              },
            );
    final card = await _read(api);
    expect(api.asksOf(_list).first.queryParameters['with'], _bot);
    expect((card.kind, card.state), (CardKind.choose, CardState.open));
    expect(
      [for (final c in card.choices) (c.value, c.title, c.note)],
      [('0', '문자로', '바로 갑니다'), ('1', '메일로', null)],
    );
  });

  test('a card names its sources and leads only to https', () async {
    final api = FakeApi()
      ..answer(_list, {
        'cards': [
          _card({
            'contentFrom': [
              for (final (name, url) in [
                ('가', 'https://a.example/terms'),
                ('나', 'http://b.example'),
                ('다', 'javascript:alert(1)'),
              ])
                {
                  'connection': name,
                  'attribution': {'name': name, 'url': url, 'mark': 'm'},
                },
            ],
          }),
        ],
      });
    final card = await _read(api);
    expect(
      [for (final s in card.from) (s.name, s.url?.toString())],
      [('가', 'https://a.example/terms'), ('나', null), ('다', null)],
    );
  });

  test('a kind or a state not known is said to be unknown', () async {
    final api = FakeApi()
      ..answer(_list, {
        'cards': [
          _card({'kind': 'dance', 'state': 'melted'}),
        ],
      });
    final card = await _read(api);
    expect((card.kind, card.state), (CardKind.unknown, CardState.unknown));
  });

  test('an answered card says what was taken', () async {
    final api = FakeApi()
      ..answer(_list, {
        'cards': [
          _card({
            'state': 'answered',
            'task': {'id': 't1', 'question': 'q'},
            'answer': {
              'action': 'accept',
              'pick': '1',
              'by': 'g',
              'at': '2027-01-01T05:20:00Z',
            },
          }),
        ],
      });
    final card = await _read(api);
    expect((card.answered?.said, card.task), ('메일로', 't1'));
  });

  test('a card that is not there is gone, and one not read is not', () async {
    for (final (status, body, thrown) in [
      (200, {'cards': <Object>[]}, isA<CardGone>()),
      (404, <String, Object?>{}, isA<CardGone>()),
      (403, <String, Object?>{}, isA<CardGone>()),
      (503, <String, Object?>{'reason': 'key'}, isA<CardUnread>()),
    ]) {
      final api = FakeApi()..answer(_list, body, status);
      await expectLater(_read(api), throwsA(thrown));
    }
  });

  test('an answer names the card that was read and what was taken', () async {
    final api = FakeApi()
      ..answer(_list, {
        'cards': [_card()],
      })
      ..answer(_send, {'card': _card()});
    final cards = GaramCards(api.call);
    final card = await _read(api);
    await cards.answer('seum', card, '1');
    await cards.say('seum', card, '전화로');
    expect(
      [
        for (final (method, _, body) in api.asked)
          if (method == 'POST') body,
      ],
      [
        {'revision': 'r1', 'action': 'accept', 'pick': '1'},
        {'revision': 'r1', 'action': 'accept', 'words': '전화로'},
      ],
    );
  });

  test('an answer that did not go says how', () async {
    final card = await _read(
      FakeApi()..answer(_list, {
        'cards': [_card()],
      }),
    );
    for (final (reason, changed) in [
      ('chat.card_changed', true),
      ('chat.answered', false),
    ]) {
      final api = FakeApi()..answer(_send, {'reason': reason}, 409);
      await expectLater(
        GaramCards(api.call).answer('seum', card, '1'),
        throwsA(
          isA<CardUnanswered>()
              .having((e) => e.changed, 'changed', changed)
              .having((e) => e.unsure, 'unsure', false),
        ),
      );
    }
    await expectLater(
      GaramCards((_, _, [_]) => throw const SocketException('down'))
          .answer('seum', card, '1'),
      throwsA(isA<CardUnanswered>().having((e) => e.unsure, 'unsure', true)),
    );
  });
}
