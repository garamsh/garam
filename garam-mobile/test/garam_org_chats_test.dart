import 'dart:async';

import 'package:fake_async/fake_async.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/chat/garam_org_chats.dart';
import 'package:garam_mobile/chat/org_chats_port.dart';
import 'package:garam_mobile/host/host_port.dart';

import 'fake_api.dart';

const _bot = 'grn:acme/iam/bot/b1';
const _other = 'grn:globex/iam/bot/b2';
const _id = 'org:$_bot';
const _messages = '/v1/orgs/acme/chat/messages';

Map<String, Object?> _said(
  String id,
  String body, {
  String sender = _bot,
  String at = '2027-01-01T10:00:00Z',
  String? requestId,
}) => {
  'id': id,
  'sender': sender,
  'body': body,
  'sentAt': at,
  'requestId': ?requestId,
};

class _Server {
  final api = FakeApi();
  var session = 1;
  var front = true;
  var orgs = <String, String>{'acme': 'Acme'};
  var messages = [_said('m1', 'Hello')];
  String? older;

  late final chats = GaramOrgChats(
    api.call,
    orgs: () async => orgs,
    session: () => session,
    front: () => front,
  );

  _Server() {
    api.answer('GET /v1/orgs/acme/chat/bots', {
      'bots': [
        {'grn': _bot, 'name': 'Deploy'},
      ],
    });
    api.answer('GET /v1/me/chats', {
      'conversations': [
        {
          'org': 'acme',
          'with': _bot,
          'group': false,
          'last': _said('m1', 'Hello'),
          'works': <Object?>[],
        },
      ],
    });
    api.on['GET $_messages'] = (uri, _) =>
        (200, {'messages': messages, 'canPost': true, 'nextPageToken': ?older});
    api.answer('POST /v1/orgs/acme/chat/read', {}, 204);
  }

  int asked(String route) => api.asksOf(route).length;
}

/// Lets what was asked be answered.
void _settle(FakeAsync time) => time.elapse(const Duration(milliseconds: 10));

({List<Chat> seen, StreamSubscription<Chat> sub}) _open(
  _Server server,
  FakeAsync time,
) {
  final seen = <Chat>[];
  server.chats.watchChats().listen((_) {});
  _settle(time);
  final sub = server.chats.watchChat(_id).listen(seen.add);
  _settle(time);
  return (seen: seen, sub: sub);
}

OrgChatList _list(_Server server, FakeAsync time) {
  late OrgChatList list;
  final sub = server.chats.watchChats().listen((read) => list = read);
  _settle(time);
  sub.cancel();
  return list;
}

Iterable<String> _texts(Chat chat) => [
  for (final entry in chat.entries)
    switch (entry) {
      BotReply(:final text) || OwnerWords(:final text) => text,
      _ => '',
    },
];

