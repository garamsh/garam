import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/comments/comments_port.dart';
import 'package:garam_mobile/comments/garam_comments.dart';
import 'package:garam_mobile/cowork/cowork_port.dart';

import 'fake_api.dart';

const _page = CommentPlace(org: 'seum', orgName: '세움', id: 'p', comment: 'c2');
const _task = CommentPlace(
  org: 'seum',
  orgName: '세움',
  id: 't',
  comment: 'c2',
  task: true,
);
const _pageRoute = 'GET /v1/orgs/seum/cowork/pages/p';
const _comments = '/v1/orgs/seum/cowork/nodes/p/comments';
const _taskComments = '/v1/orgs/seum/tasks/t/comments';

Map<String, Object?> _said(String id, [Map<String, Object?> more = const {}]) =>
    {
      'id': id,
      'thread': 'c1',
      'name': '이지민',
      'bot': false,
      'at': '2027-01-01T05:00:00Z',
      'body': '말 $id',
      ...more,
    };

/// A page the reader may [role], with one conversation of two.
FakeApi _api({String role = 'comment', List<Map<String, Object?>>? all}) {
  final said = all ?? [_said('c1'), _said('c2')];
  return FakeApi()
    ..answer(_pageRoute, {
      'title': '행사',
      'access': {'role': role, 'own': false},
    })
    ..on['GET $_comments'] = (path, _) => (200, {'comments': said});
}

Future<CoworkWhy> _refusal(Future<CommentTalk> read) async {
  try {
    await read;
  } on CoworkRefused catch (refused) {
    return refused.why;
  }
  fail('it was read');
}

