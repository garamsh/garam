import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/tasks/new_task_screen.dart';
import 'package:garam_mobile/tasks/tasks_port.dart';

import '../demo/fake_host.dart';
import '../demo/fake_tasks.dart';
import 'pumped_app.dart';

const _other = TaskOrg(slug: 'other', name: '한빛');

Future<void> _show(
  WidgetTester tester,
  FakeTasks tasks, {
  List<TaskOrg>? orgs,
  Size size = const Size(390, 844),
  double textScale = 1,
}) async {
  usePhone(tester, size: size, textScale: textScale);
  await tester.pumpWidget(
    appOn(
      NewTaskScreen(
        tasks: tasks,
        orgs: orgs ?? tasks.organizations,
        now: () => demoNow,
      ),
    ),
  );
  await tester.pumpAndSettle();
}

Finder _titleField() => find.widgetWithText(TextField, '태스크 제목');
Finder _textField() => find.widgetWithText(TextField, '내용');

bool _canMake(WidgetTester tester) =>
    tester.widget<FilledButton>(find.byType(FilledButton)).enabled;

Future<void> _tap(WidgetTester tester, Finder finder) async {
  await tester.ensureVisible(finder);
  await tester.pumpAndSettle();
  await tester.tap(finder);
  await tester.pumpAndSettle();
}

Future<void> _addButton(WidgetTester tester, String label) async {
  await _tap(tester, find.text('답변 버튼'));
  await tester.enterText(find.widgetWithText(TextField, '버튼 글'), label);
  await tester.pump();
  await _tap(tester, find.text('더하기'));
}

Future<void> _assign(WidgetTester tester, String from, String to) async {
  await _tap(tester, find.text(from).last);
  await _tap(tester, find.text(to).last);
}

