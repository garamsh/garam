import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/tasks/garam_tasks.dart';
import 'package:garam_mobile/tasks/tasks_port.dart';

import 'fake_api.dart';

const TaskKey _key = (org: 'seum', id: 't');
const _task = 'GET /v1/orgs/seum/tasks/t';
const _questions = 'GET /v1/orgs/seum/tasks/t/questions';
const _moves = 'POST /v1/orgs/seum/tasks/t/moves';
const _page = 'GET /v1/orgs/seum/cowork/pages';

Map<String, Object?> _body([Map<String, Object?> over = const {}]) => {
  'org': 'seum',
  'orgName': '세움',
  'id': 't',
  'version': 3,
  'title': '옮기기',
  'text': '글',
  'stage': 'doing',
  'status': 'doing',
  'assignee': {'id': 'a', 'name': '로아'},
  'requestedBy': {'id': 'r', 'name': '샘'},
  'last': {'id': 'm7'},
  'links': [],
  'questions': 0,
  'moves': ['finish'],
  'writes': false,
  'deletes': false,
  ...over,
};

Map<String, Object?> _question(
  String id, {
  bool yours = false,
  String? withdrawnAt,
}) => {
  'id': id,
  'by': {'name': '로아'},
  'at': '2027-01-01T05:00:00Z',
  'text': '질문 $id',
  'yours': yours,
  'outside': false,
  'buttons': [],
  'withdrawnAt': ?withdrawnAt,
};

FakeApi _api([Map<String, Object?> over = const {}]) => FakeApi()
  ..answer('GET /v1/me', {'grn': 'me'})
  ..answer(_task, _body(over))
  ..answer(_questions, {'questions': []});

Future<OpenTask> _open(FakeApi api) => GaramTasks(api.call).open(_key).first;

void main() {
  test('what may be done is what garam says may be', () async {
    final none = await _open(_api({'moves': []}));
    expect(none.steps, isEmpty);
    expect((none.assigns, none.writes, none.deletes), (false, false, false));
    final all = await _open(
      _api({
        'moves': ['take', 'progress', 'return', 'finish', 'reopen', 'assign'],
        'writes': true,
        'deletes': true,
      }),
    );
    expect(all.steps, {
      TaskStep.take,
      TaskStep.handBack,
      TaskStep.finish,
      TaskStep.reopen,
    });
    expect((all.assigns, all.writes, all.deletes), (true, true, true));
    expect((all.over, all.version), ('m7', 3));
  });

  test('a document that cannot be read is linked without a title, and '
      'what is no document is left out', () async {
    final api =
        _api({
            'links': [
              'grn:seum/iam/document/a',
              'grn:seum/iam/document/b#block',
              'grn:other/iam/document/c',
              'grn:seum/iam/task/d',
            ],
          })
          ..answer('$_page/a', {'title': '안내'})
          ..answer('$_page/b', {}, 403);
    final task = await _open(api);
    expect(
      [for (final each in task.documents) (each.link, each.title)],
      [
        ('grn:seum/iam/document/a', '안내'),
        ('grn:seum/iam/document/b#block', null),
      ],
    );
  });

  test('the question shown is the one to answer, or else the one '
      'answered, or else one taken back', () async {
    final yours = _api({'questions': 1, 'answered': _question('old')})
      ..answer(_questions, {
        'questions': [_question('old'), _question('new', yours: true)],
      });
    expect((await _open(yours)).question?.id, 'new');

    final answered = _api({'answered': _question('old')});
    expect((await _open(answered)).question?.id, 'old');
    expect(answered.asksOf(_questions), isEmpty);

    final taken = _api()
      ..answer(_questions, {
        'questions': [_question('gone', withdrawnAt: '2027-01-01T06:00:00Z')],
      });
    expect((await _open(taken)).question?.withdrawn, true);
    expect((await _open(_api())).question, null);
  });

  test('a task not there is told apart from one not read', () async {
    Future<Object?> failed(int status, [String? reason]) async {
      final api = _api()..answer(_task, {'reason': ?reason}, status);
      try {
        await _open(api);
      } on Exception catch (error) {
        return error.runtimeType;
      }
      return null;
    }

    expect(await failed(404), TaskGone);
    expect(await failed(403), TaskGone);
    expect(await failed(403, 'service.off'), TaskRefused);
    expect(await failed(500, 'x'), TaskRefused);
  });

  test('each change sends what it was made over', () async {
    final api = _api({'links': []})
      ..answer(_moves, _body())
      ..answer('PATCH /v1/orgs/seum/tasks/t', _body())
      ..answer('POST /v1/orgs/seum/tasks/t/links', _body())
      ..answer('DELETE /v1/orgs/seum/tasks/t/links', _body())
      ..answer('DELETE /v1/orgs/seum/tasks/t', {}, 204);
    final tasks = GaramTasks(api.call);
    final task = await tasks.open(_key).first;
    await tasks.step(task, TaskStep.handBack, note: '까닭');
    await tasks.step(task, TaskStep.finish);
    await tasks.assign(task, 'grn:seum/iam/user/jin');
    await tasks.setDue(task, DateTime(2027, 1, 4));
    await tasks.setDue(task, null);
    await tasks.link(task, 'grn:seum/iam/document/a', on: true);
    await tasks.link(task, 'grn:seum/iam/document/a', on: false);
    await tasks.delete(task);
    final sent = [
      for (final (method, path, body) in api.asked)
        if (method != 'GET') (method, path.toString(), body),
    ];
    expect(sent.map((each) => each.$3).toList(), [
      {'move': 'return', 'over': 'm7', 'note': '까닭'},
      {'move': 'finish', 'over': 'm7'},
      {'move': 'assign', 'over': 'm7', 'to': 'grn:seum/iam/user/jin'},
      {'version': 3, 'due': '2027-01-04'},
      {'version': 3, 'due': ''},
      {'link': 'grn:seum/iam/document/a', 'version': 3},
      null,
      null,
    ]);
    expect(Uri.parse(sent[6].$2).queryParameters, {
      'link': 'grn:seum/iam/document/a',
      'version': '3',
    });
    expect((sent[7].$1, sent[7].$2), ('DELETE', '/v1/orgs/seum/tasks/t'));
  });

  test('a task is read again after a change, refused or not, and not '
      'after it is deleted', () async {
    final api = _api()
      ..answer(_moves, {'reason': 'task.moved'}, 409)
      ..answer('DELETE /v1/orgs/seum/tasks/t', {}, 204);
    final tasks = GaramTasks(api.call);
    final seen = <OpenTask>[];
    final watching = tasks.open(_key).listen(seen.add);
    await pumpEventQueue();
    await expectLater(
      tasks.step(seen.single, TaskStep.finish),
      throwsA(isA<TaskRefused>().having((e) => e.changed, 'changed', true)),
    );
    await pumpEventQueue();
    expect(seen, hasLength(2));
    await tasks.delete(seen.last);
    await pumpEventQueue();
    expect(api.asksOf(_task), hasLength(2));
    await watching.cancel();
  });
}