void main() {
  group('the list', () {
    test('asks each organization for its own bots', () {
      fakeAsync((time) {
        final server = _Server()..orgs['globex'] = 'Globex';
        server.api.answer('GET /v1/orgs/globex/chat/bots', {
          'bots': [
            {'grn': _other, 'name': 'Books'},
            // Another organization's bot is none of this one's.
            {'grn': 'grn:acme/iam/bot/stray', 'name': 'Stray'},
          ],
        });

        final list = _list(server, time);

        expect(
          [for (final chat in list.chats) (chat.id, chat.botName)],
          [(_id, 'Deploy'), ('org:$_other', 'Books')],
        );
        expect(list.chats.first.space, isA<Organization>());
        expect(list.chats.first.latest.text, 'Hello');
        expect(list.chats.last.at, isNull);
        expect(
          {
            for (final uri in server.api.asksOf('GET /v1/me/chats'))
              uri.queryParameters['org'],
          },
          {'acme', 'globex'},
        );
      });
    });

    test('has no rows where there is no organization', () {
      fakeAsync((time) {
        final server = _Server()..orgs = {};

        final list = _list(server, time);

        expect(list.chats, isEmpty);
        expect(list.unread, isEmpty);
        expect(list.unreached, isFalse);
      });
    });

    test('drops a suspended organization and names one not read', () {
      fakeAsync((time) {
        final server = _Server()..orgs['globex'] = 'Globex';
        server.api.answer('GET /v1/orgs/globex/chat/bots', {}, 403);
        expect(_list(server, time).unread, isEmpty);

        server.api.on['GET /v1/orgs/globex/chat/bots'] = (_, _) =>
            throw TimeoutException('slow');
        final list = _list(server, time);

        expect(list.unread, ['Globex']);
        expect(list.chats.single.id, _id);
      });
    });

    test('keeps a bot the person is offered no more, closed', () {
      fakeAsync((time) {
        final server = _Server();
        server.api.answer('GET /v1/orgs/acme/chat/bots', {'bots': <Object?>[]});
        server.api.answer('GET /v1/me/chats', {
          'conversations': [
            {'org': 'acme', 'with': _bot, 'withName': 'Deploy'},
          ],
        });

        final list = _list(server, time);

        expect(list.chats.single.state, BotState.off);
        expect(_open(server, time).seen.last.note, ChatNote.notAllowed);
      });
    });
  });

  group('a chat', () {
    test('reads, follows and marks what the bot said', () {
      fakeAsync((time) {
        final server = _Server();
        final open = _open(server, time);

        expect(_texts(open.seen.last), ['Hello']);
        expect(server.asked('POST /v1/orgs/acme/chat/read'), 1);

        server.messages = [
          ...server.messages,
          _said('m2', 'Done', at: '2027-01-01T10:01:00Z'),
        ];
        time.elapse(const Duration(seconds: 2));

        expect(_texts(open.seen.last), ['Hello', 'Done']);
        expect(server.asked('POST /v1/orgs/acme/chat/read'), 2);
        open.sub.cancel();
        final asked = server.asked('GET $_messages');
        time.elapse(const Duration(minutes: 1));
        expect(server.asked('GET $_messages'), asked);
      });
    });

    test('reads and marks nothing while the app is behind', () {
      fakeAsync((time) {
        final server = _Server()..front = false;

        _open(server, time);
        time.elapse(const Duration(seconds: 10));

        expect(server.asked('GET $_messages'), 0);
        expect(server.asked('POST /v1/orgs/acme/chat/read'), 0);
      });
    });

    test('reads what came before', () {
      fakeAsync((time) {
        final server = _Server()..older = 'p1';
        server.api.on['GET $_messages'] = (uri, _) =>
            uri.queryParameters['pageToken'] == 'p1'
            ? (
                200,
                {
                  'messages': [_said('m0', 'Before')],
                },
              )
            : (200, {'messages': server.messages, 'nextPageToken': 'p1'});
        final open = _open(server, time);
        expect(open.seen.last.older, More.there);

        server.chats.loadOlder(_id);
        _settle(time);
        time.elapse(const Duration(seconds: 2));

        expect(_texts(open.seen.last), ['Before', 'Hello']);
        expect(open.seen.last.older, More.none);
      });
    });

    test('sends words once under one name, and again after a failure', () {
      fakeAsync((time) {
        final server = _Server();
        final names = <Object?>[];
        var status = 500;
        server.api.on['POST $_messages'] = (_, body) {
          final sent = body! as Map;
          names.add(sent['requestId']);
          expect(sent['to'], _bot);
          if (status == 201) {
            server.messages = [
              ...server.messages,
              _said('m2', 'Ship it', sender: 'grn:acme/iam/user/u'),
            ];
          }
          return (
            status,
            status == 201
                ? _said(
                    'm2',
                    'Ship it',
                    sender: 'grn:acme/iam/user/u',
                    requestId: sent['requestId'] as String,
                  )
                : <String, Object?>{},
          );
        };
        final open = _open(server, time);

        server.chats.send(_id, 'Ship it');
        _settle(time);
        final failed = open.seen.last.entries.last as OwnerWords;
        expect(failed.delivery, Delivery.notDelivered);

        status = 201;
        server.chats.sendAgain(_id, failed.id);
        _settle(time);

        expect(names, [failed.id, failed.id]);
        expect(_texts(open.seen.last), ['Hello', 'Ship it']);
        expect(
          (open.seen.last.entries.last as OwnerWords).delivery,
          Delivery.received,
        );
      });
    });

    test('shows words on their way over a slow answer', () {
      fakeAsync((time) {
        final server = _Server();
        final answer = Completer<(int, Map<String, Object?>)>();
        final chats = GaramOrgChats(
          (method, path, [body]) =>
              method == 'POST' && path.endsWith('messages')
              ? answer.future
              : server.api.call(method, path, body),
          orgs: () async => server.orgs,
          session: () => 1,
        );
        final seen = <Chat>[];
        chats.watchChats().listen((_) {});
        _settle(time);
        chats.watchChat(_id).listen(seen.add);
        _settle(time);

        chats.send(_id, 'Ship it');
        _settle(time);

        final words = seen.last.entries.last as OwnerWords;
        expect(words.delivery, Delivery.posting);
      });
    });

    test('says garam is not reached and keeps what was read', () {
      fakeAsync((time) {
        final server = _Server();
        final open = _open(server, time);

        server.api.on['GET $_messages'] = (_, _) =>
            throw TimeoutException('offline');
        time.elapse(const Duration(seconds: 2));

        expect(open.seen.last.note, ChatNote.unreached);
        expect(_texts(open.seen.last), ['Hello']);
      });
    });

    for (final (status, note) in [
      (401, ChatNote.refused),
      (403, ChatNote.refused),
      (404, ChatNote.gone),
    ]) {
      test('keeps nothing of a chat answered $status', () {
        fakeAsync((time) {
          final server = _Server();
          final open = _open(server, time);

          server.api.answer('GET $_messages', {}, status);
          time.elapse(const Duration(seconds: 2));

          expect(open.seen.last.note, note);
          expect(open.seen.last.entries, isEmpty);
        });
      });
    }

    test('drops what another session left', () {
      fakeAsync((time) {
        final server = _Server();
        server.api.answer('POST $_messages', {}, 500);
        final open = _open(server, time);
        server.chats.send(_id, 'Mine alone');
        _settle(time);

        server.session = 2;
        final before = open.seen.length;
        time.elapse(const Duration(seconds: 2));

        expect(
          open.seen.skip(before).expand(_texts),
          isNot(contains('Mine alone')),
        );
        // The next session reads the same bot, and none of the words.
        server.chats.refresh();
        _settle(time);
        final next = <Chat>[];
        server.chats.watchChat(_id).listen(next.add);
        _settle(time);
        expect(_texts(next.last), ['Hello']);
      });
    });

    test('says why the bot takes no turn', () {
      fakeAsync((time) {
        final server = _Server();
        server.api.answer('GET /v1/orgs/acme/chat/bots', {
          'bots': [
            {
              'grn': _bot,
              'name': 'Deploy',
              'availability': {'status': 'False', 'reason': 'Paused'},
            },
          ],
        });

        expect(_open(server, time).seen.last.note, ChatNote.botStopped);
      });
    });
  });

  group('work', () {
    Map<String, Object?> work(String message, String state) => {
      'message': message,
      'state': state,
      'startedAt': '2027-01-01T10:00:00Z',
      'stepCount': 1,
    };

    _Server working(String state) {
      final server = _Server()
        ..messages = [_said('m1', 'Ship it', sender: 'grn:acme/iam/user/u')];
      server.api.answer('GET /v1/orgs/acme/chat/works', {
        'works': [work('m0', 'waiting'), work('m1', state)],
      });
      return server;
    }

    test('stands under its message while the bot answers', () {
      fakeAsync((time) {
        final open = _open(working('running'), time);

        final chat = open.seen.last;
        final line = chat.entries.last as WorkLine;
        expect(chat.state, BotState.working);
        expect(
          (line.work, line.state, line.steps),
          ('m1', WorkState.running, 1),
        );
      });
    });

    test('is stopped, the one running before the one that waits', () {
      fakeAsync((time) {
        final server = working('running');
        server.api.answer('POST /v1/orgs/acme/chat/works/m1/stop', {}, 204);
        final open = _open(server, time);

        server.chats.stop(_id, 'm1');
        _settle(time);

        expect(server.asked('POST /v1/orgs/acme/chat/works/m1/stop'), 1);
        expect(server.asked('POST /v1/orgs/acme/chat/works/m0/stop'), 0);
        expect(open.seen.last.note, isNull);
      });
    });

    test('says where it could not be stopped', () {
      fakeAsync((time) {
        final server = working('running');
        server.api.answer('POST /v1/orgs/acme/chat/works/m1/stop', {}, 503);
        final open = _open(server, time);

        server.chats.stop(_id, 'm1');
        _settle(time);

        expect(open.seen.last.note, ChatNote.stopFailed);
      });
    });

    test('shows its steps until it ends', () {
      fakeAsync((time) {
        final server = working('running');
        var state = 'running';
        server.api.on['GET /v1/orgs/acme/chat/works/m1'] = (_, _) => (
          200,
          {
            'work': work('m1', state),
            'steps': [
              {
                'id': 's1',
                'state': 'done',
                'label': 'Read the log',
                'startedAt': '2027-01-01T10:00:00Z',
                'endedAt': '2027-01-01T10:00:03Z',
                'output': 'headtail',
                'outputCut': {'at': 4, 'bytes': 100},
              },
            ],
          },
        );
        final seen = <List<WorkStep>>[];
        server.chats.watchSteps(_id, 'm1').listen(seen.add);
        _settle(time);

        final step = seen.last.single;
        expect((step.title, step.state), ('Read the log', StepStatus.done));
        expect(step.output, 'head\n…\ntail');
        expect(step.outputCut, isFalse);
        expect(step.lasted, const Duration(seconds: 3));

        state = 'done';
        time.elapse(const Duration(seconds: 2));
        final asked = server.asked('GET /v1/orgs/acme/chat/works/m1');
        time.elapse(const Duration(minutes: 1));
        expect(server.asked('GET /v1/orgs/acme/chat/works/m1'), asked);
      });
    });
  });

  group('after the review', () {
    Map<String, Object?> running() => {
      'work': {'message': 'm1', 'state': 'running'},
      'steps': [
        {'id': 's1', 'state': 'running', 'title': 'Read the log'},
      ],
    };

    test('steps are read again once the lock opens', () {
      fakeAsync((time) {
        final server = _Server();
        server.api.answer('GET /v1/orgs/acme/chat/works/m1', running());
        final steps = server.chats.watchSteps(_id, 'm1');
        final first = steps.listen((_) {});
        _settle(time);
        first.cancel();
        _settle(time);
        final seen = <List<WorkStep>>[];
        final again = steps.listen(seen.add);
        _settle(time);
        expect(seen, isNotEmpty);
        again.cancel();
        final asked = server.asked('GET /v1/orgs/acme/chat/works/m1');
        time.elapse(const Duration(minutes: 1));
        expect(server.asked('GET /v1/orgs/acme/chat/works/m1'), asked);
      });
    });

    test('a passing refusal of the steps is asked again', () {
      fakeAsync((time) {
        final server = _Server();
        server.api.answer('GET /v1/orgs/acme/chat/works/m1', {}, 429);
        final seen = <List<WorkStep>>[];
        var failed = 0;
        final sub = server.chats
            .watchSteps(_id, 'm1')
            .listen(seen.add, onError: (Object _) => failed++);
        _settle(time);
        server.api.answer('GET /v1/orgs/acme/chat/works/m1', running());
        time.elapse(const Duration(seconds: 2));
        expect((failed, seen.single.length), (1, 1));
        sub.cancel();
      });
    });

    test('words garam refuses say why, and are not sent again', () {
      for (final (words, why) in [
        ('a' * (32 * 1024 + 1), WordsRefusal.tooLong),
        ('a\u0007b', WordsRefusal.control),
        ('plain', WordsRefusal.other),
      ]) {
        fakeAsync((time) {
          final server = _Server();
          server.api.answer('POST $_messages', {}, 400);
          final open = _open(server, time);

          server.chats.send(_id, words);
          _settle(time);

          final refused = open.seen.last.entries.last as OwnerWords;
          expect((refused.delivery, refused.refusal), (Delivery.refused, why));
          server.chats.sendAgain(_id, refused.id);
          _settle(time);
          expect(server.asked('POST $_messages'), 1);
          server.chats.takeBack(_id, refused.id);
          _settle(time);
          expect(_texts(open.seen.last), ['Hello']);
        });
      }
    });

    test('words are posted one after another', () {
      fakeAsync((time) {
        final server = _Server();
        final posted = <Object?>[];
        final answers = <Completer<void>>[];
        final chats = GaramOrgChats(
          (method, path, [body]) async {
            if (method == 'POST' && path.endsWith('/chat/messages')) {
              posted.add((body! as Map)['body']);
              final answer = Completer<void>();
              answers.add(answer);
              await answer.future;
            }
            return server.api.call(method, path, body);
          },
          orgs: () async => server.orgs,
          session: () => server.session,
        );

        chats.send(_id, 'one');
        chats.send(_id, 'two');
        _settle(time);
        expect(posted, ['one']);
        answers.first.complete();
        _settle(time);
        expect(posted, ['one', 'two']);
        // Words still waiting for those before them go with no other
        // session.
        chats.send(_id, 'three');
        server.session++;
        answers.last.complete();
        _settle(time);
        expect(posted, ['one', 'two']);
      });
    });
  });

  group('cards', () {
    test('stand under the message whose turn asked', () {
      fakeAsync((time) {
        final server = _Server()
          ..messages = [
            _said('m1', 'Ship it', sender: 'grn:acme/iam/user/u'),
            _said('m2', 'Asked'),
          ];
        server.api.answer('GET /v1/orgs/acme/chat/cards', {
          'cards': [
            {'id': 'c2', 'turn': 'm1', 'message': 'Now?', 'state': 'open'},
            {
              'id': 'c1',
              'turn': 'm1',
              'message': 'Where?',
              'state': 'answered',
            },
            {'id': 'c0', 'turn': 'gone', 'message': 'Old', 'state': 'open'},
          ],
        });

        final chat = _open(server, time).seen.last;

        expect(
          [
            for (final entry in chat.entries)
              switch (entry) {
                CardLine(:final card, :final waits) => '$card $waits',
                _ => entry.id,
              },
          ],
          ['m1', 'c1 false', 'c2 true', 'm2'],
        );
        final card = chat.entries[1] as CardLine;
        expect((card.org, card.bot), ('acme', _bot));
      });
    });
  });
}
