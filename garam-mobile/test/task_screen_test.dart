import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/auth/lock_gate.dart';
import 'package:garam_mobile/comments/comments_port.dart';
import 'package:garam_mobile/cowork/cowork_port.dart';
import 'package:garam_mobile/cowork/page_screen.dart';
import 'package:garam_mobile/design/theme.dart';
import 'package:garam_mobile/l10n/app_localizations.dart';
import 'package:garam_mobile/tasks/task_screen.dart';
import 'package:garam_mobile/tasks/tasks_port.dart';

import '../demo/fake_comments.dart';
import '../demo/fake_cowork.dart';
import '../demo/fake_host.dart' show demoNow;
import '../demo/fake_tasks.dart';
import 'pumped_app.dart';

const _retry = '결제 재시도 간격 정하기';
const _poster = '1월 행사 포스터 확인';
const _inquiry = '고객 문의 정리';

class _Comments extends FakeComments {
  final reads = <CommentPlace>[];
  final replies = <String>[];
  Object? unread, unsent;

  @override
  Future<CommentTalk> read(CommentPlace place) async {
    reads.add(place);
    if (unread case final error?) throw error;
    return super.read(place);
  }

  @override
  Future<List<String>> reply(
    CommentPlace place,
    CommentTalk talk,
    String body, {
    required String id,
  }) async {
    if (unsent case final error?) throw error;
    replies.add(body);
    return unreached;
  }
}

Widget _app(FakeTasks tasks, _Comments comments, String id, bool shut) =>
    MaterialApp(
      theme: garamTheme(Brightness.light),
      locale: const Locale('ko'),
      localizationsDelegates: Words.localizationsDelegates,
      supportedLocales: Words.supportedLocales,
      home: LockShut(
        shut: shut,
        child: TaskScreen(
          tasks: tasks,
          comments: comments,
          cowork: FakeCowork(),
          task: (org: 'o', id: id),
          now: () => demoNow,
        ),
      ),
    );

Future<void> _turn(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
}

Future<(FakeTasks, _Comments)> _open(
  WidgetTester tester,
  String id, {
  FakeTasks? tasks,
  _Comments? comments,
  double textScale = 1,
}) async {
  // Tall, so that every part of the task is built.
  usePhone(tester, size: const Size(390, 1600), textScale: textScale);
  final port = tasks ?? FakeTasks();
  final said = comments ?? _Comments();
  await tester.pumpWidget(_app(port, said, id, false));
  await _turn(tester);
  return (port, said);
}

Future<void> _tap(WidgetTester tester, String text) async {
  await tester.tap(find.text(text).last);
  await _turn(tester);
}

OpenTask _bare({
  Set<TaskStep> steps = const {},
  bool assigns = false,
  bool writes = false,
  bool deletes = false,
  TaskStage stage = TaskStage.doing,
  List<TaskLinked> documents = const [],
  TaskQuestion? question,
  bool unreadable = false,
}) => OpenTask(
  key: (org: 'o', id: 'x'),
  orgName: '세움',
  title: '제목',
  text: '본문',
  unreadable: unreadable,
  stage: stage,
  assignee: const TaskPerson('진'),
  requester: const TaskPerson('샘'),
  over: 'over',
  version: 1,
  steps: steps,
  assigns: assigns,
  writes: writes,
  deletes: deletes,
  documents: documents,
  question: question,
);