void main() {
  test('the conversation of the linked comment is found and read', () async {
    final api = _api();
    final talk = await GaramComments(api.call).read(_page);
    expect(talk.title, '행사');
    expect([for (final said in talk.said) said.body], ['말 c1', '말 c2']);
    expect((talk.thread, talk.mayReply), ('c1', true));
    expect(api.asksOf('GET $_comments').last.queryParameters, {'thread': 'c1'});
  });

  test('a row that names its conversation is read by it alone', () async {
    final api = _api();
    await GaramComments(api.call).read(
      const CommentPlace(
        org: 'seum',
        orgName: '세움',
        id: 'p',
        comment: 'c2',
        thread: 'c1',
      ),
    );
    expect(api.asksOf('GET $_comments').single.query, 'thread=c1');
  });

  test('only rights to comment leave a box to reply in', () async {
    for (final (role, may) in [
      ('view', false),
      ('comment', true),
      ('edit', true),
      ('manage', true),
    ]) {
      final talk = await GaramComments(_api(role: role).call).read(_page);
      expect(talk.mayReply, may, reason: role);
    }
  });

  test('a resolved conversation takes no reply', () async {
    final talk = await GaramComments(
      _api(
        all: [
          _said('c1', {'resolved': {}}),
          _said('c2'),
        ],
      ).call,
    ).read(_page);
    expect((talk.mayReply, talk.resolved), (false, true));
  });

  test('a deleted comment is gone, and an old one is said to be', () async {
    for (final all in [
      [_said('c1')],
      [
        _said('c1'),
        _said('c2', {'deleted': true}),
      ],
    ]) {
      final talk = await GaramComments(_api(all: all).call).read(_page);
      expect((talk.none, talk.title), (NoComment.gone, '행사'));
      expect((talk.said.isEmpty, talk.mayReply), (true, false));
    }
    final full = [for (var i = 0; i < pageLatest; i++) _said('x$i')];
    final talk = await GaramComments(_api(all: full).call).read(_page);
    expect(talk.none, NoComment.older);
  });

  test('a page that is gone or closed is refused by why', () async {
    for (final (status, body, why) in [
      (404, const <String, Object?>{}, CoworkWhy.gone),
      (403, const <String, Object?>{}, CoworkWhy.gone),
      (403, const {'reason': 'service.off'}, CoworkWhy.off),
      (400, const <String, Object?>{}, CoworkWhy.failed),
      (502, const <String, Object?>{}, CoworkWhy.offline),
      (200, const {'trashedAt': '2027-01-01T00:00:00Z'}, CoworkWhy.gone),
    ]) {
      final api = _api()..answer(_pageRoute, body, status);
      expect(
        await _refusal(GaramComments(api.call).read(_page)),
        why,
        reason: '$status $body',
      );
    }
  });

  test('a task is read through all of its pages', () async {
    Map<String, Object?> on(String id) => {
      ..._said(id),
      'by': {'id': 'g', 'name': '박서연', 'bot': false},
    };
    final api = FakeApi()
      ..answer('GET /v1/me', {'grn': 'me'})
      ..on['GET $_taskComments'] = (path, _) =>
          path.queryParameters['pageToken'] == null
          ? (
              200,
              {
                'comments': [on('c1')],
                'nextPageToken': 'n',
              },
            )
          : (
              200,
              {
                'comments': [on('c2')],
              },
            );
    final talk = await GaramComments(api.call).read(_task);
    expect([for (final said in talk.said) said.name], ['박서연', '박서연']);
    expect(talk.mayReply, true);
  });

  // ADR-0481 decision 17: what does not say is read as outside words.
  const marks = [
    <String, Object?>{},
    {'outside': true},
    {'outside': false},
  ];

  test('a task comment that does not say is of outside words', () async {
    final all = [
      for (final (index, mark) in marks.indexed)
        {
          ..._said('c$index', mark),
          'by': {'id': 'g', 'name': '박서연', 'bot': false},
        },
    ];
    final api = FakeApi()
      ..answer('GET /v1/me', {'grn': 'me'})
      ..answer('GET $_taskComments', {'comments': all});
    final talk = await GaramComments(api.call).read(_task);
    expect([for (final said in talk.said) said.outside], [true, true, false]);
  });

  test('a page comment that does not say is of outside words', () async {
    final all = [
      for (final (index, mark) in marks.indexed) _said('c$index', mark),
    ];
    final talk = await GaramComments(_api(all: all).call).read(_page);
    expect([for (final said in talk.said) said.outside], [true, true, false]);
  });

  test('a reply is sent once, by what its place takes', () async {
    final api = FakeApi()
      ..answer('POST $_comments', {}, 201)
      ..answer('POST $_taskComments', {}, 201);
    final comments = GaramComments(api.call);
    const talk = CommentTalk(thread: 'c1');
    await comments.reply(_page, talk, '네', id: 'i');
    await comments.reply(_task, talk, '네', id: 'i');
    expect(
      [for (final (_, _, body) in api.asked) body],
      [
        {'body': '네', 'thread': 'c1'},
        {'id': 'i', 'body': '네'},
      ],
    );
  });

  test('no answer is unsure and a refusal is not, neither again', () async {
    var sent = 0;
    Future<(int, Map<String, Object?>)> lost(
      String method,
      String path, [
      Object? body,
    ]) async {
      sent++;
      throw const SocketException('lost');
    }

    final logs = keptLogs();
    await expectLater(
      GaramComments(lost).reply(_page, const CommentTalk(), '비밀', id: 'i'),
      throwsA(isA<ReplyUnsure>()),
    );
    expect(sent, 1);
    final api = FakeApi()..answer('POST $_comments', {}, 409);
    await expectLater(
      GaramComments(api.call).reply(_page, const CommentTalk(), '비밀', id: 'i'),
      throwsA(isA<ReplyRefused>()),
    );
    expect(logs.join(), isNot(contains('비밀')));
  });

  test('whom a comment calls takes the bots on a cluster once', () async {
    final api = FakeApi()
      ..answer('GET /v1/me', {'grn': 'me'})
      ..answer('GET /v1/orgs/seum/members', {
        'items': [
          {'userGrn': 'y', 'nickname': '쉼'},
        ],
      })
      ..answer('GET /v1/orgs/seum/registered-bots', {
        'bots': [
          {'grn': 'b', 'name': '로아', 'state': 'active'},
        ],
      })
      ..answer('GET /v1/orgs/seum/chat/bots', {
        'bots': [
          {'grn': 'd', 'name': '노바'},
          {'grn': 'b', 'name': '로아'},
        ],
      });
    Future<List<String>> called() async => [
      for (final who in await GaramComments(api.call).mentionable(_task))
        who.ref,
    ];
    expect(await called(), ['y', 'b', 'd']);

    api.answer('GET /v1/orgs/seum/chat/bots', {}, 403);
    expect(await called(), ['y', 'b']);
  });
}
