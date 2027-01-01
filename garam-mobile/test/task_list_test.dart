import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/app/tab_shell.dart';
import 'package:garam_mobile/design/bot_avatar.dart';
import 'package:garam_mobile/design/initial_avatar.dart';
import 'package:garam_mobile/tasks/org_filter.dart';
import 'package:garam_mobile/tasks/task_list_screen.dart';
import 'package:garam_mobile/tasks/tasks_port.dart';

import '../demo/fake_cowork.dart';
import '../demo/fake_host.dart';
import '../demo/fake_lock.dart';
import '../demo/fake_session.dart';
import '../demo/fake_tasks.dart';
import 'pumped_app.dart';

Future<void> _home(WidgetTester tester, {TasksPort? tasks}) async {
  await tester.pumpWidget(
    GaramApp(
      cowork: FakeCowork(),
      host: FakeHost(),
      lock: FakeLock(on: false),
      session: FakeSession(),
      tasks: tasks,
      startTab: AppTab.home,
      locale: const Locale('ko'),
      now: () => demoNow,
    ),
  );
  await tester.pump(const Duration(milliseconds: 300));
}

Future<void> _open(WidgetTester tester, {TaskList? list}) async {
  await _home(tester, tasks: FakeTasks(list));
  await tester.tap(find.byTooltip('태스크'));
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
}

void main() {
  testWidgets('a build with no tasks has no way to them', (tester) async {
    usePhone(tester);
    await _home(tester);
    expect(find.byTooltip('태스크'), findsNothing);
  });

  testWidgets('the header opens the tasks, open ones first', (tester) async {
    usePhone(tester);
    await _open(tester);
    expect(find.text('결제 재시도 간격 정하기'), findsOneWidget);
    expect(find.text('주간 보고 모으기'), findsNothing);
    await tester.tap(find.text('완료 24'));
    await tester.pump();
    expect(find.text('주간 보고 모으기'), findsOneWidget);
    expect(find.text('결제 재시도 간격 정하기'), findsNothing);
  });

  testWidgets('a task of a bot has its face and no state, of a person an '
      'initial', (tester) async {
    usePhone(tester);
    await _open(tester);
    final faces = tester.widgetList<BotAvatar>(
      find.descendant(
        of: find.byType(TaskListScreen),
        matching: find.byType(BotAvatar),
      ),
    );
    expect(faces, isNotEmpty);
    expect(faces.every((face) => face.state == null), isTrue);
    expect(find.byType(InitialAvatar), findsWidgets);
  });

  testWidgets('a row is read as one', (tester) async {
    usePhone(tester);
    final semantics = tester.ensureSemantics();
    await _open(tester);
    expect(
      find.bySemanticsLabel(RegExp(r'결제 재시도 간격 정하기\n14:31\n진\n내 차례')),
      findsOneWidget,
    );
    semantics.dispose();
  });

  testWidgets('a long list builds only the rows near the screen', (
    tester,
  ) async {
    usePhone(tester);
    await _open(
      tester,
      list: TaskList(
        openCount: 1000,
        doneCount: 0,
        done: const [],
        open: [
          for (var i = 0; i < 1000; i++)
            TaskSummary(
              org: 'o',
              id: '$i',
              title: 'task $i',
              who: const TaskPerson('a'),
              at: demoNow,
              stage: TaskStage.doing,
              requester: const TaskPerson('a'),
              orgName: 'o',
            ),
        ],
      ),
    );
    expect(tester.widgetList(find.byType(InitialAvatar)).length, lessThan(30));
    await tester.tap(find.text('완료 0'));
    await tester.pump();
    expect(find.text('태스크가 없습니다'), findsOneWidget);
  });

  testWidgets('the largest text fits', (tester) async {
    usePhone(tester, size: const Size(375, 667), textScale: 3.1);
    await tester.pumpWidget(
      appOn(
        TaskListScreen(
          tasks: FakeTasks(),
          now: () => demoNow,
          onOpen: (_) {},
          onNew: (_) {},
        ),
      ),
    );
    await tester.pump();
    expect(tester.takeException(), isNull);
  });

  testWidgets('a task is made only where there is an organization', (
    tester,
  ) async {
    Future<void> show(FakeTasks tasks) async {
      usePhone(tester);
      await tester.pumpWidget(
        appOn(
          TaskListScreen(
            key: ValueKey(tasks),
            tasks: tasks,
            now: () => demoNow,
            onOpen: (_) {},
            onNew: (_) {},
          ),
        ),
      );
      await tester.pump();
    }

    await show(FakeTasks()..organizations = const []);
    expect(find.byTooltip('새 태스크'), findsNothing);
    await show(FakeTasks());
    expect(find.byTooltip('새 태스크'), findsOneWidget);
  });

  testWidgets('one organization of two is looked at alone', (tester) async {
    usePhone(tester);
    final tasks = FakeTasks()
      ..organizations = const [
        TaskOrg(slug: 'dami', name: '다미'),
        TaskOrg(slug: demoMarker, name: '세움'),
      ];
    await _home(tester, tasks: tasks);
    await tester.tap(find.byTooltip('태스크'));
    await tester.pumpAndSettle();
    expect(find.text('결제 재시도 간격 정하기'), findsOneWidget);
    await tester.tap(
      find.descendant(of: find.byType(OrgChip), matching: find.byType(InkWell)),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(InkWell, '다미').last);
    await tester.pumpAndSettle();
    expect(find.text('결제 재시도 간격 정하기'), findsNothing);
  });
}
