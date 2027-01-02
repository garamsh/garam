import 'dart:async';
import 'dart:ui';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/l10n/app_localizations.dart';
import 'package:garam_mobile/tasks/garam_tasks.dart';
import 'package:garam_mobile/tasks/task_start.dart';
import 'package:garam_mobile/tasks/tasks_port.dart';

import 'fake_api.dart';

const _me = 'grn:root/iam/user/me';
const TaskKey _key = (org: 'seum', id: 't');

Map<String, Object?> _task({Map<String, Object?>? start}) => {
  'org': 'seum',
  'id': 't',
  'title': '제목',
  'stage': 'delivered',
  'status': 'todo',
  'assignee': {'id': 'x', 'name': '로아'},
  'requestedBy': {'id': _me, 'name': '샘'},
  'createdAt': '2027-01-01T05:00:00Z',
  'moves': const [],
  'links': const [],
  'version': 1,
  'last': {'id': 'm', 'at': '2027-01-01T05:00:00Z'},
  'start': ?start,
};

FakeApi _api(Map<String, Object?>? start) => FakeApi()
  ..answer('GET /v1/me', {'grn': _me})
  ..answer('GET /v1/me/tasks', {
    'tasks': [_task(start: start)],
    'counts': {'yours': 0, 'doing': 1, 'done': 0},
    'orgs': const [],
  })
  ..answer('GET /v1/orgs/seum/tasks/t', _task(start: start))
  ..answer('GET /v1/orgs/seum/tasks/t/questions', {'questions': const []});

void main() {
  final words = lookupWords(const Locale('ko'));
  final now = DateTime(2027, 1, 2, 14, 41);
  (TaskStage, String)? said(TaskStage stage, TaskStart start) =>
      switch (startSays(stage, start, now, words)) {
        final said? => (said.mark, said.words),
        null => null,
      };

  test('a bot at work is counted in whole minutes', () {
    final since = now.subtract(const Duration(minutes: 12, seconds: 59));
    expect(said(TaskStage.delivered, TaskStart('running', since: since)), (
      TaskStage.doing,
      '작업 중, 12분',
    ));
    expect(said(TaskStage.doing, const TaskStart('running')), (
      TaskStage.doing,
      '작업 중',
    ));
  });

  test('one that waits says what holds it', () {
    String? of(String? reason, [DateTime? until]) => said(
      TaskStage.delivered,
      TaskStart('waiting', reason: reason, until: until),
    )?.$2;
    expect(of('starting'), '작업 공간 준비 중');
    expect(of('turn'), '차례를 기다리는 중');
    expect(of('away'), 'PC가 켜지면 시작');
    expect(of('limit', DateTime(2027, 1, 2, 16)), '한도, 16:00에 풀림');
    for (final reason in [null, 'limit', 'not_known_here']) {
      expect(of(reason), '시작을 기다리는 중');
    }
  });

  test('the stage stays where it says it all', () {
    const running = TaskStart('running');
    expect(said(TaskStage.yours, running), isNull);
    expect(said(TaskStage.done, running), isNull);
    for (final state in ['cut_off', 'set_aside', 'not_known_here']) {
      expect(said(TaskStage.doing, TaskStart(state)), isNull);
    }
    expect(said(TaskStage.doing, running), isNotNull);
  });

  test('a start is read of the list and of one task', () async {
    final api = _api({
      'state': 'waiting',
      'reason': 'limit',
      'until': '2027-01-02T07:00:00Z',
    });
    final tasks = GaramTasks(api.call);
    final starts = [
      (await tasks.watch().first).open.single.start,
      (await tasks.open(_key).first).start,
    ];
    for (final start in starts) {
      expect((start?.state, start?.reason), ('waiting', 'limit'));
      expect(start?.until, DateTime.utc(2027, 1, 2, 7).toLocal());
    }
  });

  testWidgets('what shows a start is read again while it does', (tester) async {
    for (final start in [
      {'state': 'running'},
      null,
    ]) {
      final api = _api(start);
      final tasks = GaramTasks(api.call);
      final listed = tasks.watch().listen((_) {});
      final opened = tasks.open(_key).listen((_) {});
      await tester.pump();
      int asks(String of) => api.asksOf(of).length;
      final before = (
        asks('GET /v1/me/tasks'),
        asks('GET /v1/orgs/seum/tasks/t'),
      );
      await tester.pump(const Duration(seconds: 15));
      final more = start == null ? 0 : 1;
      expect(
        (asks('GET /v1/me/tasks'), asks('GET /v1/orgs/seum/tasks/t')),
        (before.$1 + more, before.$2 + more),
      );
      // Not awaited: a cancel's future does not complete under the
      // test's clock.
      unawaited(listed.cancel());
      unawaited(opened.cancel());
      await tester.pump();
    }
  });
}
