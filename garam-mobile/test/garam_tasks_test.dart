import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/tasks/garam_tasks.dart';
import 'package:garam_mobile/tasks/tasks_port.dart';

import 'fake_api.dart';

const _me = 'grn:root/iam/user/me';

Map<String, Object?> _task(
  String id, {
  String stage = 'doing',
  String status = 'open',
  String assignee = _me,
}) => {
  'org': 'seum',
  'orgName': '세움',
  'id': id,
  'title': '제목 $id',
  'stage': stage,
  'status': status,
  'assignee': {'id': assignee, 'name': '샘'},
  'requestedBy': {'id': 'x', 'name': '이지민'},
  'createdAt': '2027-01-01T05:00:00Z',
};

FakeApi _api() => FakeApi()..answer('GET /v1/me', {'grn': _me});

const TaskKey _key = (org: 'seum', id: 't');

Map<String, Object?> _question(String id, {bool yours = true}) => {
  'id': id,
  'by': {'name': '로아'},
  'at': '2027-01-01T05:00:00Z',
  'text': '옮길까요?',
  'yours': yours,
  'outside': false,
  'buttons': [
    {'label': '네', 'kind': 'primary'},
    {'label': '아니요', 'kind': 'default'},
  ],
};

void main() {
  test("the list says which are in the person's turn", () async {
    final api = _api()
      ..answer('GET /v1/me/tasks', {
        'tasks': [
          _task('a'),
          _task('review', status: 'review'),
          _task('ended', stage: 'done'),
          _task('theirs', assignee: 'x'),
        ],
        'counts': {'yours': 0, 'doing': 3, 'done': 4},
        'orgs': [
          {'org': 'old', 'name': '옮김 전', 'state': 'unavailable'},
        ],
      });
    final list = await GaramTasks(api.call).watch().first;
    expect(
      [
        for (final task in list.open)
          if (task.inTurn) task.id,
      ],
      ['a'],
    );
    expect((list.openCount, list.doneCount, list.moreDone), (4, 4, true));
    expect(list.gaps.notYet, ['옮김 전']);
    expect(
      api.asksOf('GET /v1/me/tasks'),
      hasLength(1),
      reason: 'done is not read until asked',
    );
  });

  test('one organization is asked for, and no row of another kept', () async {
    final api = _api()
      ..answer('GET /v1/me/tasks', {
        'tasks': [
          _task('a'),
          {..._task('b'), 'org': 'dami'},
        ],
        'counts': {'doing': 2},
      });
    final list = await GaramTasks(api.call).watch(org: 'seum').first;
    expect(list.open.map((task) => task.id), ['a']);
    expect(api.asksOf('GET /v1/me/tasks').single.queryParameters, {
      'org': 'seum',
    });
  });

  test('where all there was is being moved, that is said', () async {
    final api = _api()
      ..answer('GET /v1/me/tasks', {'reason': 'cowork.tasks_moving'}, 503);
    final list = await GaramTasks(api.call).watch().first;
    expect(list.gaps.allMoving, isTrue);
  });

  test('done tasks and later pages are read when asked for', () async {
    final api = _api()
      ..on['GET /v1/me/tasks'] = (path, _) => (
        200,
        {
          'tasks': [_task('${path.queryParameters}')],
          'counts': {'done': 40},
          if (path.queryParameters['pageToken'] == null) 'nextPageToken': '2',
        },
      );
    final tasks = GaramTasks(api.call);
    final lists = <TaskList>[];
    final watching = tasks.watch().listen(lists.add);
    addTearDown(watching.cancel);
    await pumpEventQueue();
    expect(api.asksOf('GET /v1/me/tasks'), hasLength(1));
    expect(lists.last.moreOpen, isTrue);
    await tasks.more(done: true);
    await pumpEventQueue();
    expect(lists.last.done, hasLength(1));
    expect(lists.last.open, hasLength(1));
    await tasks.more();
    await pumpEventQueue();
    expect(lists.last.open, hasLength(2));
    expect(lists.last.moreOpen, isFalse);
  });

  test('a server without tasks is not an empty list', () async {
    final list = await GaramTasks(_api().call).watch().first;
    expect(list.gaps.absent, isTrue);
  });

  test('a question is answered, then read again', () async {
    var answered = false;
    final api = _api();
    api.on['GET /v1/orgs/seum/tasks/t'] = (_, _) {
      return (200, {'orgName': '세움', 'questions': answered ? 0 : 1});
    };
    api.on['GET /v1/orgs/seum/tasks/t/questions'] = (_, _) {
      return (
        200,
        {
          'questions': [
            {
              ..._question('q'),
              if (answered)
                'answer': {
                  'label': '네',
                  'by': {'name': '샘'},
                  'at': '2027-01-01T06:00:00Z',
                },
            },
          ],
        },
      );
    };
    api.on['POST /v1/orgs/seum/tasks/t/questions/q/answer'] = (_, _) {
      answered = true;
      return (204, const {});
    };
    final tasks = GaramTasks(api.call);
    final seen = <TaskQuestion>[];
    final watching = tasks.question(_key).listen(seen.add);
    addTearDown(watching.cancel);
    await pumpEventQueue();
    expect(seen.last.text, '옮길까요?');
    expect(
      [for (final button in seen.last.buttons) button.kind],
      [ButtonKind.primary, ButtonKind.standard],
    );
    expect(seen.last.answered, isNull);
    await tasks.answer(_key, 'q', button: 0);
    await pumpEventQueue();
    expect(api.asked.where((a) => a.$1 == 'POST').single.$3, {'button': 0});
    expect(seen.last.answered?.said, '네');
  });

  test('an answer with no reply is unsure, and a refused one is not', () async {
    Future<void> answer(int status) {
      final api = _api()
        ..answer('POST /v1/orgs/seum/tasks/t/questions/q/answer', {}, status);
      return GaramTasks(api.call).answer(_key, 'q', words: '네');
    }

    await expectLater(answer(502), throwsA(isA<TaskUnsure>()));
    await expectLater(answer(409), throwsA(isA<TaskRefused>()));
    await expectLater(
      GaramTasks((_, _, [_]) => throw TimeoutException('x'))
          .answer(_key, 'q', words: '네'),
      throwsA(isA<TaskUnsure>()),
    );
  });

  test('a 404 on creating means no tasks there, unless it links', () async {
    Future<Object?> refused(List<String> links) async {
      try {
        await GaramTasks(_api().call).create(
          'seum',
          NewTask(id: 'i', title: 't', assignee: _me, links: links),
        );
      } on TaskRefused catch (refused) {
        return refused.notHere;
      }
      return null;
    }

    expect(await refused(const []), isTrue);
    expect(await refused(const ['grn:seum/iam/document/p']), isFalse);
  });

  test('a task is made with the body the contract takes', () async {
    final api = _api()..answer('POST /v1/orgs/seum/tasks', {}, 201);
    await GaramTasks(api.call).create(
      'seum',
      NewTask(
        id: 'i',
        title: '제목',
        assignee: _me,
        text: '갈까요?',
        due: DateTime(2027, 1, 5),
        buttons: const [
          TaskButton('네', kind: ButtonKind.primary),
          TaskButton('아니요'),
        ],
      ),
    );
    expect(api.asked.first.$3, {
      'id': 'i',
      'title': '제목',
      'assignee': _me,
      'ask': {
        'text': '갈까요?',
        'buttons': [
          {'label': '네', 'kind': 'primary'},
          {'label': '아니요', 'kind': 'default'},
        ],
      },
      'due': '2027-01-05',
    });
  });

  test('organizations and whom to give to are read', () async {
    final api = _api()
      ..answer('GET /v1/orgs/seum/members', {
        'items': [
          {'userGrn': _me, 'nickname': '샘'},
          {'userGrn': 'y', 'nickname': '쉼', 'suspendedAt': '2027-01-01'},
        ],
      })
      ..answer('GET /v1/orgs/seum/registered-bots', {
        'bots': [
          {'grn': 'b', 'name': '로아', 'state': 'active'},
          {'grn': 'c', 'name': '꺼짐', 'state': 'revoked'},
        ],
      })
      ..answer('GET /v1/orgs/seum/chat/bots', {
        'bots': [
          {'grn': 'd', 'name': '노바'},
          {'grn': 'b', 'name': '로아'},
        ],
      });
    Map<String, Object?> org(String slug, String name) => {
      'grn': 'grn:root/iam/organization/$slug',
      'name': name,
    };
    api.on['GET /v1/orgs'] = (path, _) {
      return path.queryParameters['pageToken'] == null
          ? (
              200,
              {
                'organizations': [org('seum', '세움')],
                'nextPageToken': '2',
              },
            )
          : (
              200,
              {
                'organizations': [org('han', '가빛')],
              },
            );
    };
    final tasks = GaramTasks(api.call);
    expect([for (final org in await tasks.orgs()) org.slug], ['han', 'seum']);
    final choices = await tasks.choices('seum');
    expect(
      [for (final who in choices.assignees) (who.ref, who.me)],
      [(_me, true), ('b', false), ('d', false)],
    );
    expect(choices.documents, isEmpty);

    api.on.remove('GET /v1/orgs/seum/chat/bots');
    expect(
      [for (final who in (await tasks.choices('seum')).assignees) who.ref],
      [_me, 'b'],
    );
  });
}