void main() {
  testWidgets('a title is all that has to be written', (tester) async {
    final tasks = FakeTasks();
    await _show(tester, tasks);
    expect(_canMake(tester), isFalse);
    await tester.enterText(_titleField(), '  ');
    await tester.pump();
    expect(_canMake(tester), isFalse);
    await tester.enterText(_titleField(), '휴무 안내 쓰기');
    await tester.pump();
    await _tap(tester, find.text('만들기'));

    final (org, task) = tasks.made.single;
    expect(org, demoMarker);
    expect(task.title, '휴무 안내 쓰기');
    expect(task.assignee, '$demoMarker me');
    expect(task.text, isEmpty);
    expect(task.due, isNull);
    expect(task.links, isEmpty);
    expect(task.buttons, isEmpty);
    expect(
      task.id,
      matches(
        r'^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-'
        r'[0-9a-f]{12}$',
      ),
    );
  });

  testWidgets('what is chosen is sent, and can be taken off', (tester) async {
    final tasks = FakeTasks();
    await _show(tester, tasks);
    await tester.enterText(_titleField(), '휴무 안내 쓰기');
    await tester.enterText(_textField(), '이대로 쓸까요?');
    await _assign(tester, '샘', '로아');
    await _tap(tester, find.text('기한'));
    expect(find.text('2026년 12월'), findsOneWidget);
    await _tap(tester, find.byTooltip('다음 달'));
    await _tap(tester, find.bySemanticsLabel('2027년 1월 4일'));
    expect(find.text('1월 4일'), findsOneWidget);
    await _tap(tester, find.text('문서'));
    await _tap(tester, find.text('휴무 일정'));
    await _tap(tester, find.text('문서'));
    await _tap(tester, find.text('결제 실패 기록'));
    await _tap(tester, find.bySemanticsLabel('결제 실패 기록 빼기'));
    await _addButton(tester, '이대로 써요');
    await _addButton(tester, '고쳐 주세요');
    await _tap(tester, find.text('만들기'));

    final task = tasks.made.single.$2;
    expect(task.assignee, '$demoMarker loa');
    expect(task.due, DateTime(2027, 1, 4));
    expect(task.links, ['$demoMarker holidays']);
    expect(task.text, '이대로 쓸까요?');
    expect([for (final b in task.buttons) b.label], ['이대로 써요', '고쳐 주세요']);
  });

  testWidgets('a due day is taken off', (tester) async {
    final tasks = FakeTasks();
    await _show(tester, tasks);
    await tester.enterText(_titleField(), '가');
    await _tap(tester, find.text('기한'));
    await _tap(tester, find.bySemanticsLabel('2026년 12월 31일'));
    await _tap(tester, find.bySemanticsLabel('12월 31일 빼기'));
    await _tap(tester, find.text('만들기'));
    expect(tasks.made.single.$2.due, isNull);
  });

  testWidgets('a question goes to another, with words', (tester) async {
    final tasks = FakeTasks();
    await _show(tester, tasks);
    await tester.enterText(_titleField(), '가');
    await _addButton(tester, '네');
    await _tap(tester, find.text('만들기'));
    expect(find.text('질문은 다른 사람에게 보냅니다.'), findsOneWidget);
    await _assign(tester, '샘', '로아');
    expect(find.text('질문은 다른 사람에게 보냅니다.'), findsNothing);
    await _tap(tester, find.text('만들기'));
    expect(find.text('질문을 적어 주세요.'), findsOneWidget);
    await tester.enterText(_textField(), '가' * 201);
    await _tap(tester, find.text('만들기'));
    expect(find.text('질문이 너무 깁니다.'), findsOneWidget);
    expect(tasks.made, isEmpty);
    await tester.enterText(_textField(), '가' * 200);
    await _tap(tester, find.text('만들기'));
    expect(tasks.made, hasLength(1));
  });

  testWidgets('what is too long is not sent', (tester) async {
    final tasks = FakeTasks();
    await _show(tester, tasks);
    await tester.enterText(_titleField(), '가' * 101);
    await tester.pump();
    await _tap(tester, find.text('만들기'));
    expect(find.text('제목이 너무 깁니다.'), findsOneWidget);
    await tester.enterText(_titleField(), '가' * 100);
    await tester.enterText(_textField(), '가' * 8001);
    await tester.pump();
    await _tap(tester, find.text('만들기'));
    expect(find.text('내용이 너무 깁니다.'), findsOneWidget);
    expect(tasks.made, isEmpty);
    await tester.enterText(_textField(), '가' * 8000);
    await tester.pump();
    await _tap(tester, find.text('만들기'));
    expect(tasks.made, hasLength(1));
  });

  testWidgets('a button says something new, and six are the most', (
    tester,
  ) async {
    await _show(tester, FakeTasks());
    await _addButton(tester, '1');
    await _tap(tester, find.text('답변 버튼'));
    final field = find.widgetWithText(TextField, '버튼 글');
    await tester.enterText(field, '1');
    await tester.pump();
    expect(find.text('같은 글의 버튼이 있습니다.'), findsOneWidget);
    await tester.enterText(field, '가' * 41);
    await tester.pump();
    expect(find.text('버튼 글이 너무 깁니다.'), findsOneWidget);
    await _tap(tester, find.text('더하기'));
    expect(field, findsOneWidget);
    await tester.enterText(field, '2');
    await tester.pump();
    await _tap(tester, find.text('더하기'));
    for (final label in ['3', '4', '5', '6']) {
      await _addButton(tester, label);
    }
    expect(find.text('답변 버튼'), findsNothing);
  });

  testWidgets('a lost answer is asked for again with the same id', (
    tester,
  ) async {
    final tasks = FakeTasks()..unmade = const TaskUnsure();
    await _show(tester, tasks);
    await tester.enterText(_titleField(), '가');
    await tester.pump();
    await _tap(tester, find.text('만들기'));
    expect(find.textContaining('이미 만들어졌을 수'), findsOneWidget);
    await _tap(tester, find.text('만들기'));
    expect(tasks.made[0].$2.id, tasks.made[1].$2.id);
  });

  testWidgets('a task being moved is not made, and why is said', (
    tester,
  ) async {
    final tasks = FakeTasks()..unmade = const TaskRefused(moving: true);
    await _show(tester, tasks);
    await tester.enterText(_titleField(), '가');
    await tester.pump();
    await _tap(tester, find.text('만들기'));
    expect(find.text('태스크를 옮기는 중이니 잠시 뒤 다시 해 주세요.'), findsOneWidget);
  });

  testWidgets('a changed task is another request', (tester) async {
    final tasks = FakeTasks()..unmade = StateError('no');
    await _show(tester, tasks);
    await tester.enterText(_titleField(), '가');
    await tester.pump();
    await _tap(tester, find.text('만들기'));
    expect(tester.takeException(), isStateError);
    expect(find.text('만들지 못했습니다.'), findsOneWidget);
    await tester.enterText(_titleField(), '나');
    await tester.pump();
    await _tap(tester, find.text('만들기'));
    expect(tasks.made[0].$2.id, isNot(tasks.made[1].$2.id));
  });

  testWidgets('another organization starts who and what over', (tester) async {
    final tasks = FakeTasks()
      ..organizations = const [TaskOrg(slug: demoMarker, name: '세움'), _other];
    await _show(tester, tasks);
    await tester.enterText(_titleField(), '가');
    await _assign(tester, '샘', '로아');
    await _tap(tester, find.text('문서'));
    await _tap(tester, find.text('휴무 일정'));
    await _tap(tester, find.text('세움'));
    await _tap(tester, find.text('한빛'));
    await _tap(tester, find.text('만들기'));
    final (org, task) = tasks.made.single;
    expect(org, 'other');
    expect(task.assignee, '$demoMarker me');
    expect(task.links, isEmpty);
  });

  testWidgets('people are found by name', (tester) async {
    await _show(tester, FakeTasks());
    await _tap(tester, find.text('샘').last);
    await tester.enterText(find.widgetWithText(TextField, '찾기'), '로');
    await tester.pump();
    expect(find.text('로아'), findsOneWidget);
    expect(find.text('이지민'), findsNothing);
    await tester.enterText(find.widgetWithText(TextField, '찾기'), '없');
    await tester.pump();
    expect(find.text('찾는 사람이 없습니다'), findsOneWidget);
  });

  testWidgets('choices that cannot be read are asked for again', (
    tester,
  ) async {
    final tasks = FakeTasks()..unchosen = StateError('no');
    await _show(tester, tasks);
    await tester.enterText(_titleField(), '가');
    await tester.pump();
    expect(find.text('담당과 문서를 읽지 못했습니다.'), findsOneWidget);
    expect(_canMake(tester), isFalse);
    await _tap(tester, find.text('다시 시도'));
    expect(find.text('담당과 문서를 읽지 못했습니다.'), findsNothing);
    expect(_canMake(tester), isTrue);
  });

  testWidgets('the largest text fits', (tester) async {
    await _show(
      tester,
      FakeTasks(),
      size: const Size(375, 667),
      textScale: 3.1,
    );
    await tester.enterText(_titleField(), '휴무 안내 쓰기');
    await _addButton(tester, '고쳐 주세요');
    await _tap(tester, find.text('기한'));
    expect(tester.takeException(), isNull);
    await tester.tapAt(const Offset(10, 10));
    await tester.pumpAndSettle();
    await _tap(tester, find.text('샘').last);
    expect(tester.takeException(), isNull);
  });
}
