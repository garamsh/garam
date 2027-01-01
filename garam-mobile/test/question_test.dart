import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/app/tab_shell.dart';
import 'package:garam_mobile/design/theme.dart';
import 'package:garam_mobile/host/host_port.dart' show Personal;
import 'package:garam_mobile/tasks/question_screen.dart';
import 'package:garam_mobile/tasks/task_screen.dart';
import 'package:garam_mobile/tasks/tasks_port.dart';

import '../demo/fake_cowork.dart';
import '../demo/fake_host.dart';
import '../demo/fake_lock.dart';
import '../demo/fake_session.dart';
import '../demo/fake_tasks.dart';
import 'pumped_app.dart';

const _title = '결제 재시도 간격 정하기';

Future<void> _open(WidgetTester tester, FakeTasks tasks) async {
  await tester.pumpWidget(
    GaramApp(
      host: FakeHost(),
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
  unawaited(
    Navigator.of(tester.element(find.byType(TabShell))).push(
      MaterialPageRoute<void>(
        builder: (_) => QuestionScreen(
          tasks: tasks,
          task: (org: 'seum', id: _title),
          now: () => demoNow,
        ),
      ),
    ),
  );
  await _settle(tester);
}

/// A working bot's spinner never settles, so time is pumped.
Future<void> _settle(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
}

void main() {
  testWidgets('a task with a question opens it', (tester) async {
    usePhone(tester);
    await _open(tester, FakeTasks());
    expect(find.text('재시도 간격을 2분으로 할까요?'), findsOneWidget);
    expect(find.text('세움 개발팀'), findsOneWidget);
    expect(find.text('결제 실패 기록'), findsOneWidget);
    expect(find.text('다르게 답하기'), findsOneWidget);
  });

  testWidgets('a task row opens the task whole, question or not', (
    tester,
  ) async {
    usePhone(tester);
    await _open(tester, FakeTasks());
    Navigator.of(tester.element(find.byType(QuestionScreen))).pop();
    await _settle(tester);
    await tester.tap(find.byTooltip('태스크'));
    await _settle(tester);
    for (final title in [_title, '결제 화면 문구 고치기']) {
      await tester.tap(find.text(title));
      await _settle(tester);
      expect(find.byType(TaskScreen), findsOneWidget, reason: title);
      expect(find.byType(QuestionScreen), findsNothing, reason: title);
      Navigator.of(tester.element(find.byType(TaskScreen))).pop();
      await _settle(tester);
    }
  });

  testWidgets('a button answers with its place', (tester) async {
    usePhone(tester);
    final tasks = FakeTasks();
    await _open(tester, tasks);
    await tester.tap(find.text('30초로'));
    await _settle(tester);
    expect(tasks.answers.single.$3, 1);
    expect(tasks.answers.single.$4, isNull);
    expect(find.text('샘, 14:33'), findsOneWidget);
    expect(find.text('다르게 답하기'), findsNothing);
    expect(find.text('2분으로'), findsNothing);
  });

  testWidgets('words are sent from the box, trimmed, and only if any', (
    tester,
  ) async {
    usePhone(tester);
    final tasks = FakeTasks();
    await _open(tester, tasks);
    await tester.enterText(find.byType(TextField), '   ');
    await tester.testTextInput.receiveAction(TextInputAction.send);
    await _settle(tester);
    expect(tasks.answers, isEmpty);
    await tester.enterText(find.byType(TextField), '  1분으로 해 주세요 ');
    await tester.testTextInput.receiveAction(TextInputAction.send);
    await _settle(tester);
    expect(tasks.answers.single.$3, isNull);
    expect(tasks.answers.single.$4, '1분으로 해 주세요');
  });

  testWidgets('an answer that is not kept says so and keeps the words', (
    tester,
  ) async {
    usePhone(tester);
    final tasks = FakeTasks()..refuses = StateError('down');
    await _open(tester, tasks);
    await tester.enterText(find.byType(TextField), '1분');
    await tester.testTextInput.receiveAction(TextInputAction.send);
    await _settle(tester);
    expect(tester.takeException(), isStateError);
    expect(find.text('답하지 못했습니다. 다시 눌러 주세요.'), findsOneWidget);
    expect(find.text('1분'), findsOneWidget);
    await tester.tap(find.text('2분으로'));
    await _settle(tester);
    expect(tasks.answers.single.$3, 0);
  });

  testWidgets('an answer from elsewhere takes the buttons away', (
    tester,
  ) async {
    usePhone(tester);
    final tasks = FakeTasks();
    await _open(tester, tasks);
    tasks.replace(answeredDemoQuestion('2분으로', by: '이지민'));
    await _settle(tester);
    expect(find.text('이지민, 14:33'), findsOneWidget);
    expect(find.text('30초로'), findsNothing);
    expect(find.byType(TextField), findsNothing);
  });

  testWidgets('one that is not the reader\'s to answer offers nothing', (
    tester,
  ) async {
    usePhone(tester);
    final tasks = FakeTasks();
    await _open(tester, tasks);
    tasks.replace(
      TaskQuestion(
        id: 'another',
        by: const TaskPerson('a'),
        space: const Personal(),
        at: demoNow,
        text: 'q',
        buttons: const [TaskButton('b')],
      ),
    );
    await _settle(tester);
    expect(find.text('b'), findsNothing);
    expect(find.byType(TextField), findsNothing);
  });

  testWidgets('a button is drawn by its kind, with its note under', (
    tester,
  ) async {
    usePhone(tester);
    final tasks = FakeTasks();
    await _open(tester, tasks);
    tasks.replace(
      TaskQuestion(
        id: 'kinds',
        by: const TaskPerson('a'),
        space: const Personal(),
        at: demoNow,
        text: 'q',
        yours: true,
        buttons: const [
          TaskButton('keep'),
          TaskButton('drop', kind: ButtonKind.danger, note: 'for good'),
        ],
      ),
    );
    await _settle(tester);
    expect(find.text('drop · for good'), findsOneWidget);
    final palette = paletteOf(tester.element(find.text('drop')));
    expect(tester.widget<Text>(find.text('drop')).style?.color, palette.danger);
    expect(
      tester.widget<Text>(find.text('keep')).style?.color,
      palette.foreground,
    );
  });

  testWidgets('one taken back says so', (tester) async {
    usePhone(tester);
    final tasks = FakeTasks();
    await _open(tester, tasks);
    tasks.replace(
      TaskQuestion(
        id: 'gone',
        by: const TaskPerson('a'),
        space: const Personal(),
        at: demoNow,
        text: 'q',
        withdrawn: true,
      ),
    );
    await _settle(tester);
    expect(find.text('질문을 거두었습니다'), findsOneWidget);
    expect(find.byType(TextField), findsNothing);
  });

  testWidgets('a task being moved is said, on reading and answering', (
    tester,
  ) async {
    usePhone(tester);
    final tasks = FakeTasks()..unread = const TaskRefused(moving: true);
    await _open(tester, tasks);
    expect(find.text('태스크를 옮기는 중이니 잠시 뒤 다시 열어 주세요.'), findsOneWidget);
    await tester.tap(find.text('다시 시도'));
    await _settle(tester);
    tasks.refuses = const TaskRefused(moving: true);
    await tester.tap(find.text('2분으로'));
    await _settle(tester);
    expect(find.text('태스크를 옮기는 중이니 잠시 뒤 다시 해 주세요.'), findsOneWidget);
  });

  testWidgets('one that cannot be read is asked for again', (tester) async {
    usePhone(tester);
    final tasks = FakeTasks()..unread = StateError('down');
    await _open(tester, tasks);
    expect(find.text('질문을 읽지 못했습니다.'), findsOneWidget);
    await tester.tap(find.text('다시 시도'));
    await _settle(tester);
    expect(find.text('질문을 읽지 못했습니다.'), findsNothing);
    expect(find.text('재시도 간격을 2분으로 할까요?'), findsOneWidget);
  });

  testWidgets('words from outside are said to be in it', (tester) async {
    usePhone(tester);
    final tasks = FakeTasks();
    await _open(tester, tasks);
    const said = '조직 밖의 말이 섞여 있습니다';
    expect(find.text(said), findsNothing);
    // Not said means it may be.
    tasks.replace(
      TaskQuestion(
        id: 'out',
        by: const TaskPerson('a'),
        space: const Personal(),
        at: demoNow,
        text: 'q',
      ),
    );
    await _settle(tester);
    expect(find.text(said), findsOneWidget);
  });

  testWidgets('the largest text fits', (tester) async {
    usePhone(tester, size: const Size(375, 667), textScale: 3.1);
    await tester.pumpWidget(
      appOn(
        QuestionScreen(
          tasks: FakeTasks(),
          task: (org: 'o', id: 'a'),
          now: () => demoNow,
        ),
      ),
    );
    await tester.pump();
    expect(tester.takeException(), isNull);
  });
}