void main() {
  testWidgets('a task shows what it says and who has it', (tester) async {
    await _open(tester, _retry);
    for (final text in [
      '세움',
      _retry,
      '내 차례',
      '담당',
      '맡긴 사람',
      '오늘',
      '재시도 간격을 2분으로 할까요?',
      '결제사 점검 안내',
      '댓글 쓰기',
      '완료',
    ]) {
      expect(find.textContaining(text), findsWidgets, reason: text);
    }
  });

  testWidgets('what the person may not do is not offered', (tester) async {
    await _open(tester, 'x', tasks: FakeTasks()..shown = _bare());
    expect(find.text('기한 없음'), findsOneWidget);
    for (final text in ['완료', '다시 열기', '문서 연결', '문서']) {
      expect(find.text(text), findsNothing, reason: text);
    }
    expect(find.byTooltip('더 보기'), findsNothing);
    for (final row in ['진행 중', '진', '기한 없음']) {
      await _tap(tester, row);
      expect(find.byType(BottomSheet), findsNothing, reason: row);
    }
  });

  testWidgets('a document is shown where none can be linked', (tester) async {
    await _open(
      tester,
      'x',
      tasks: FakeTasks()
        ..shown = _bare(
          documents: const [TaskLinked('grn:o/iam/document/d', '사양표')],
        ),
    );
    expect(find.text('사양표'), findsOneWidget);
    expect(find.text('문서 연결'), findsNothing);
  });

  testWidgets('what the person may do is offered', (tester) async {
    await _open(
      tester,
      'x',
      tasks: FakeTasks()
        ..shown = _bare(steps: {TaskStep.finish}, writes: true, deletes: true),
    );
    expect(find.text('완료'), findsOneWidget);
    expect(find.text('문서 연결'), findsOneWidget);
    expect(find.byTooltip('더 보기'), findsOneWidget);
    // Finishing alone opens no list of steps.
    await _tap(tester, '진행 중');
    expect(find.byType(BottomSheet), findsNothing);
  });

  testWidgets('the head finishes an open task', (tester) async {
    final (tasks, _) = await _open(tester, _retry);
    await _tap(tester, '완료');
    expect(tasks.changes.single, ('step', (TaskStep.finish, null)));
  });

  testWidgets('the head opens a finished task again', (tester) async {
    final (tasks, _) = await _open(tester, _inquiry);
    expect(find.text('따로 나눠요'), findsOneWidget);
    await _tap(tester, '다시 열기');
    expect(tasks.changes.single, ('step', (TaskStep.reopen, null)));
  });

  testWidgets('the state row takes a task', (tester) async {
    final (tasks, _) = await _open(tester, _poster);
    await _tap(tester, '내 차례');
    await _tap(tester, '맡기');
    expect(tasks.changes.single, ('step', (TaskStep.take, null)));
  });

  testWidgets('a task is handed back with its reason', (tester) async {
    final (tasks, _) = await _open(tester, _poster);
    await _tap(tester, '내 차례');
    await _tap(tester, '돌려보내기');
    // No reason, no hand back.
    await _tap(tester, '돌려보내기');
    expect(tasks.changes, isEmpty);
    await tester.enterText(find.byType(TextField).last, ' 날짜가 달라요 ');
    await tester.pump();
    tasks.unchanged = const TaskUnsure();
    await _tap(tester, '돌려보내기');
    // What did not go stays written, and says why.
    expect(find.text(' 날짜가 달라요 '), findsOneWidget);
    expect(find.textContaining('답이 없어'), findsOneWidget);
    await _tap(tester, '돌려보내기');
    expect(tasks.changes.last, ('step', (TaskStep.handBack, '날짜가 달라요')));
    expect(find.byType(BottomSheet), findsNothing);
  });

  testWidgets('a reason on its way is not sent twice, and is kept', (
    tester,
  ) async {
    final (tasks, _) = await _open(tester, _poster);
    await _tap(tester, '내 차례');
    await _tap(tester, '돌려보내기');
    await tester.enterText(find.byType(TextField).last, '날짜가 달라요');
    await tester.pump();
    final held = tasks.held = Completer<void>();
    await _tap(tester, '돌려보내기');
    await _tap(tester, '돌려보내기');
    tasks.unchanged = const TaskUnsure();
    held.complete();
    await _turn(tester);
    expect(tasks.changes, hasLength(1));
    expect(find.byType(BottomSheet), findsOneWidget);
    expect(find.text('날짜가 달라요'), findsOneWidget);
    expect(find.textContaining('답이 없어'), findsOneWidget);
  });

  testWidgets('a reason stops at its longest', (tester) async {
    await _open(tester, _poster);
    await _tap(tester, '내 차례');
    await _tap(tester, '돌려보내기');
    await tester.enterText(find.byType(TextField).last, 'a' * 2001);
    final field = tester.widget<TextField>(find.byType(TextField).last);
    expect(field.controller, isNull);
    expect(find.text('a' * 2000), findsOneWidget);
  });

  testWidgets('a task goes to another', (tester) async {
    final (tasks, _) = await _open(tester, _retry);
    await _tap(tester, '담당');
    await _tap(tester, '카이');
    expect(tasks.changes.single, ('assign', demoTaskChoices.assignees[3].ref));
  });

  testWidgets('a due day is set and taken off', (tester) async {
    final (tasks, _) = await _open(tester, _retry);
    await _tap(tester, '기한');
    await _tap(tester, '30');
    await _tap(tester, '기한');
    await _tap(tester, '기한 지우기');
    expect(tasks.changes, [('due', DateTime(2026, 12, 30)), ('due', null)]);
  });

  testWidgets('a task with no due day has none to take off', (tester) async {
    await _open(tester, 'x', tasks: FakeTasks()..shown = _bare(writes: true));
    await _tap(tester, '기한');
    expect(find.text('기한 지우기'), findsNothing);
  });

  testWidgets('a task is deleted once the person says so', (tester) async {
    final (tasks, _) = await _open(tester, _retry);
    await tester.tap(find.byTooltip('더 보기'));
    await _turn(tester);
    await _tap(tester, '삭제');
    await _tap(tester, '취소');
    expect(tasks.changes, isEmpty);
    await tester.tap(find.byTooltip('더 보기'));
    await _turn(tester);
    await _tap(tester, '삭제');
    await _tap(tester, '삭제');
    expect(tasks.changes.single.$1, 'delete');
  });

  testWidgets('a document is linked, taken off and opened', (tester) async {
    final (tasks, _) = await _open(tester, _retry);
    await _tap(tester, '문서 연결');
    await _tap(tester, '휴무 일정');
    expect(tasks.changes.single, (
      'link',
      (demoTaskChoices.documents.first.link, true),
    ));
    await tester.tap(
      find.descendant(
        of: find.byType(TaskScreen),
        matching: find.text('결제 실패 기록'),
      ),
    );
    await _turn(tester);
    expect(find.byType(PageScreen), findsOneWidget);
  });

  testWidgets('a document the person cannot read is not opened', (
    tester,
  ) async {
    await _open(
      tester,
      'x',
      tasks: FakeTasks()
        ..shown = _bare(
          documents: const [TaskLinked('grn:o/iam/document/d', null)],
        ),
    );
    await _tap(tester, '볼 수 없는 문서');
    expect(find.byType(PageScreen), findsNothing);
  });

  testWidgets('another\'s question takes no answer', (tester) async {
    await _open(
      tester,
      'x',
      tasks: FakeTasks()
        ..shown = _bare(
          question: TaskQuestion(
            id: 'q',
            by: const TaskPerson('진'),
            space: demoTaskQuestion.space,
            at: demoNow,
            text: '누가 답할까요?',
            buttons: demoTaskQuestion.buttons,
            outside: false,
          ),
        ),
    );
    expect(find.text('누가 답할까요?'), findsOneWidget);
    expect(find.text('다르게 답하기'), findsNothing);
    expect(find.text('2분으로'), findsNothing);
    expect(find.textContaining('조직 밖의 말'), findsNothing);
  });

  testWidgets('a question taken back and outside words are said', (
    tester,
  ) async {
    await _open(
      tester,
      'x',
      tasks: FakeTasks()
        ..shown = _bare(
          question: TaskQuestion(
            id: 'q',
            by: const TaskPerson('진'),
            space: demoTaskQuestion.space,
            at: demoNow,
            text: '물음',
            yours: true,
            withdrawn: true,
          ),
        ),
    );
    expect(find.text('질문을 거두었습니다'), findsOneWidget);
    expect(find.textContaining('조직 밖의 말'), findsOneWidget);
    expect(find.text('다르게 답하기'), findsNothing);
  });

  testWidgets('comments are all read and one is written', (tester) async {
    final (_, comments) = await _open(tester, _retry);
    expect(comments.reads.single.comment, isNull);
    expect(find.byTooltip('보내기'), findsNothing);
    await tester.enterText(find.byType(TextField).last, ' 확인했습니다 ');
    await tester.pump();
    await tester.tap(find.byTooltip('보내기'));
    await _turn(tester);
    expect(comments.replies.single, '확인했습니다');
  });

  testWidgets('comments that cannot be read are said not to be', (
    tester,
  ) async {
    final comments = _Comments()
      ..unread = const CoworkRefused(CoworkWhy.offline);
    await _open(tester, _retry, comments: comments);
    expect(find.text('댓글을 읽지 못했습니다.'), findsOneWidget);
    comments.unread = null;
    await _tap(tester, '다시 시도');
    expect(find.text('댓글을 읽지 못했습니다.'), findsNothing);
    expect(find.textContaining('환불 문의'), findsOneWidget);
  });

  testWidgets('a change that did not go is said', (tester) async {
    final tasks = FakeTasks()..unchanged = const TaskRefused(changed: true);
    await _open(tester, _retry, tasks: tasks);
    await _tap(tester, '완료');
    expect(find.textContaining('그 사이에'), findsOneWidget);
  });

  testWidgets('a locked app keeps no words of the task', (tester) async {
    final (tasks, comments) = await _open(tester, _retry);
    await tester.pumpWidget(_app(tasks, comments, _retry, true));
    await tester.pump();
    expect(find.text(_retry), findsNothing);
    expect(find.textContaining('환불 문의'), findsNothing);
    await tester.pumpWidget(_app(tasks, comments, _retry, false));
    await _turn(tester);
    expect(find.text(_retry), findsOneWidget);
  });

  testWidgets('a task gone while open leaves no words of it', (tester) async {
    final (tasks, _) = await _open(tester, _retry);
    tasks.fail(const TaskGone());
    await _turn(tester);
    expect(find.text(_retry), findsNothing);
    expect(find.text('이 태스크를 더 볼 수 없습니다.'), findsOneWidget);
  });

  testWidgets('a task gone before it opens is said to be', (tester) async {
    await _open(tester, 'x', tasks: FakeTasks()..unopened = const TaskGone());
    expect(find.text('이 태스크를 더 볼 수 없습니다.'), findsOneWidget);
  });

  testWidgets('a task being moved is said to be', (tester) async {
    await _open(
      tester,
      _retry,
      tasks: FakeTasks()..unopened = const TaskRefused(moving: true),
    );
    expect(find.text('태스크를 옮기는 중이니 잠시 뒤 다시 열어 주세요.'), findsOneWidget);
  });

  testWidgets('a task that cannot be read is asked for again', (tester) async {
    await _open(
      tester,
      _retry,
      tasks: FakeTasks()..unopened = const TaskRefused(),
    );
    expect(find.text('태스크를 읽지 못했습니다.'), findsOneWidget);
    await _tap(tester, '다시 시도');
    expect(find.text(_retry), findsOneWidget);
  });

  testWidgets('the largest text fits', (tester) async {
    await _open(tester, _poster, textScale: 3);
    expect(tester.takeException(), isNull);
  });
}
