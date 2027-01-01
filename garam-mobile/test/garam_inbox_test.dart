import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/api/garam_api.dart';
import 'package:garam_mobile/inbox/garam_inbox.dart';
import 'package:garam_mobile/inbox/inbox_port.dart';
import 'package:garam_mobile/inbox/inbox_sections.dart';

import 'fake_api.dart';

Map<String, Object?> _row(
  String id,
  Map<String, Object?> of, {
  String kind = 'task',
  Map<String, Object?> more = const {},
}) => {
  'id': id,
  'org': 'seum',
  'orgName': '세움',
  'at': '2027-01-01T05:00:00Z',
  'kind': kind,
  'link': 'grn:seum/iam/task/$id',
  'of': of,
  'turn': 'none',
  'reply': 'none',
  'preview': 'read',
  'title': '제목 $id',
  'read': false,
  'done': false,
  ...more,
};

Map<String, Object?> _page(List<Map<String, Object?>> rows, {String? next}) => {
  'rows': rows,
  'yours': 2,
  'unread': 1,
  'nextPageToken': ?next,
};

Future<InboxList> _first(GaramInbox inbox) => inbox.watch().first;

void main() {
  test('rows say what came, and an unknown one says nothing', () async {
    final api = FakeApi()
      ..answer(
        'GET /v1/me/inbox',
        _page([
          _row('a', {'type': 'move', 'move': 'return'}),
          _row('b', {'type': 'comment', 'mentioned': true, 'thread': 'c1'}),
          _row('c', {'type': 'request'}, kind: 'request'),
          _row('d', {'type': 'move', 'move': 'assign'}, kind: 'slack'),
          _row('e', {'type': 'dance'}),
          _row(
            'f',
            {'type': 'move', 'move': 'assign'},
            more: {'preview': 'hidden', 'turn': 'yours', 'outcome': {}},
          ),
        ]),
      );
    final list = await _first(GaramInbox(api.call));
    expect(
      [for (final row in list.rows) row.what],
      [
        InboxWhat.sentBack,
        InboxWhat.mention,
        InboxWhat.permission,
        InboxWhat.unknown,
        InboxWhat.unknown,
        InboxWhat.assign,
      ],
    );
    expect(list.rows.first.title, '제목 a');
    expect(
      [for (final row in list.rows.take(2)) row.commentThread],
      [null, 'c1'],
    );
    // A title is drawn only where it was read.
    expect(list.rows.last.title, '');
    final last = list.rows.last;
    expect((last.turn, last.settled, last.ended), (false, false, true));
    expect(list.yours, 2);
  });

  test('what ended unseen is news until read, and done is read', () async {
    final api = FakeApi()
      ..answer('GET /v1/me/inbox', {
        'rows': [
          for (final (id, read, done) in [
            ('unseen', false, false),
            ('seen', true, false),
            ('put', true, true),
          ])
            {
              'id': id,
              'at': '2027-01-01T01:00:00Z',
              'link': 'grn:seum/iam/task/$id',
              'of': {'type': 'question', 'id': id},
              'kind': 'question',
              'turn': 'yours',
              'read': read,
              'done': done,
              'outcome': <String, Object>{},
            },
        ],
        'yours': 0,
      })
      ..answer('POST /v1/me/inbox', {});
    final inbox = GaramInbox(api.call);
    final list = await _first(inbox);
    expect(
      [for (final row in list.rows) (row.id, row.turn, row.settled)],
      [('unseen', false, false), ('seen', false, true), ('put', false, true)],
    );
    final sections = sectionsOf(list.rows, const [], DateTime(2027));
    expect([for (final line in sections.news) line.head.id], ['unseen']);
    await inbox.finish(['unseen']);
    final (_, _, body) = api.asked.last;
    expect(body, {
      'ids': ['unseen'],
      'done': true,
      'read': true,
    });
  });

  test('a page is read when it is asked for, and no sooner', () async {
    final api = FakeApi()
      ..on['GET /v1/me/inbox'] = (path, _) {
        final from = int.parse(path.queryParameters['pageToken'] ?? '0');
        return (
          200,
          _page([
            _row('$from', {'type': 'move', 'move': 'assign'}),
          ], next: from < 2 ? '${from + 1}' : null),
        );
      };
    final inbox = GaramInbox(api.call);
    final lists = <InboxList>[];
    final watching = inbox.watch().listen(lists.add);
    addTearDown(watching.cancel);
    await pumpEventQueue();
    // The organizations' mail is read beside the pages.
    List<Uri> pages() => [...api.asksOf('GET /v1/me/inbox')];
    expect(pages(), hasLength(1));
    expect(pages().single.queryParameters, {'pageSize': '20'});
    expect((lists.last.rows.length, lists.last.more), (1, true));

    await inbox.more();
    await pumpEventQueue();
    expect(pages(), hasLength(3));
    expect((lists.last.rows.length, lists.last.pages), (2, 2));

    await inbox.more();
    await pumpEventQueue();
    expect((lists.last.rows.length, lists.last.more), (3, false));
    final read = pages().length;
    await inbox.more();
    await pumpEventQueue();
    expect(pages(), hasLength(read), reason: 'nothing is left');
  });

  test('a server without the route is not an empty Inbox', () async {
    final list = await _first(GaramInbox(FakeApi().call));
    expect(list.gaps.absent, isTrue);
  });

  test('an organization not moved or slow is named', () async {
    final api = FakeApi()
      ..answer('GET /v1/me/inbox', {
        ..._page(const []),
        'orgs': [
          {'org': 'a', 'name': '옮김 전', 'state': 'unavailable'},
          {'org': 'b', 'name': '느림', 'state': 'slow'},
          {'org': 'c', 'name': '읽음', 'state': 'read'},
        ],
      });
    final gaps = (await _first(GaramInbox(api.call))).gaps;
    expect(gaps.notYet, ['옮김 전']);
    expect(gaps.slow, ['느림']);
    expect(gaps.absent, isFalse);
  });

  test('a read that fails is an error, not an empty list', () async {
    final api = FakeApi()..answer('GET /v1/me/inbox', const {}, 500);
    await expectLater(
      GaramInbox(api.call).watch().first,
      throwsA(isA<ApiUnanswered>()),
    );
  });

  test('rows are marked read by their ids', () async {
    final api = FakeApi()..answer('POST /v1/me/inbox', const {}, 204);
    await GaramInbox(api.call).markRead(['a', 'b']);
    expect(api.asked.single.$3, {
      'ids': ['a', 'b'],
      'read': true,
    });
    await GaramInbox(api.call).markRead(const []);
    expect(api.asked, hasLength(1));
  });

  test('neither the log nor an error holds an id or a word', () async {
    final logs = keptLogs();
    Future<(int, Map<String, Object?>)> down(
      String method,
      String path, [
      Object? body,
    ]) async => throw HttpException('secret-id 비밀 제목 $path $body');
    await GaramInbox(down).markRead(['secret-id']);
    Object? thrown;
    try {
      await ask(down, 'GET', apiPath(['orgs', 'secret-id']));
    } on Exception catch (error) {
      thrown = error;
    }
    expect(logs, isNotEmpty);
    for (final said in [...logs, '$thrown']) {
      expect(said, isNot(contains('secret-id')));
      expect(said, isNot(contains('비밀')));
    }
    expect('${const ApiRefused(409, '비밀 제목')}', isNot(contains('비밀')));
  });

  test('rows are put off, away and marked unread, and read again', () async {
    final api = FakeApi()
      ..answer('GET /v1/me/inbox', _page([]))
      ..answer('POST /v1/me/inbox', {}, 204);
    final inbox = GaramInbox(api.call);
    await inbox.putOff(['a'], DateTime.utc(2027, 1, 2, 0));
    await inbox.putOff(['a'], null);
    await inbox.finish([for (var i = 0; i < 101; i++) '$i']);
    await inbox.markUnread(['a']);
    final marks = [
      for (final (method, _, body) in api.asked)
        if (method == 'POST') body! as Map<String, Object?>,
    ];
    expect(marks[0], {
      'ids': ['a'],
      'later': '2027-01-02T00:00:00.000Z',
    });
    expect(marks[1]['later'], '');
    // A hundred rows at a time.
    expect((marks[2]['ids'] as List).length, 100);
    expect(marks[3], {
      'ids': ['100'],
      'done': true,
      'read': true,
    });
    expect(marks[4]['read'], false);
  });

  test('a mark that did not go is told, and why where known', () async {
    final api = FakeApi()
      ..answer('POST /v1/me/inbox', {'reason': 'cowork.tasks_moving'}, 503);
    final inbox = GaramInbox(api.call);
    await expectLater(
      inbox.finish(['a']),
      throwsA(isA<InboxUnchanged>().having((e) => e.moving, 'moving', true)),
    );
  });

  test('one organization is asked for, and no row of another kept', () async {
    final api = FakeApi()
      ..answer(
        'GET /v1/me/inbox',
        _page([
          _row('a', {'type': 'move', 'move': 'assign'}),
          _row('b', {'type': 'move', 'move': 'assign'}, more: {'org': 'other'}),
        ]),
      );
    final list = await GaramInbox(api.call).watch(org: 'seum').first;
    expect(
      api.asksOf('GET /v1/me/inbox').single.queryParameters['org'],
      'seum',
    );
    expect([for (final row in list.rows) row.id], ['a']);
  });

  test('one being moved is told from one with no tasks yet', () async {
    final api = FakeApi()
      ..answer('GET /v1/me/inbox', {
        ..._page([]),
        'orgs': [
          {'org': 'seum', 'name': '세움', 'state': 'unavailable'},
          {'org': 'dami', 'name': '다미', 'state': 'unavailable'},
        ],
      })
      ..answer('GET /v1/orgs/seum/tasks', {
        'reason': 'cowork.tasks_moving',
      }, 503)
      ..answer('GET /v1/orgs/dami/tasks', {}, 404);
    final gaps = (await _first(GaramInbox(api.call))).gaps;
    expect(gaps.moving, ['세움']);
    expect(gaps.notYet, ['다미']);
  });

  test('where all there was is being moved, that is said', () async {
    final api = FakeApi()
      ..answer('GET /v1/me/inbox', {'reason': 'cowork.tasks_moving'}, 503);
    final list = await _first(GaramInbox(api.call));
    expect(list.gaps.allMoving, isTrue);
  });
}
