import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/app/tab_shell.dart';
import 'package:garam_mobile/host/host_port.dart';
import 'package:garam_mobile/inbox/garam_inbox.dart';
import 'package:garam_mobile/inbox/inbox_port.dart';
import 'package:garam_mobile/tasks/garam_tasks.dart';
import 'package:garam_mobile/tasks/question_screen.dart';
import 'package:garam_mobile/tasks/tasks_port.dart';

import '../demo/fake_cowork.dart';
import '../demo/fake_host.dart';
import '../demo/fake_inbox.dart';
import '../demo/fake_lock.dart';
import '../demo/fake_session.dart';
import '../demo/fake_tasks.dart';
import 'fake_api.dart';
import 'pumped_app.dart';
import 'scripted_host.dart';

class _Refreshed extends FakeInbox {
  _Refreshed(super.list);

  int refreshes = 0;

  @override
  Future<void> refresh() async => refreshes++;
}

Future<void> _open(
  WidgetTester tester,
  InboxPort inbox, {
  TasksPort? tasks,
  HostHome home = const HostHome(),
}) async {
  usePhone(tester);
  await tester.pumpWidget(
    GaramApp(
      host: ScriptedHost(const [], home: home),
      lock: FakeLock(on: false),
      session: FakeSession(),
      cowork: FakeCowork(),
      tasks: tasks ?? FakeTasks(),
      inbox: inbox,
      startTab: AppTab.home,
      locale: const Locale('ko'),
      now: () => demoNow,
    ),
  );
  await tester.pump(const Duration(milliseconds: 300));
  await tester.pump(const Duration(milliseconds: 300));
}

InboxRow _row(String title, InboxWhat what, {String kind = 'task'}) => InboxRow(
  id: title,
  link: 'grn:o/iam/$kind/$title',
  at: demoNow,
  what: what,
  title: title,
);

void main() {
  testWidgets('a server without the Inbox keeps the rest of Home', (
    tester,
  ) async {
    final api = FakeApi()
      ..answer('GET /v1/me', {'grn': 'me'})
      ..answer('GET /v1/me/tasks', {
        'tasks': [
          {
            'org': 'o',
            'id': 't',
            'title': '남은 할 일',
            // No requester: garam may leave out who asked.
            'stage': 'yours',
            'assignee': {'id': 'me', 'name': '샘'},
            'createdAt': '2027-01-01T05:00:00Z',
          },
        ],
        'counts': {'yours': 1},
      });
    await _open(tester, GaramInbox(api.call), tasks: GaramTasks(api.call));
    expect(api.asksOf('GET /v1/me/inbox'), isNotEmpty);
    expect(find.text('남은 할 일'), findsOneWidget);
    expect(find.text('이 조직에는 아직 없습니다'), findsOneWidget);
    expect(find.text('답할 것이 없습니다.'), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('an Inbox that cannot be read says so over the rest', (
    tester,
  ) async {
    final api = FakeApi()..answer('GET /v1/me/inbox', const {}, 500);
    await _open(tester, GaramInbox(api.call));
    expect(find.textContaining('garam'), findsOneWidget);
    expect(find.text('답할 것이 없습니다.'), findsNothing);
  });

  testWidgets('news is counted, and an unknown row cannot be pressed', (
    tester,
  ) async {
    final inbox = FakeInbox(
      InboxList(
        rows: [_row('모르는 줄', InboxWhat.unknown), _row('언급', InboxWhat.mention)],
      ),
    );
    await _open(tester, inbox);
    expect(find.text('소식'), findsOneWidget);
    expect(find.text('2'), findsOneWidget);
    expect(find.text('모르는 줄'), findsOneWidget);
    await tester.tap(find.text('모르는 줄'));
    await tester.pump(const Duration(milliseconds: 500));
    expect(inbox.marked, isEmpty);
    expect(find.byType(QuestionScreen), findsNothing);
  });

  testWidgets('opening a line marks it read and shows its question', (
    tester,
  ) async {
    final inbox = FakeInbox(
      InboxList(rows: [_row('묻는 줄', InboxWhat.ask)], yours: 0),
    );
    await _open(tester, inbox);
    await tester.tap(find.text('묻는 줄'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));
    expect(inbox.marked, ['묻는 줄']);
    expect(find.byType(QuestionScreen), findsOneWidget);
  });

  testWidgets('an ended request with no screen is read by pressing it', (
    tester,
  ) async {
    final inbox = _Refreshed(
      InboxList(
        rows: [
          InboxRow(
            id: '끝난 요청',
            link: 'grn:o/iam/permission/p',
            at: demoNow,
            what: InboxWhat.permission,
            title: '끝난 요청',
            ended: true,
          ),
        ],
      ),
    );
    await _open(tester, inbox);
    final before = inbox.refreshes;
    await tester.tap(find.text('끝난 요청'));
    await tester.pump(const Duration(milliseconds: 500));
    expect(inbox.marked, ['끝난 요청']);
    expect(inbox.refreshes, before + 1, reason: 'it leaves the news');
  });

  testWidgets('news not all read is not counted', (tester) async {
    await _open(
      tester,
      FakeInbox(InboxList(rows: [_row('언급', InboxWhat.mention)], more: true)),
    );
    expect(find.text('소식'), findsOneWidget);
    expect(find.text('1'), findsNothing);
  });

  testWidgets('the next page is read once the end is in sight', (tester) async {
    final api = FakeApi()
      ..on['GET /v1/me/inbox'] = (path, _) => (
        200,
        {
          'rows': [
            {
              'id': '${path.queryParameters['pageToken']}',
              'at': '2027-01-01T05:00:00Z',
              'kind': 'task',
              'link':
                  'grn:o/iam/task/${path.queryParameters['pageToken'] ?? 'a'}',
              'of': {'type': 'move', 'move': 'finish'},
              'preview': 'read',
              'title': path.queryParameters['pageToken'] == null
                  ? '첫 쪽'
                  : '둘째 쪽',
            },
          ],
          'yours': 0,
          if (path.queryParameters['pageToken'] == null) 'nextPageToken': '2',
        },
      );
    await _open(tester, GaramInbox(api.call));
    await tester.pump(const Duration(milliseconds: 300));
    expect(find.text('둘째 쪽'), findsOneWidget);
    expect(find.text('2'), findsOneWidget);
  });
}
