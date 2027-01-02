import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/app/tab_shell.dart';
import 'package:garam_mobile/host/host_port.dart';
import 'package:garam_mobile/tasks/question_screen.dart';
import 'package:garam_mobile/tasks/task_screen.dart';
import 'package:garam_mobile/tasks/tasks_port.dart';

import '../demo/fake_cowork.dart';
import '../demo/fake_host.dart';
import '../demo/fake_lock.dart';
import '../demo/fake_session.dart';
import '../demo/fake_tasks.dart';
import 'pumped_app.dart';
import 'scripted_host.dart';

TaskSummary _task(
  String title,
  TaskStage stage, {
  bool inTurn = true,
  bool asks = false,
  int minutes = 0,
}) => TaskSummary(
  org: 'o',
  id: title,
  title: title,
  who: const TaskPerson('샘'),
  requester: const TaskPerson('이지민'),
  orgName: '세움',
  at: demoNow.subtract(Duration(minutes: minutes)),
  stage: stage,
  inTurn: inTurn,
  asks: asks,
);

TaskList _list(List<TaskSummary> open) =>
    TaskList(open: open, done: const [], openCount: open.length, doneCount: 0);

class _Unread extends FakeTasks {
  @override
  Stream<TaskList> watch({String? org}) => Stream.error(StateError('down'));
}

Future<void> _open(
  WidgetTester tester,
  TasksPort tasks, {
  HostHome home = const HostHome(),
}) async {
  usePhone(tester);
  await tester.pumpWidget(
    GaramApp(
      host: ScriptedHost(const [], home: home),
      lock: FakeLock(on: false),
      session: FakeSession(),
      cowork: FakeCowork(),
      tasks: tasks,
      startTab: AppTab.home,
      locale: const Locale('ko'),
      now: () => demoNow,
    ),
  );
  await tester.pump(const Duration(milliseconds: 300));
}

void main() {
  testWidgets("the person's tasks are in their turn, each by where it is", (
    tester,
  ) async {
    await _open(
      tester,
      FakeTasks(
        _list([
          _task('begun', TaskStage.doing),
          _task('outside', TaskStage.waiting),
          _task('given', TaskStage.yours),
          _task('not mine', TaskStage.doing, inTurn: false),
        ]),
      ),
    );
    Finder kind(String title, String said) => find.descendant(
      of: find.ancestor(of: find.text(title), matching: find.byType(InkWell)),
      matching: find.text(said),
    );
    expect(kind('begun', '진행 중'), findsOneWidget);
    expect(kind('outside', '기다리는 중'), findsOneWidget);
    expect(kind('given', '새 할 일'), findsOneWidget);
    expect(find.text('not mine'), findsNothing);
    // Nothing to answer is not said over what is listed.
    expect(find.text('답할 것이 없습니다.'), findsNothing);
  });

  testWidgets('with no task in the turn the screen says nothing waits', (
    tester,
  ) async {
    await _open(
      tester,
      FakeTasks(_list([_task('not mine', TaskStage.doing, inTurn: false)])),
    );
    expect(find.text('답할 것이 없습니다.'), findsOneWidget);
  });

  testWidgets('the newest stands first, among what a PC holds too', (
    tester,
  ) async {
    await _open(
      tester,
      FakeTasks(
        _list([
          _task('older', TaskStage.doing, minutes: 600),
          _task('newer', TaskStage.doing),
        ]),
      ),
      home: demoHome,
    );
    final newer = tester.getTopLeft(find.text('newer')).dy;
    final card = tester.getTopLeft(find.text('재시도 간격을 정해 주세요')).dy;
    expect(newer, lessThan(card));
    await tester.scrollUntilVisible(
      find.text('older'),
      200,
      scrollable: find.byType(Scrollable).first,
    );
    expect(find.text('older'), findsOneWidget);
  });

  testWidgets('a task that asks opens its question, another whole', (
    tester,
  ) async {
    await _open(
      tester,
      FakeTasks(
        _list([
          _task('asks', TaskStage.yours, asks: true),
          _task('plain', TaskStage.yours),
        ]),
      ),
    );
    await tester.tap(find.text('plain'));
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
    expect(find.byType(QuestionScreen), findsNothing);
    expect(find.byType(TaskScreen), findsOneWidget);
    Navigator.of(tester.element(find.byType(TaskScreen))).pop();
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
    await tester.tap(find.text('asks'));
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
    expect(find.byType(QuestionScreen), findsOneWidget);
  });

  testWidgets('tasks that cannot be read are said not to be', (tester) async {
    await _open(tester, _Unread());
    expect(find.text('garam에서 가져오지 못했습니다'), findsOneWidget);
    expect(find.text('답할 것이 없습니다.'), findsNothing);
  });
}
